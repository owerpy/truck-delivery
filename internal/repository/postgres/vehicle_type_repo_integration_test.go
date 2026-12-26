//go:build integration

package postgres

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestVehicleTypeRepo(t *testing.T) {
	ctx, db := context.Background(), testDB(t)
	r := NewVehicleTypeRepo(db)
	list, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Миграция и запасной список в коде должны совпадать.
	for _, b := range entity.BuiltinVehicles() {
		if !slices.Contains(list, b) {
			t.Errorf("в базе не так, как в коде: %+v", b)
		}
	}
	v := entity.VehicleSpec{Code: "t_" + uuid.NewString()[:6], NameRu: "Тест", NameUz: "Test", CapacityKg: 1000, BaseUZS: 10_000,
		PerKmUZS: 100, Icon: "dump", ExactOnly: true, Words: "тест"}
	if err := r.Create(ctx, v); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM vehicle_types WHERE code = $1`, v.Code) })
	v.NameRu, v.ByWeight = "Тест 2", true
	if err := r.Update(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := r.SetHidden(ctx, v.Code, true); err != nil {
		t.Fatal(err)
	}
	v.Hidden = true
	list, _ = r.List(ctx)
	if list[len(list)-1] != v {
		t.Errorf("последняя: %+v, ждали %+v", list[len(list)-1], v)
	}
	codes := []string{v.Code}
	for _, x := range list[:len(list)-1] {
		codes = append(codes, x.Code)
	}
	if err := r.Reorder(ctx, codes); err != nil {
		t.Fatal(err)
	}
	if list, _ = r.List(ctx); list[0].Code != v.Code || list[1].Code != codes[1] {
		t.Errorf("порядок: %s, %s", list[0].Code, list[1].Code)
	}
	if err := r.SetHidden(ctx, "нет такой", true); err == nil {
		t.Error("несуществующая машина должна давать ошибку")
	}
}
