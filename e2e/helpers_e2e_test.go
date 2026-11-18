//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"math/rand"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// insertTestUser — тестовый пользователь со случайным номером. База общая для
// сотен прогонов, номер из времени запуска иногда совпадал с уже существующим
// (unique phone+role) — тест падал не из-за кода. Случайный номер + повтор.
func insertTestUser(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, op, name, role string, tgID int64) error {
	var err error
	for i := 0; i < 5; i++ {
		phone := fmt.Sprintf("+998%s%07d", op, rand.Int63n(10_000_000))
		_, err = pool.Exec(ctx, `INSERT INTO users (id, phone, full_name, role, status, telegram_id)
			VALUES ($1,$2,$3,$4,'active',$5)`, id, phone, name, role, tgID)
		if err == nil || !strings.Contains(err.Error(), "users_phone_role_key") {
			return err
		}
	}
	return err
}
