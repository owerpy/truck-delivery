// Package vehicle ведёт список машин: его меняют в админке, а читают сервер,
// приложение и мини-апп.
package vehicle

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

type Repo interface {
	List(ctx context.Context) ([]entity.VehicleSpec, error)
	Create(ctx context.Context, v entity.VehicleSpec) error
	Update(ctx context.Context, v entity.VehicleSpec) error
	SetHidden(ctx context.Context, code string, hidden bool) error
	Reorder(ctx context.Context, codes []string) error
}

// ErrInput — данные машины не подходят; текст показываем как есть.
type ErrInput string

func (e ErrInput) Error() string { return string(e) }

var ErrNotFound = errors.New("машина не найдена")

type Service struct {
	repo Repo
	mu   sync.Mutex // правки по одной: иначе два одинаковых названия пройдут проверку
}

func New(repo Repo) *Service { return &Service{repo: repo} }

// Load перечитывает список из базы. Пустой ответ не применяем: без машин
// нельзя было бы создать ни одной заявки.
func (s *Service) Load(ctx context.Context) error {
	list, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	if len(list) > 0 {
		entity.SetVehicles(list)
	}
	return nil
}

// Watch раз в минуту сверяет список с базой: на случай правки мимо этого процесса.
func (s *Service) Watch(ctx context.Context, onErr func(error)) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Load(ctx); err != nil && ctx.Err() == nil {
				onErr(err)
			}
		}
	}
}

func check(v *entity.VehicleSpec) error {
	v.NameRu, v.NameUz, v.NameEn = clean(v.NameRu), clean(v.NameUz), clean(v.NameEn)
	long := func(s string) bool { return utf8.RuneCountInString(s) > 24 }
	switch {
	case v.NameRu == "" || v.NameUz == "":
		return ErrInput("Напишите название на русском и на узбекском.")
	case long(v.NameRu) || long(v.NameUz) || long(v.NameEn):
		return ErrInput("Название должно быть не длиннее 24 знаков: иначе не поместится в кнопку.")
	case v.CapacityKg < 100 || v.CapacityKg > 200_000:
		return ErrInput("Тоннаж должен быть от 0,1 до 200 т.")
	case v.BaseUZS < 10_000 || v.BaseUZS > 100_000_000:
		return ErrInput("Цена подачи должна быть от 10 000 до 100 000 000 сум.")
	case v.PerKmUZS < 100 || v.PerKmUZS > 1_000_000:
		return ErrInput("Цена за километр должна быть от 100 до 1 000 000 сум.")
	case entity.VehicleIcons[v.Icon] == "":
		return ErrInput("Выберите иконку.")
	}
	var words []string
	for _, w := range strings.Split(v.Words, ",") {
		if w = strings.ToLower(clean(w)); w == "" || slices.Contains(words, w) {
			continue
		}
		if n := utf8.RuneCountInString(w); n < 3 || n > 40 {
			return ErrInput("Слова для Telegram – от 3 до 40 букв, через запятую.")
		}
		words = append(words, w)
	}
	if len(words) > 20 {
		return ErrInput("Слов для Telegram – не больше 20.")
	}
	v.Words = strings.Join(words, ", ")
	for _, o := range entity.Vehicles() {
		if o.Code == v.Code {
			continue
		}
		if strings.EqualFold(o.NameRu, v.NameRu) || strings.EqualFold(o.NameUz, v.NameUz) {
			return ErrInput("Машина с таким названием уже есть.")
		}
		for _, w := range strings.Split(o.Words, ",") {
			if w = strings.TrimSpace(w); w != "" && slices.Contains(words, w) {
				return ErrInput("Слово \"" + w + "\" уже указано у машины \"" + o.NameRu + "\".")
			}
		}
	}
	return nil
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s *Service) Create(ctx context.Context, v entity.VehicleSpec) (entity.VehicleSpec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v.Code, v.Hidden = "", false
	if err := check(&v); err != nil {
		return v, err
	}
	v.Code = newCode(v.NameUz)
	if err := s.repo.Create(ctx, v); err != nil {
		return v, err
	}
	return v, s.Load(ctx)
}

func (s *Service) Update(ctx context.Context, v entity.VehicleSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := entity.VehicleType(v.Code).Spec()
	if !ok {
		return ErrNotFound
	}
	// Английского названия в форме нет: пока русское прежнее, оно тоже верно.
	if v.NameEn == "" && v.NameRu == old.NameRu {
		v.NameEn = old.NameEn
	}
	if err := check(&v); err != nil {
		return err
	}
	if err := s.repo.Update(ctx, v); err != nil {
		return err
	}
	return s.Load(ctx)
}

func (s *Service) SetHidden(ctx context.Context, code string, hidden bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !entity.VehicleType(code).Valid() {
		return ErrNotFound
	}
	if hidden && !slices.ContainsFunc(entity.Vehicles(), func(o entity.VehicleSpec) bool { return !o.Hidden && o.Code != code }) {
		return ErrInput("Нельзя скрыть последнюю машину: заказчику будет нечего выбрать.")
	}
	if err := s.repo.SetHidden(ctx, code, hidden); err != nil {
		return err
	}
	return s.Load(ctx)
}

// Reorder — новый порядок: в нём должны быть все машины и только они.
func (s *Service) Reorder(ctx context.Context, codes []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, c := range codes {
		if entity.VehicleType(c).Valid() {
			seen[c] = true
		}
	}
	if n := len(entity.Vehicles()); len(codes) != n || len(seen) != n {
		return ErrInput("Список машин изменился. Обновите страницу.")
	}
	if err := s.repo.Reorder(ctx, codes); err != nil {
		return err
	}
	return s.Load(ctx)
}

var notCode = regexp.MustCompile(`[^a-z0-9]+`)

// newCode делает код из узбекского названия. Старая версия приложения, которая
// новой машины не знает, покажет его вместо названия, поэтому он читаемый.
func newCode(name string) string {
	low := strings.NewReplacer("‘", "", "’", "", "'", "", "ʻ", "").Replace(strings.ToLower(name))
	base := strings.Trim(notCode.ReplaceAllString(low, "_"), "_")
	if base == "" {
		base = "mashina"
	}
	code := base
	for i := 2; entity.VehicleType(code).Valid(); i++ {
		code = base + "_" + strconv.Itoa(i)
	}
	return code
}
