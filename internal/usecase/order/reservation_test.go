package order

import (
	"testing"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestVehicleFits(t *testing.T) {
	o := &entity.Order{WeightKg: 4000, VehicleTypeReq: entity.VehicleTypeClosed}
	cases := []struct {
		v    entity.Vehicle
		want bool
	}{
		{entity.Vehicle{Type: entity.VehicleTypeLabo, CapacityKg: 800}, false},   // мала
		{entity.Vehicle{Type: entity.VehicleTypeIsuzu5, CapacityKg: 5000}, true}, // кузов решит заказчик
		{entity.Vehicle{Type: entity.VehicleTypeOpen, CapacityKg: 0}, true},      // грузоподъёмность не указана
		{entity.Vehicle{Type: entity.VehicleTypeClosed, CapacityKg: 4000}, true}, // ровно впритык
	}
	for i, c := range cases {
		if got := vehicleFits(&c.v, o); got != c.want {
			t.Errorf("#%d %+v: %v, ждали %v", i, c.v, got, c.want)
		}
	}
	ref := &entity.Order{WeightKg: 1000, VehicleTypeReq: entity.VehicleTypeRefrigerator}
	if vehicleFits(&entity.Vehicle{Type: entity.VehicleTypeClosed, CapacityKg: 20000}, ref) {
		t.Error("рефу нужен реф")
	}
	small := &entity.Order{WeightKg: 3000, VehicleTypeReq: "ref_5"}
	if !vehicleFits(&entity.Vehicle{Type: entity.VehicleTypeRefrigerator, CapacityKg: 20000}, small) ||
		vehicleFits(&entity.Vehicle{Type: "isuzu_5", CapacityKg: 5000}, small) {
		t.Error("малый реф заменяет только другой реф")
	}
	if !vehicleFits(&entity.Vehicle{Type: entity.VehicleTypeRefrigerator, CapacityKg: 20000}, ref) {
		t.Error("реф подходит")
	}
}

func TestPendingBlocksStages(t *testing.T) {
	o := &entity.Order{Status: entity.OrderStatusDriverPicked, ConfirmState: entity.ConfirmPending}
	for _, s := range []entity.OrderStatus{entity.OrderStatusToPickup, entity.OrderStatusInProgress} {
		if err := o.Transition(s); err != entity.ErrAwaitingConfirm {
			t.Fatalf("%s до подтверждения: %v", s, err)
		}
	}
	if err := o.Transition(entity.OrderStatusSearching); err != nil {
		t.Fatalf("вернуть в поиск можно: %v", err)
	}
	o = &entity.Order{Status: entity.OrderStatusDriverPicked, ConfirmState: entity.ConfirmPending}
	if err := o.Transition(entity.OrderStatusCancelled); err != nil {
		t.Fatalf("отменить можно: %v", err)
	}
	o = &entity.Order{Status: entity.OrderStatusDriverPicked, ConfirmState: entity.ConfirmConfirmed}
	if err := o.Transition(entity.OrderStatusToPickup); err != nil {
		t.Fatalf("после подтверждения: %v", err)
	}
}
