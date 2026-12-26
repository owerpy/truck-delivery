package order

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// Хранилище, которому нужны только методы создания заявки.
type createRepo struct {
	repository.OrderRepository
	created *entity.Order
}

func (r *createRepo) Create(_ context.Context, o *entity.Order) error { r.created = o; return nil }
func (r *createRepo) Update(context.Context, *entity.Order) error     { return nil }
func (r *createRepo) LogStatusChange(context.Context, uuid.UUID, entity.OrderStatus, entity.OrderStatus) error {
	return nil
}

type fixedPricer float64

func (p fixedPricer) Quote(context.Context, []string, entity.VehicleType, float64) (float64, error) {
	return float64(p), nil
}

// Цена заказчика главнее тарифа; без неё заявка получает цену по тарифу.
func TestCreateCustomerPrice(t *testing.T) {
	in := CreateInput{FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Самарканд", WeightKg: 5000,
		VehicleTypeReq: entity.VehicleTypeIsuzu5, DeliveryType: entity.DeliveryTypeLocal}
	for _, c := range []struct{ price, want float64 }{{0, 2_500_000}, {3_000_000, 3_000_000}} {
		repo := &createRepo{}
		uc := &orderUseCase{orderRepo: repo, pricer: fixedPricer(2_500_000)}
		in.PriceUZS = c.price
		o, err := uc.Create(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		if o.TotalCost == nil || *o.TotalCost != c.want {
			t.Fatalf("цена заказчика %.0f: в заявке %v, ждали %.0f", c.price, o.TotalCost, c.want)
		}
	}
	for _, bad := range []float64{500, 5_000_000_000} {
		repo := &createRepo{}
		uc := &orderUseCase{orderRepo: repo, pricer: fixedPricer(2_500_000)}
		in.PriceUZS = bad
		if _, err := uc.Create(context.Background(), in); !errors.Is(err, ErrBadPrice) || repo.created != nil {
			t.Fatalf("цена %.0f должна отклоняться до записи: %v", bad, err)
		}
	}
}

// Договорная: ни тарифа, ни названной цены в заявке быть не должно.
func TestCreateNegotiable(t *testing.T) {
	for _, price := range []float64{0, 500, 3_000_000} {
		repo := &createRepo{}
		uc := &orderUseCase{orderRepo: repo, pricer: fixedPricer(2_500_000)}
		o, err := uc.Create(context.Background(), CreateInput{FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ",
			ToRegion: "Самарканд", WeightKg: 5000, VehicleTypeReq: entity.VehicleTypeIsuzu5,
			DeliveryType: entity.DeliveryTypeLocal, PriceUZS: price, Negotiable: true})
		if err != nil || o.TotalCost != nil {
			t.Fatalf("договорная с ценой %.0f: %v, цена в заявке %v", price, err, o)
		}
	}
}
