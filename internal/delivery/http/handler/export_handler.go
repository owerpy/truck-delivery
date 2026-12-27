package handler

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	adminUC "github.com/truck-delivery/platform/internal/usecase/admin"
	boardUC "github.com/truck-delivery/platform/internal/usecase/board"
	"github.com/truck-delivery/platform/pkg/xlsx"
)

// Выгрузка отчётов в Excel.
//
// Данные берём постранично: в базе могут быть десятки тысяч строк, и тянуть
// их одним запросом незачем. Общий потолок ниже — страховка от того, чтобы
// случайный запрос не положил сервер.

const (
	exportPageSize = 1000
	exportMaxRows  = 50000
)

type ExportHandler struct {
	admin   adminUC.UseCase
	board   boardUC.UseCase
	users   repository.UserRepository
	drivers repository.DriverRepository
	chats   StaffChats
	bot     FileSender
}

// StaffChats — чей это чат с ботом.
type StaffChats interface {
	StaffChat(ctx context.Context, userID uuid.UUID, telegramID int64) (bool, error)
}

// FileSender — бот, который шлёт файл.
type FileSender interface {
	SendFile(ctx context.Context, chatID int64, name, caption string, data []byte) error
}

// SetTelegram включает отчёты в чат: внутри Telegram скачать файл со страницы нельзя.
func (h *ExportHandler) SetTelegram(chats StaffChats, bot FileSender) *ExportHandler {
	h.chats, h.bot = chats, bot
	return h
}

func NewExportHandler(
	admin adminUC.UseCase, board boardUC.UseCase,
	users repository.UserRepository, drivers repository.DriverRepository,
) *ExportHandler {
	return &ExportHandler{admin: admin, board: board, users: users, drivers: drivers}
}

// parties — имена и телефоны участников страницы заявок, выбранные пакетно.
type parties struct {
	byUser   map[uuid.UUID]*entity.User
	byDriver map[uuid.UUID]*entity.DriverProfile
}

func (p parties) user(id uuid.UUID) (name, phone string) {
	if u, ok := p.byUser[id]; ok {
		return u.FullName, u.Phone
	}
	return "", ""
}

// driver принимает идентификатор профиля водителя: имя и телефон лежат
// в пользователе, на которого этот профиль ссылается.
func (p parties) driver(profileID uuid.UUID) (name, phone string) {
	d, ok := p.byDriver[profileID]
	if !ok {
		return "", ""
	}
	return p.user(d.UserID)
}

// partiesOf собирает участников одной страницы заявок двумя запросами:
// сперва профили водителей, затем все пользователи разом.
func (h *ExportHandler) partiesOf(c *gin.Context, orders []*entity.Order) parties {
	out := parties{byUser: map[uuid.UUID]*entity.User{}, byDriver: map[uuid.UUID]*entity.DriverProfile{}}
	if h.users == nil {
		return out
	}
	ctx := c.Request.Context()

	driverIDs := make([]uuid.UUID, 0, len(orders))
	for _, o := range orders {
		if o.AssignedDriverID != nil {
			driverIDs = append(driverIDs, *o.AssignedDriverID)
		}
	}
	if len(driverIDs) > 0 && h.drivers != nil {
		if m, err := h.drivers.GetByIDs(ctx, driverIDs); err == nil {
			out.byDriver = m
		}
	}

	userIDs := make([]uuid.UUID, 0, len(orders)+len(out.byDriver))
	for _, o := range orders {
		userIDs = append(userIDs, o.CustomerID)
	}
	for _, d := range out.byDriver {
		userIDs = append(userIDs, d.UserID)
	}
	if m, err := h.users.GetByIDs(ctx, userIDs); err == nil {
		out.byUser = m
	}
	return out
}

