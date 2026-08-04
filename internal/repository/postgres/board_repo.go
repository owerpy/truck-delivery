package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type BoardRepo struct{ db *DB }

func NewBoardRepo(db *DB) *BoardRepo { return &BoardRepo{db: db} }

const boardAdCols = `id, kind, from_region, to_region, from_country, to_country,
	cargo_desc, weight_kg, vehicle_type, price_text, date_text,
	contact_phone, contact_username, lang, original_text,
	source_channel, source_msg_id, source_link, posted_at, created_at`

func scanBoardAd(row pgx.Row) (*entity.BoardAd, error) {
	var a entity.BoardAd
	var fromRegion, toRegion, fromCountry, toCountry, cargoDesc, vType *string
	var priceText, dateText, phone, username, lang, sourceLink *string
	err := row.Scan(
		&a.ID, &a.Kind, &fromRegion, &toRegion, &fromCountry, &toCountry,
		&cargoDesc, &a.WeightKg, &vType, &priceText, &dateText,
		&phone, &username, &lang, &a.OriginalText,
		&a.SourceChannel, &a.SourceMsgID, &sourceLink, &a.PostedAt, &a.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	a.FromRegion = str(fromRegion)
	a.ToRegion = str(toRegion)
	a.FromCountry = str(fromCountry)
	a.ToCountry = str(toCountry)
	a.CargoDesc = str(cargoDesc)
	a.VehicleType = str(vType)
	a.PriceText = str(priceText)
	a.DateText = str(dateText)
	a.ContactPhone = str(phone)
	a.ContactUsername = str(username)
	a.Lang = str(lang)
	a.SourceLink = str(sourceLink)
	return &a, nil
}

// CreateAd — добавить объявление. Дубли (тот же канал+сообщение) игнорируются.
func (r *BoardRepo) CreateAd(ctx context.Context, a *entity.BoardAd) error {
	q := `INSERT INTO board_ads (` + boardAdCols + `)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		ON CONFLICT (source_channel, source_msg_id) WHERE source_msg_id IS NOT NULL DO NOTHING`
	_, err := r.db.Pool.Exec(ctx, q,
		a.ID, a.Kind, nilStr(a.FromRegion), nilStr(a.ToRegion), nilStr(a.FromCountry), nilStr(a.ToCountry),
		nilStr(a.CargoDesc), a.WeightKg, nilStr(a.VehicleType), nilStr(a.PriceText), nilStr(a.DateText),
		nilStr(a.ContactPhone), nilStr(a.ContactUsername), nilStr(a.Lang), a.OriginalText,
		a.SourceChannel, a.SourceMsgID, nilStr(a.SourceLink), a.PostedAt, a.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("BoardRepo.CreateAd: %w", err)
	}
	return nil
}

// ListAds — лента объявлений с фильтром по типу (kind: "", "cargo", "truck").
func (r *BoardRepo) ListAds(ctx context.Context, kind string, limit, offset int) ([]*entity.BoardAd, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	q := `SELECT ` + boardAdCols + ` FROM board_ads`
	args := []any{}
	if kind == entity.BoardKindCargo || kind == entity.BoardKindTruck {
		q += ` WHERE kind=$1`
		args = append(args, kind)
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT %d OFFSET %d`, limit, offset)

	rows, err := r.db.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entity.BoardAd
	for rows.Next() {
		a, err := scanBoardAd(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAd — одно объявление по id.
func (r *BoardRepo) GetAd(ctx context.Context, id uuid.UUID) (*entity.BoardAd, error) {
	q := `SELECT ` + boardAdCols + ` FROM board_ads WHERE id=$1`
	return scanBoardAd(r.db.Pool.QueryRow(ctx, q, id))
}

// DeleteOld — удалить объявления старше заданного числа дней (чистка доски).
func (r *BoardRepo) DeleteOld(ctx context.Context, days int) (int64, error) {
	q := fmt.Sprintf(`DELETE FROM board_ads WHERE created_at < NOW() - INTERVAL '%d days'`, days)
	tag, err := r.db.Pool.Exec(ctx, q)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ── Каналы ──

func (r *BoardRepo) ListChannels(ctx context.Context, onlyActive bool) ([]*entity.BoardChannel, error) {
	q := `SELECT id, channel, title, is_active, added_at FROM board_channels`
	if onlyActive {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY added_at DESC`
	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entity.BoardChannel
	for rows.Next() {
		var c entity.BoardChannel
		var title *string
		if err := rows.Scan(&c.ID, &c.Channel, &title, &c.IsActive, &c.AddedAt); err != nil {
			return nil, err
		}
		if title != nil {
			c.Title = *title
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}

func (r *BoardRepo) AddChannel(ctx context.Context, channel, title string) (*entity.BoardChannel, error) {
	c := &entity.BoardChannel{ID: uuid.New(), Channel: channel, Title: title, IsActive: true}
	q := `INSERT INTO board_channels (id, channel, title, is_active)
		VALUES ($1,$2,$3,TRUE)
		ON CONFLICT (channel) DO UPDATE SET is_active=TRUE, title=EXCLUDED.title
		RETURNING added_at`
	if err := r.db.Pool.QueryRow(ctx, q, c.ID, channel, nilStr(title)).Scan(&c.AddedAt); err != nil {
		return nil, fmt.Errorf("BoardRepo.AddChannel: %w", err)
	}
	return c, nil
}

func (r *BoardRepo) SetChannelActive(ctx context.Context, id uuid.UUID, active bool) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE board_channels SET is_active=$2 WHERE id=$1`, id, active)
	return err
}

func (r *BoardRepo) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM board_channels WHERE id=$1`, id)
	return err
}

// nilStr — пустую строку кладём как NULL (чище в БД).
func nilStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
