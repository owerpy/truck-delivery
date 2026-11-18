package engage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
)

func TestMarket(t *testing.T) {
	ctx := context.Background()
	r := newFake()
	cust, a, b := uuid.New(), uuid.New(), uuid.New()
	r.routes = []*entity.RouteSubscription{
		{UserID: a, FromCountry: "UZ", FromRegion: "Ташкент", IsActive: true},
		{UserID: b, FromCountry: "UZ", FromRegion: "Ташкент", IsActive: true},
		{UserID: cust, FromCountry: "UZ", FromRegion: "Ташкент", IsActive: true}, // сам заказчик не считается
	}
	r.online = 12
	r.medRegion = map[string][2]float64{"Ташкент": {7.4, 9}, "": {20, 100}}
	s := svc(r, &fakeNotifier{})
	o := &entity.Order{CustomerID: cust, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Самарканд"}

	m := s.Market(ctx, o)
	if m.OnlineNear != 12 || m.Watching != 2 || m.TypicalAcceptMin != 7 {
		t.Fatalf("market: %+v", m)
	}
	// мало заявок в области — берём медиану по всем
	r.medRegion["Ташкент"] = [2]float64{3, 2}
	if m = s.Market(ctx, o); m.TypicalAcceptMin != 20 {
		t.Fatalf("фолбэк на общую медиану: %+v", m)
	}
	// данных нет вообще — 0, экран просто не показывает строку
	r.medRegion = map[string][2]float64{"": {5, 3}}
	if m = s.Market(ctx, o); m.TypicalAcceptMin != 0 {
		t.Fatalf("без данных: %+v", m)
	}
	// неизвестная область — «рядом» не считаем, но маршрутные водители считаются
	o2 := *o
	o2.FromRegion = "Неизвестно"
	if m = s.Market(ctx, &o2); m.OnlineNear != 0 {
		t.Fatalf("неизвестная область: %+v", m)
	}
	// быстрый отклик округляется минимум до 1 минуты
	r.medRegion = map[string][2]float64{"Ташкент": {0.2, 50}}
	if m = s.Market(ctx, o); m.TypicalAcceptMin != 1 {
		t.Fatalf("минимум 1 мин: %+v", m)
	}
}

func TestReviewDocument(t *testing.T) {
	ctx := context.Background()
	r := newFake()
	n := &fakeNotifier{}
	s := svc(r, n)
	doc, owner := uuid.New(), uuid.New()
	r.docs = map[uuid.UUID]string{doc: "pending", uuid.New(): "verified"}
	r.docOwner = owner

	if err := s.ReviewDocument(ctx, doc, "approved"); !errors.Is(err, ErrBadDocStatus) {
		t.Fatalf("неверный статус: %v", err)
	}
	if _, err := s.ListDocuments(ctx, "bogus", 10); !errors.Is(err, ErrBadDocStatus) {
		t.Fatalf("неверный фильтр: %v", err)
	}
	if list, _ := s.ListDocuments(ctx, "pending", 10); len(list) != 1 {
		t.Fatalf("pending: %d", len(list))
	}
	if err := s.ReviewDocument(ctx, doc, "verified"); err != nil {
		t.Fatal(err)
	}
	if len(n.msgs) != 1 || n.msgs[0].user != owner || !strings.Contains(n.msgs[0].body, "«Проверен»") ||
		n.msgs[0].data["open"] != "documents" {
		t.Fatalf("уведомление о проверке: %+v", n.msgs)
	}
	if err := s.ReviewDocument(ctx, doc, "rejected"); err != nil {
		t.Fatal(err)
	}
	if len(n.msgs) != 2 || !strings.Contains(n.msgs[1].title, "не принят") {
		t.Fatalf("уведомление об отказе: %+v", n.msgs)
	}
	if err := s.ReviewDocument(ctx, uuid.New(), "verified"); !domainerrors.Is(err, domainerrors.ErrNotFound) {
		t.Fatalf("нет документа: %v", err)
	}
}

func TestDriverTrust(t *testing.T) {
	r := newFake()
	d := uuid.New()
	r.trust = map[uuid.UUID]entity.DriverTrust{d: {Verified: true, Trips: 41}}
	s := svc(r, nil)
	if tr := s.DriverTrust(context.Background(), d); !tr.Verified || tr.Trips != 41 {
		t.Fatalf("trust: %+v", tr)
	}
	if tr := s.DriverTrust(context.Background(), uuid.New()); tr.Verified || tr.Trips != 0 {
		t.Fatalf("чужой: %+v", tr)
	}
}