// GET /api/v1/admin/export/users.xlsx?role=&status=&q=
func (h *ExportHandler) Users(c *gin.Context) {
	filter := repository.UserFilter{Limit: exportPageSize}
	if r := strings.TrimSpace(c.Query("role")); r != "" {
		role := entity.Role(r)
		filter.Role = &role
	}
	if s := strings.TrimSpace(c.Query("status")); s != "" {
		st := entity.UserStatus(s)
		filter.Status = &st
	}
	// Поиск в репозитории не поддержан, а для выгрузки мы и так проходим все
	// строки — поэтому отсеиваем здесь, по тем же полям, что ищет панель.
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))

	sheet := xlsx.New("Пользователи")
	sheet.Header(
		xlsx.Column{Title: "Телефон", Width: 17},
		xlsx.Column{Title: "ФИО", Width: 28},
		xlsx.Column{Title: "Роль", Width: 20},
		xlsx.Column{Title: "Тип", Width: 14},
		xlsx.Column{Title: "Компания", Width: 24},
		xlsx.Column{Title: "Регион", Width: 18},
		xlsx.Column{Title: "Статус", Width: 14},
		xlsx.Column{Title: "Подтверждён", Width: 13},
		xlsx.Column{Title: "Код приглашения", Width: 16},
		xlsx.Column{Title: "Регистрация", Width: 18},
		xlsx.Column{Title: "Последний вход", Width: 18},
		xlsx.Column{Title: "Откуда входил", Width: 15},
		xlsx.Column{Title: "ID", Width: 36},
	)

	rows := 0
	for offset := 0; rows < exportMaxRows; offset += exportPageSize {
		filter.Offset = offset
		users, total, err := h.admin.ListUsers(c.Request.Context(), filter)
		if err != nil {
			dto.Internal(c, err)
			return
		}
		for _, u := range users {
			if q != "" && !matchUser(u, q) {
				continue
			}
			company := ""
			if u.CompanyName != nil {
				company = *u.CompanyName
			}
			var lastSeen any
			if u.LastSeenAt != nil {
				lastSeen = *u.LastSeenAt
			}
			sheet.Row(
				u.Phone, u.FullName, roleRu(u.Role), userTypeRu(u.UserType),
				company, u.Region, userStatusRu(u.Status), u.IsVerified,
				u.InviteCode, u.CreatedAt, lastSeen, u.LastSeenSource,
				u.ID.String(),
			)
			rows++
		}
		if len(users) < exportPageSize || int64(offset+exportPageSize) >= total {
			break
		}
	}

	h.send(c, sheet, "Пользователи")
}

// GET /api/v1/admin/export/orders.xlsx?status=&q=
func (h *ExportHandler) Orders(c *gin.Context) {
	filter := repository.OrderFilter{Limit: exportPageSize}
	status := strings.TrimSpace(c.Query("status"))
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))

	sheet := xlsx.New("Заявки")
	sheet.Header(
		xlsx.Column{Title: "Номер", Width: 14},
		xlsx.Column{Title: "Создана", Width: 18},
		xlsx.Column{Title: "Статус", Width: 20},
		xlsx.Column{Title: "Откуда", Width: 20},
		xlsx.Column{Title: "Куда", Width: 20},
		xlsx.Column{Title: "Адрес загрузки", Width: 28},
		xlsx.Column{Title: "Адрес выгрузки", Width: 28},
		xlsx.Column{Title: "Груз", Width: 26},
		xlsx.Column{Title: "Вес, кг", Width: 11},
		xlsx.Column{Title: "Объём, м³", Width: 11},
		xlsx.Column{Title: "Кузов", Width: 16},
		xlsx.Column{Title: "Доставка", Width: 14},
		xlsx.Column{Title: "Срок", Width: 18},
		xlsx.Column{Title: "Стоимость", Width: 14},
		xlsx.Column{Title: "Простой, мин", Width: 12},
		xlsx.Column{Title: "Доплата за простой", Width: 16},
		xlsx.Column{Title: "Заказчик", Width: 24},
		xlsx.Column{Title: "Телефон заказчика", Width: 17},
		xlsx.Column{Title: "Водитель", Width: 24},
		xlsx.Column{Title: "Телефон водителя", Width: 17},
	)

	rows := 0
	for offset := 0; rows < exportMaxRows; offset += exportPageSize {
		filter.Offset = offset
		orders, total, err := h.admin.ListOrders(c.Request.Context(), filter)
		if err != nil {
			dto.Internal(c, err)
			return
		}
		// Имена и телефоны участников подтягиваем на всю страницу разом.
		// По запросу на заявку это были бы тысячи обращений к базе на один файл.
		people := h.partiesOf(c, orders)

		for _, o := range orders {
			m := mapOrder(o)
			custName, custPhone := people.user(o.CustomerID)
			drvName, drvPhone := "", ""
			if o.AssignedDriverID != nil {
				drvName, drvPhone = people.driver(*o.AssignedDriverID)
			}
			// Поиск идёт и по именам участников — как в панели.
			m.Customer = &dto.OrderCustomerInfo{Name: custName, Phone: custPhone}
			m.Driver = &dto.OrderDriverInfo{Name: drvName, Phone: drvPhone}

			if status != "" && m.Status != status {
				continue
			}
			if q != "" && !matchOrder(m, q) {
				continue
			}
			var cost any
			if m.TotalCost != nil {
				cost = *m.TotalCost
			}
			sheet.Row(
				m.OrderNumber, parseTime(m.CreatedAt), orderStatusRu(m.Status),
				regionOf(m.FromCountry, m.FromRegion), regionOf(m.ToCountry, m.ToRegion),
				m.LoadAddress, m.UnloadAddress, m.CargoDesc,
				m.WeightKg, m.VolumeM3, vehicleRu(m.VehicleType), deliveryRu(m.DeliveryType),
				parseTimePtr(m.ScheduledAt), cost,
				m.WaitingMinutes, m.WaitingSurchargeUzs,
				custName, custPhone, drvName, drvPhone,
			)
			rows++
		}
		if len(orders) < exportPageSize || int64(offset+exportPageSize) >= total {
			break
		}
	}

	h.send(c, sheet, "Заявки")
}

