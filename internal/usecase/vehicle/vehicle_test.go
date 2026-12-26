package vehicle

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

type mem struct{ list []entity.VehicleSpec }

func (m *mem) List(context.Context) ([]entity.VehicleSpec, error) { return m.list, nil }
func (m *mem) Create(_ context.Context, v entity.VehicleSpec) error {
	m.list = append(m.list, v)
	return nil
}
func (m *mem) each(code string, f func(*entity.VehicleSpec)) error {
	for i := range m.list {
		if m.list[i].Code == code {
			f(&m.list[i])
		}
	}
	return nil
}
func (m *mem) Update(_ context.Context, v entity.VehicleSpec) error {
	return m.each(v.Code, func(x *entity.VehicleSpec) { *x = v })
}
func (m *mem) SetHidden(_ context.Context, code string, h bool) error {
	return m.each(code, func(x *entity.VehicleSpec) { x.Hidden = h })
}
func (m *mem) Reorder(context.Context, []string) error { return nil }

// old — список без машин, которые тест заводит сам.
func old() []entity.VehicleSpec {
	list := slices.DeleteFunc(entity.BuiltinVehicles(), func(v entity.VehicleSpec) bool { return v.Code == "samosval" || v.Code == "tral" })
	entity.SetVehicles(list)
	return list
}

func TestVehicleService(t *testing.T) {
	t.Cleanup(func() { entity.SetVehicles(entity.BuiltinVehicles()) })
	ctx, s := context.Background(), New(&mem{list: old()})
	good := entity.VehicleSpec{NameRu: " Самосвал ", NameUz: "Samosval", CapacityKg: 25000, BaseUZS: 1_500_000, PerKmUZS: 13_000,
		Icon: "dump", Words: "Самосвал, samosval,самосвал", ExactOnly: true}
	v, err := s.Create(ctx, good)
	if err != nil || v.Code != "samosval" || v.NameRu != "Самосвал" || v.Words != "самосвал, samosval" {
		t.Fatalf("создание: %v %+v", err, v)
	}
	if !entity.VehicleType("samosval").Valid() {
		t.Fatal("новая машина должна приниматься сразу")
	}
	var bad ErrInput
	tral := func(f func(*entity.VehicleSpec)) entity.VehicleSpec {
		x := good
		x.NameRu, x.NameUz, x.Words = "Трал", "Tral", ""
		f(&x)
		return x
	}
	for name, x := range map[string]entity.VehicleSpec{
		"повтор названия": good,
		"нет узбекского":  tral(func(v *entity.VehicleSpec) { v.NameUz = "" }),
		"тоннаж":          tral(func(v *entity.VehicleSpec) { v.CapacityKg = 0 }),
		"цена":            tral(func(v *entity.VehicleSpec) { v.PerKmUZS = 0 }),
		"иконка":          tral(func(v *entity.VehicleSpec) { v.Icon = "<svg>" }),
		"чужое слово":     tral(func(v *entity.VehicleSpec) { v.Words = "самосвал" }),
		"длинное":         tral(func(v *entity.VehicleSpec) { v.NameRu = "Очень длинное название машины" }),
	} {
		if _, err := s.Create(ctx, x); !errors.As(err, &bad) {
			t.Errorf("%s: %v", name, err)
		}
	}
	v.PerKmUZS = 20_000
	if err := s.Update(ctx, v); err != nil {
		t.Fatal(err)
	}
	if sp, _ := entity.VehicleType("samosval").Spec(); sp.PerKmUZS != 20_000 {
		t.Error("новая цена не применилась")
	}
	if err := s.Update(ctx, entity.VehicleSpec{Code: "нет"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("чужой код: %v", err)
	}
	if err := s.Reorder(ctx, []string{"labo"}); !errors.As(err, &bad) {
		t.Errorf("неполный порядок: %v", err)
	}
	for _, x := range entity.Vehicles() {
		if x.Code != "labo" {
			if err := s.SetHidden(ctx, x.Code, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.SetHidden(ctx, "labo", true); !errors.As(err, &bad) {
		t.Error("последнюю машину скрывать нельзя")
	}
}

func TestNewCode(t *testing.T) {
	t.Cleanup(func() { entity.SetVehicles(entity.BuiltinVehicles()) })
	old()
	for name, want := range map[string]string{"Samosval": "samosval", "O‘ta og‘ir tral": "ota_ogir_tral", "Самосвал": "mashina", "Labo": "labo_2", "Isuzu 15 t": "isuzu_15_t"} {
		if got := newCode(name); got != want {
			t.Errorf("%s: %s, ждали %s", name, got, want)
		}
	}
}
