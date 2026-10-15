package entity

import "testing"

// Коды кузовов живут в трёх местах: Go, Flutter и мини-апп, а в базе это enum.
// Тест фиксирует список, чтобы новый кузов нельзя было добавить, забыв про базу.
func TestVehicleTypesMatchDatabaseEnum(t *testing.T) {
	// ровно те значения, что есть в enum vehicle_type после миграции 000025
	inDB := map[string]bool{
		"open": true, "closed": true, "refrigerator": true, "tank": true,
		"flatbed": true, "shacman": true, "labo": true, "gazelle": true,
		"isuzu_5": true, "isuzu_10": true,
	}
	for _, v := range AllVehicleTypes {
		if !inDB[string(v)] {
			t.Errorf("кузов %q есть в коде, но нет в enum базы — нужна миграция", v)
		}
		delete(inDB, string(v))
	}
	for v := range inDB {
		t.Errorf("кузов %q есть в базе, но не объявлен в коде", v)
	}
	if !VehicleTypeLabo.Valid() || !VehicleTypeShacman.Valid() {
		t.Error("малотоннажные и Чакман должны проходить проверку")
	}
	if VehicleType("bus").Valid() {
		t.Error("неизвестный кузов не должен проходить проверку")
	}
}