// GET /api/v1/admin/export/board.xlsx?kind=&vehicle_type=&from_region=&to_region=
func (h *ExportHandler) Board(c *gin.Context) {
	f := entity.BoardFilter{
		Kind:        strings.TrimSpace(c.Query("kind")),
		VehicleType: strings.TrimSpace(c.Query("vehicle_type")),
		FromRegion:  strings.TrimSpace(c.Query("from_region")),
		ToRegion:    strings.TrimSpace(c.Query("to_region")),
		Limit:       300, // потолок репозитория для объявлений
	}

	ads, err := h.board.ListAds(c.Request.Context(), f)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	sheet := xlsx.New("Доска объявлений")
	sheet.Header(
		xlsx.Column{Title: "Добавлено", Width: 18},
		xlsx.Column{Title: "Тип", Width: 14},
		xlsx.Column{Title: "Откуда", Width: 18},
		xlsx.Column{Title: "Куда", Width: 18},
		xlsx.Column{Title: "Груз", Width: 26},
		xlsx.Column{Title: "Вес, кг", Width: 11},
		xlsx.Column{Title: "Кузов", Width: 16},
		xlsx.Column{Title: "Цена", Width: 18},
		xlsx.Column{Title: "Телефон", Width: 17},
		xlsx.Column{Title: "Канал", Width: 22},
	)
	for _, a := range ads {
		var weight any
		if a.WeightKg != nil {
			weight = *a.WeightKg
		}
		sheet.Row(
			a.CreatedAt, boardKindRu(a.Kind), a.FromRegion, a.ToRegion,
			a.CargoDesc, weight, vehicleRu(a.VehicleType), a.PriceText,
			a.ContactPhone, a.SourceChannel,
		)
	}

	h.send(c, sheet, "Доска объявлений")
}

// ─── вспомогательное ──────────────────────────────────────────────────────────

