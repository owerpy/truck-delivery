package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// Бронь с подтверждением. Водитель нажимает «Взять» (можно со своей ценой) —
// заявка закрепляется за ним на 15 минут, заказчик подтверждает или просит
// другого. Не ответил: по цене заказчика бронь подтверждается сама, со своей
// ценой водителя — заявка возвращается в поиск (цену без согласия не меняем).

var (
	ErrVehicleMismatch = errors.New("машина не подходит под заявку")
	ErrDeclinedBefore  = errors.New("заказчик уже выбрал другого водителя")
	ErrBadOffer        = errors.New("неверная цена")
	ErrNotPending      = errors.New("бронь уже не ждёт ответа")
)

// SetVehicleRepo подключает проверку машины при брони.
func (uc *orderUseCase) SetVehicleRepo(v repository.VehicleRepository) { uc.vehicleRepo = v }

func (uc *orderUseCase) now() time.Time {
	if uc.clock != nil {
		return uc.clock()
	}
	return time.Now()
}

// vehicleFits — грузоподъёмность хватает; для рефа, цистерны и других машин
// с пометкой "только такая" нужен именно этот кузов.
// Остальные типы кузова заказчик видит в карточке и решает сам.
func vehicleFits(v *entity.Vehicle, o *entity.Order) bool {
	if v.CapacityKg > 0 && o.WeightKg > 0 && v.CapacityKg < o.WeightKg {
		return false
	}
	if s, ok := o.VehicleTypeReq.Spec(); ok && s.ExactOnly && !sameBody(v.Type, o.VehicleTypeReq) {
		return false
	}
	return true
}

// sameBody — та же машина или другой рефрижератор: большой и малый заменяют
// друг друга, если хватает грузоподъёмности.
func sameBody(a, b entity.VehicleType) bool {
	ref := func(v entity.VehicleType) bool { return v == entity.VehicleTypeRefrigerator || v == "ref_5" }
	return a == b || ref(a) && ref(b)
}

func (uc *orderUseCase) checkVehicle(ctx context.Context, driverID uuid.UUID, o *entity.Order) error {
	if uc.vehicleRepo == nil {
		return nil
	}
	vs, err := uc.vehicleRepo.GetByDriverID(ctx, driverID)
	if err != nil || len(vs) == 0 {
		return nil // машину не добавил — заказчик увидит это в карточке
	}
	for _, v := range vs {
		if vehicleFits(v, o) {
			return nil
		}
	}
	return ErrVehicleMismatch
}

// ReserveOrder — водитель берёт заявку; offer — своя цена (nil — цена заказчика).
func (uc *orderUseCase) ReserveOrder(ctx context.Context, orderID, userID uuid.UUID, offer *float64) (*entity.Order, error) {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order.Status != entity.OrderStatusSearching {
		return nil, domainerrors.ErrInvalidTransition
	}
	profile, err := uc.driverProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if declined, _ := uc.orderRepo.IsDeclined(ctx, orderID, profile.ID); declined {
		return nil, ErrDeclinedBefore
	}
	// Догруз: вторую заявку можно взять, только если она в ту же сторону.
	if active, aerr := uc.orderRepo.ActiveOrdersByDriverID(ctx, profile.ID); aerr == nil {
		for _, a := range active {
			if !entity.OrdersSameDirection(a, order) {
				return nil, domainerrors.ErrDriverNotAvail
			}
		}
	}
	if err := uc.checkVehicle(ctx, profile.ID, order); err != nil {
		return nil, err
	}
	if offer != nil {
		if *offer <= 0 || *offer > 1e10 {
			return nil, ErrBadOffer
		}
		if order.TotalCost != nil && *order.TotalCost == *offer {
			offer = nil // та же цена — это не предложение
		}
	}
	until := uc.now().Add(entity.ReserveFor)
	ok, err := uc.orderRepo.ReserveDriver(ctx, orderID, profile.ID, offer, until)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domainerrors.ErrInvalidTransition // кто-то успел раньше
	}
	if uc.driverRepo != nil {
		profile.SetBusy()
		_ = uc.driverRepo.Update(ctx, profile)
	}
	_ = uc.orderRepo.LogStatusChange(ctx, orderID, entity.OrderStatusSearching, entity.OrderStatusDriverPicked)
	order.Status = entity.OrderStatusDriverPicked
	order.AssignedDriverID = &profile.ID
	order.ConfirmState = entity.ConfirmPending
	order.OfferedPrice = offer
	order.ReservedUntil = &until
	return order, nil
}

// AcceptOrder — старый вызов «Взять» без цены: теперь тоже бронь.
func (uc *orderUseCase) AcceptOrder(ctx context.Context, orderID, userID uuid.UUID) error {
	_, err := uc.ReserveOrder(ctx, orderID, userID, nil)
	return err
}

