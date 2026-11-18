//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestOrderReservationAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewOrderRepo(db)
	reg := "Res-" + uuid.NewString()[:6]
	cust := mkUser(t, db, "customer", "active")
	d1 := mkDriver(t, db, mkUser(t, db, "driver", "active"))
	d2 := mkDriver(t, db, mkUser(t, db, "driver", "active"))
	oid := mkOrder(t, db, cust, reg, reg, "closed", "searching", 1000, nil, time.Now())

	offer := 2_000_000.0
	until := time.Now().Add(15 * time.Minute)
	ok, err := r.ReserveDriver(ctx, oid, d1, &offer, until)
	if err != nil || !ok {
		t.Fatalf("первая бронь: %v %v", ok, err)
	}
	// второй опоздал — бронь не перебивается
	if ok, _ := r.ReserveDriver(ctx, oid, d2, nil, until); ok {
		t.Fatal("вторая бронь не должна пройти")
	}
	o, err := r.GetByID(ctx, oid)
	if err != nil || o.Status != entity.OrderStatusDriverPicked || o.ConfirmState != entity.ConfirmPending ||
		o.AssignedDriverID == nil || *o.AssignedDriverID != d1 || o.OfferedPrice == nil || *o.OfferedPrice != offer {
		t.Fatalf("после брони: %+v %v", o, err)
	}
	// этап до подтверждения запрещён самой заявкой
	if err := o.Transition(entity.OrderStatusToPickup); err != entity.ErrAwaitingConfirm {
		t.Fatalf("переход до подтверждения: %v", err)
	}
	// просрочка видна только после reserved_until
	exp, _ := r.ExpiredReservations(ctx, time.Now())
	for _, e := range exp {
		if e.ID == oid {
			t.Fatal("ещё не просрочена")
		}
	}
	exp, err = r.ExpiredReservations(ctx, until.Add(time.Second))
	found := false
	for _, e := range exp {
		found = found || e.ID == oid
	}
	if err != nil || !found {
		t.Fatalf("просрочка: %v %v", found, err)
	}
	// отказ запоминается
	if err := r.MarkDeclined(ctx, oid, d1); err != nil {
		t.Fatal(err)
	}
	_ = r.MarkDeclined(ctx, oid, d1) // повтор без ошибки
	if yes, _ := r.IsDeclined(ctx, oid, d1); !yes {
		t.Fatal("отказ не сохранился")
	}
	if yes, _ := r.IsDeclined(ctx, oid, d2); yes {
		t.Fatal("чужой отказ")
	}
	// подтверждение через Update сохраняет поля брони
	o.ConfirmState = entity.ConfirmConfirmed
	o.ReservedUntil = nil
	o.TotalCost = o.OfferedPrice
	if err := r.Update(ctx, o); err != nil {
		t.Fatal(err)
	}
	o2, _ := r.GetByID(ctx, oid)
	if o2.ConfirmState != entity.ConfirmConfirmed || o2.ReservedUntil != nil || o2.TotalCost == nil || *o2.TotalCost != offer {
		t.Fatalf("после подтверждения: %+v", o2)
	}
	if err := o2.Transition(entity.OrderStatusToPickup); err != nil {
		t.Fatalf("после подтверждения ехать можно: %v", err)
	}
}
