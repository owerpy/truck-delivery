package engage

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/geo"
)

const (
	marketRadiusKm   = 100              // «водителей рядом» — в радиусе от места загрузки
	marketFresh      = 30 * time.Minute // координаты не старше
	marketStatsDays  = 30               // медиана отклика — за последние дни
	marketMinSamples = 5                // меньше заявок — не показываем «обычно откликаются»
)

var ErrBadDocStatus = errors.New("статус документа: verified или rejected")

// DriverTrust — значок «Проверен» и число выполненных перевозок. Ошибки — нули:
// карточка водителя должна показаться в любом случае.
func (s *Service) DriverTrust(ctx context.Context, driverID uuid.UUID) entity.DriverTrust {
	t, err := s.repo.DriverTrust(ctx, driverID)
	if err != nil {
		return entity.DriverTrust{}
	}
	return t
}

// Market — пока заявка в поиске: сколько водителей рядом на линии, у скольких это
// направление в маршрутах и за сколько минут обычно откликаются.
func (s *Service) Market(ctx context.Context, o *entity.Order) entity.MarketStats {
	var m entity.MarketStats
	if o == nil {
		return m
	}
	if p, ok := geo.RegionCoords[o.FromRegion]; ok {
		if n, err := s.repo.CountOnlineNear(ctx, p[0], p[1], marketRadiusKm, marketFresh); err == nil {
			m.OnlineNear = n
		}
	}
	if ids, err := s.repo.MatchRouteUsers(ctx, o, o.CustomerID, 1000); err == nil {
		m.Watching = len(ids)
	}
	since := s.now().AddDate(0, 0, -marketStatsDays)
	med, n, err := s.repo.MedianAcceptMinutes(ctx, o.FromRegion, since)
	if err == nil && (n < marketMinSamples || o.FromRegion == "") {
		med, n, err = s.repo.MedianAcceptMinutes(ctx, "", since)
	}
	if err == nil && n >= marketMinSamples {
		m.TypicalAcceptMin = int(math.Max(1, math.Round(med)))
	}
	return m
}

// ─── Проверка документов (админка) ──────────────────────────────────────────

func (s *Service) ListDocuments(ctx context.Context, status string, limit int) ([]entity.AdminDocument, error) {
	switch status {
	case "", "pending", "verified", "rejected":
	default:
		return nil, ErrBadDocStatus
	}
	return s.repo.ListDocuments(ctx, status, limit)
}

var docNames = map[string]string{
	"license": "Водительские права", "tech_passport": "Техпаспорт", "insurance": "Страховка", "other": "Документ",
}

// ReviewDocument — админ принял или отклонил документ; водитель получает уведомление.
func (s *Service) ReviewDocument(ctx context.Context, id uuid.UUID, status string) error {
	if status != "verified" && status != "rejected" {
		return ErrBadDocStatus
	}
	userID, docType, err := s.repo.SetDocumentStatus(ctx, id, status)
	if err != nil {
		return err
	}
	if s.notify == nil {
		return nil
	}
	name := docNames[docType]
	if name == "" {
		name = "Документ"
	}
	data := map[string]string{"type": "document_" + status, "open": "documents"}
	if status == "verified" {
		body := name + " подтверждены."
		if docType == "license" {
			body = "Права подтверждены — теперь у вас значок «Проверен». Заказчики видят его на вашей карточке и выбирают охотнее."
		}
		s.notify.NotifyUser(ctx, userID, "✅ Документ проверен", body, data)
	} else {
		s.notify.NotifyUser(ctx, userID, "Документ не принят",
			name+": проверьте, что фото чёткое и срок не истёк, и загрузите заново.", data)
	}
	return nil
}