// pendingForCustomer — заявка заказчика с бронью, ждущей ответа.
func (uc *orderUseCase) pendingForCustomer(ctx context.Context, orderID, userID uuid.UUID, role entity.Role) (*entity.Order, error) {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if role != entity.RoleAdmin && role != entity.RoleDispatcher && order.CustomerID != userID {
		return nil, domainerrors.ErrForbidden
	}
	if !order.Pending() || order.AssignedDriverID == nil {
		return nil, ErrNotPending
	}
	return order, nil
}

func (uc *orderUseCase) driverOf(ctx context.Context, o *entity.Order) *entity.DriverProfile {
	if o.AssignedDriverID == nil || uc.driverRepo == nil {
		return nil
	}
	p, err := uc.driverRepo.GetByID(ctx, *o.AssignedDriverID)
	if err != nil {
		return nil
	}
	return p
}

func (uc *orderUseCase) confirm(ctx context.Context, order *entity.Order) error {
	if order.OfferedPrice != nil {
		p := *order.OfferedPrice
		order.TotalCost = &p
	}
	order.ConfirmState = entity.ConfirmConfirmed
	order.ReservedUntil = nil
	order.UpdatedAt = uc.now()
	return uc.orderRepo.Update(ctx, order)
}

// ConfirmDriver — заказчик согласен с водителем (и с его ценой, если он её предложил).
func (uc *orderUseCase) ConfirmDriver(ctx context.Context, orderID, userID uuid.UUID, role entity.Role) (*entity.Order, *entity.DriverProfile, error) {
	order, err := uc.pendingForCustomer(ctx, orderID, userID, role)
	if err != nil {
		return nil, nil, err
	}
	if err := uc.confirm(ctx, order); err != nil {
		return nil, nil, err
	}
	return order, uc.driverOf(ctx, order), nil
}

// release — бронь снята: заявка снова в поиске, водитель свободен.
func (uc *orderUseCase) release(ctx context.Context, order *entity.Order, drv *entity.DriverProfile) error {
	order.Status = entity.OrderStatusSearching
	order.AssignedDriverID = nil
	order.ConfirmState = entity.ConfirmConfirmed
	order.OfferedPrice = nil
	order.ReservedUntil = nil
	order.UpdatedAt = uc.now()
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	if drv != nil && uc.driverRepo != nil {
		if active, err := uc.orderRepo.ActiveOrdersByDriverID(ctx, drv.ID); err == nil && len(active) == 0 {
			drv.GoOnline()
			_ = uc.driverRepo.Update(ctx, drv)
		}
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, entity.OrderStatusDriverPicked, entity.OrderStatusSearching)
}

// DeclineDriver — заказчик просит другого: этот водитель заявку больше не увидит.
func (uc *orderUseCase) DeclineDriver(ctx context.Context, orderID, userID uuid.UUID, role entity.Role) (*entity.Order, *entity.DriverProfile, error) {
	order, err := uc.pendingForCustomer(ctx, orderID, userID, role)
	if err != nil {
		return nil, nil, err
	}
	drv := uc.driverOf(ctx, order)
	_ = uc.orderRepo.MarkDeclined(ctx, orderID, *order.AssignedDriverID)
	if err := uc.release(ctx, order, drv); err != nil {
		return nil, nil, err
	}
	return order, drv, nil
}

// ReleaseByDriver — водитель сам снял бронь, пока заказчик не ответил.
func (uc *orderUseCase) ReleaseByDriver(ctx context.Context, orderID, userID uuid.UUID) (*entity.Order, error) {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	profile, err := uc.driverProfile(ctx, userID)
	if err != nil {
		return nil, domainerrors.ErrForbidden
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return nil, domainerrors.ErrForbidden
	}
	if !order.Pending() {
		return nil, ErrNotPending
	}
	if err := uc.release(ctx, order, profile); err != nil {
		return nil, err
	}
	return order, nil
}

// ReservationEvent — чем закончилась просроченная бронь.
type ReservationEvent struct {
	Order     *entity.Order
	Driver    *entity.DriverProfile
	Confirmed bool // true — подтвердилась сама (цена заказчика); false — вернулась в поиск
}

// ExpireReservations — заказчик не ответил за 15 минут.
func (uc *orderUseCase) ExpireReservations(ctx context.Context) ([]ReservationEvent, error) {
	list, err := uc.orderRepo.ExpiredReservations(ctx, uc.now())
	if err != nil {
		return nil, err
	}
	var out []ReservationEvent
	for _, o := range list {
		drv := uc.driverOf(ctx, o)
		if o.OfferedPrice == nil {
			if err := uc.confirm(ctx, o); err != nil {
				return out, fmt.Errorf("auto-confirm %s: %w", o.ID, err)
			}
			out = append(out, ReservationEvent{Order: o, Driver: drv, Confirmed: true})
			continue
		}
		if err := uc.release(ctx, o, drv); err != nil {
			return out, fmt.Errorf("release %s: %w", o.ID, err)
		}
		out = append(out, ReservationEvent{Order: o, Driver: drv})
	}
	return out, nil
}