// send отдаёт готовый файл. Имя — с датой, чтобы выгрузки за разные дни
// не перетирали друг друга в папке «Загрузки».
//
// ?telegram=<id аккаунта> — файл уходит в чат с ботом, но только в свой.
func (h *ExportHandler) send(c *gin.Context, s *xlsx.Sheet, title string) {
	name := fmt.Sprintf("%s %s.xlsx", title, time.Now().In(tashkent).Format("2006-01-02"))
	if v := c.Query("telegram"); v != "" {
		h.sendToChat(c, s, name, v)
		return
	}
	// filename* по RFC 5987: без него браузер получит кириллицу в заголовке
	// и сохранит файл под именем вроде _____.xlsx
	c.Header("Content-Disposition", fmt.Sprintf(
		`attachment; filename="report.xlsx"; filename*=UTF-8''%s`, url.PathEscape(name)))
	c.Header("Content-Type",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	if err := s.Write(c.Writer); err != nil {
		// Заголовки уже ушли, менять ответ поздно — пишем в лог через Gin.
		_ = c.Error(err)
	}
}

func (h *ExportHandler) sendToChat(c *gin.Context, s *xlsx.Sheet, name, chat string) {
	id, err := strconv.ParseInt(chat, 10, 64)
	if err != nil || h.chats == nil || h.bot == nil {
		dto.BadRequest(c, "нет чата")
		return
	}
	ok, err := h.chats.StaffChat(c.Request.Context(), middleware.MustUserID(c), id)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if !ok {
		dto.Forbidden(c)
		return
	}
	var buf bytes.Buffer
	if err := s.Write(&buf); err != nil {
		dto.Internal(c, err)
		return
	}
	if err := h.bot.SendFile(c.Request.Context(), id, name, "", buf.Bytes()); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"sent": true})
}

func matchUser(u *entity.User, q string) bool {
	company := ""
	if u.CompanyName != nil {
		company = *u.CompanyName
	}
	return strings.Contains(strings.ToLower(u.FullName), q) ||
		strings.Contains(strings.ToLower(u.Phone), q) ||
		strings.Contains(strings.ToLower(company), q) ||
		strings.Contains(strings.ToLower(u.Region), q)
}

func matchOrder(m dto.OrderResponse, q string) bool {
	fields := []string{m.OrderNumber, m.FromRegion, m.ToRegion,
		m.LoadAddress, m.UnloadAddress, m.CargoDesc}
	if m.Customer != nil {
		fields = append(fields, m.Customer.Name, m.Customer.Phone)
	}
	if m.Driver != nil {
		fields = append(fields, m.Driver.Name, m.Driver.Phone)
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func regionOf(country, region string) string {
	if country == "" || country == "UZ" {
		return region
	}
	return region + " (" + country + ")"
}

func parseTime(s string) any {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return t
}

func parseTimePtr(s *string) any {
	if s == nil {
		return nil
	}
	return parseTime(*s)
}

// Названия по-русски: отчёт читают люди, а не программа.
func roleRu(r entity.Role) string {
	switch r {
	case entity.RoleCustomer:
		return "заказчик"
	case entity.RoleDriver:
		return "водитель"
	case entity.RoleFleetOwner:
		return "владелец автопарка"
	case entity.RoleAdmin:
		return "администратор"
	}
	return string(r)
}

func userTypeRu(t entity.UserType) string {
	switch string(t) {
	case "individual":
		return "физлицо"
	case "legal":
		return "юрлицо"
	}
	return string(t)
}

func userStatusRu(s entity.UserStatus) string {
	switch string(s) {
	case "active":
		return "активен"
	case "blocked":
		return "заблокирован"
	case "pending":
		return "ожидает"
	}
	return string(s)
}

func orderStatusRu(s string) string {
	m := map[string]string{
		"created": "создана", "searching": "поиск водителя",
		"driver_picked": "водитель выбран", "to_pickup": "едет за грузом",
		"arrived_pickup": "на погрузке", "loading": "загружается",
		"in_progress": "в пути", "completed": "завершена",
		"cancelled": "отменена",
	}
	if v, ok := m[s]; ok {
		return v
	}
	return s
}

func vehicleRu(v string) string {
	if s, ok := entity.VehicleType(v).Spec(); ok {
		return s.NameRu
	}
	return v
}

func deliveryRu(d string) string {
	switch d {
	case "local":
		return "по стране"
	case "international":
		return "международная"
	}
	return d
}

func boardKindRu(k string) string {
	switch k {
	case "cargo":
		return "груз"
	case "truck":
		return "свободная машина"
	}
	return k
}
