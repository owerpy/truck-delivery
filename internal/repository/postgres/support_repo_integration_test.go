//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// Переписка в обращении: ответы копятся, а не затирают друг друга,
// статус следует за последним сообщением, список панели не прячет неотвеченное.
func TestSupportThreadAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewSupportRepo(db)
	user := mkUser(t, db, "driver", "active")

	tk := entity.NewSupportTicket(user, "Тест переписки", "Первое сообщение")
	old := entity.NewSupportTicket(user, "Старое закрытое", "Вопрос")
	for _, x := range []*entity.SupportTicket{tk, old} {
		if err := r.Create(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM support_tickets WHERE id = ANY($1)`, []uuid.UUID{tk.ID, old.ID})
	})
	if err := r.SetStatus(ctx, old.ID, entity.TicketClosed); err != nil {
		t.Fatal(err)
	}

	if _, err := r.AddMessage(ctx, tk.ID, true, "Первый ответ", entity.TicketInProgress); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddMessage(ctx, tk.ID, false, "Уточнение автора", entity.TicketOpen); err != nil {
		t.Fatal(err)
	}
	m, err := r.AddMessage(ctx, tk.ID, true, "Второй ответ", "")
	if err != nil || m.CreatedAt.IsZero() || !m.FromAdmin {
		t.Fatalf("сообщение: %v %+v", err, m)
	}

	got, err := r.GetByID(ctx, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Пустой статус не меняет прежний; admin_reply хранит последний ответ для старых сборок.
	if got.Status != entity.TicketOpen || got.AdminReply == nil || *got.AdminReply != "Второй ответ" {
		t.Errorf("обращение после переписки: статус %q, admin_reply %v", got.Status, got.AdminReply)
	}
	mine, err := r.ListByUser(ctx, user)
	if err != nil || len(mine) != 2 {
		t.Fatalf("мои обращения: %v, %d", err, len(mine))
	}
	if err := r.AttachMessages(ctx, mine); err != nil {
		t.Fatal(err)
	}
	var thread []entity.SupportMessage
	for _, x := range mine {
		if x.ID == tk.ID {
			thread = x.Messages
		} else if len(x.Messages) != 0 {
			t.Errorf("в чужое обращение попали сообщения: %+v", x.Messages)
		}
	}
	if len(thread) != 3 || thread[0].Body != "Первый ответ" || thread[1].FromAdmin || thread[2].Body != "Второй ответ" {
		t.Errorf("переписка: %+v", thread)
	}

	// В списке панели незакрытое идёт раньше закрытого, как бы давно его ни создали.
	all, err := r.ListAll(ctx, 500, 0)
	if err != nil {
		t.Fatal(err)
	}
	pos := map[uuid.UUID]int{}
	closedSeen := false
	for i, x := range all {
		pos[x.ID] = i
		if x.Status == entity.TicketClosed {
			closedSeen = true
		} else if closedSeen {
			t.Fatalf("незакрытое обращение %s стоит после закрытого", x.ID)
		}
	}
	if pi, ok := pos[tk.ID]; !ok || pi > pos[old.ID] {
		t.Errorf("порядок в списке панели: открытое %d, закрытое %d", pos[tk.ID], pos[old.ID])
	}
	if err := r.AttachMessages(ctx, nil); err != nil {
		t.Errorf("пустой список: %v", err)
	}
	if !entity.ValidTicketStatus("closed") || entity.ValidTicketStatus("чтоугодно") {
		t.Error("проверка статуса")
	}
}
