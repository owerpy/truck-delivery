package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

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

// ListAdsSince — объявления, добавленные после since, от старых к новым.
func (r *BoardRepo) ListAdsSince(ctx context.Context, since time.Time, limit int) ([]*entity.BoardAd, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+boardAdCols+` FROM board_ads WHERE created_at > $1 ORDER BY created_at LIMIT $2`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("BoardRepo.ListAdsSince: %w", err)
	}
	defer rows.Close()
	var out []*entity.BoardAd
	for rows.Next() {
		a, err := scanBoardAd(rows)
		if err != nil {
			return nil, fmt.Errorf("BoardRepo.ListAdsSince: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateAdParsed — исправить всё, что разобрано из текста.
func (r *BoardRepo) UpdateAdParsed(ctx context.Context, a *entity.BoardAd) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE board_ads SET from_region = $2, to_region = $3, from_country = $4, to_country = $5, vehicle_type = $6,
			kind = $7, cargo_desc = $8, weight_kg = $9, price_text = $10, contact_phone = $11 WHERE id = $1`,
		a.ID, nilStr(a.FromRegion), nilStr(a.ToRegion), nilStr(a.FromCountry), nilStr(a.ToCountry), nilStr(a.VehicleType),
		a.Kind, nilStr(a.CargoDesc), a.WeightKg, nilStr(a.PriceText), nilStr(a.ContactPhone))
	if err != nil {
		return fmt.Errorf("BoardRepo.UpdateAdParsed: %w", err)
	}
	return nil
}

// AddAdPart — ещё один груз из того же поста. Номер сообщения занят первым грузом,
// поэтому у остальных его нет; от повторов защищает уникальность текста.
func (r *BoardRepo) AddAdPart(ctx context.Context, a *entity.BoardAd) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `INSERT INTO board_ads (`+boardAdCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NULL,$17,$18,$19) ON CONFLICT DO NOTHING`,
		a.ID, a.Kind, nilStr(a.FromRegion), nilStr(a.ToRegion), nilStr(a.FromCountry), nilStr(a.ToCountry),
		nilStr(a.CargoDesc), a.WeightKg, nilStr(a.VehicleType), nilStr(a.PriceText), nilStr(a.DateText),
		nilStr(a.ContactPhone), nilStr(a.ContactUsername), nilStr(a.Lang), a.OriginalText,
		a.SourceChannel, nilStr(a.SourceLink), a.PostedAt, a.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("BoardRepo.AddAdPart: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// HideRepeats — один и тот же груз публикуют по несколько раз. Оставляем самый свежий:
// телефон и маршрут совпали, а груз, вес и кузов те же или в старом не названы.
func (r *BoardRepo) HideRepeats(ctx context.Context) (int, error) {
	same := func(col string) string {
		return ` AND (a.` + col + ` IS NULL OR a.` + col + ` = b.` + col + `)`
	}
	tag, err := r.db.Pool.Exec(ctx, `UPDATE board_ads a SET kind = $2 FROM board_ads b
		WHERE a.kind = $1 AND b.kind = $1 AND a.contact_phone <> '' AND a.contact_phone = b.contact_phone
		  AND a.from_region = b.from_region AND a.to_region = b.to_region
		  AND (b.created_at, b.id) > (a.created_at, a.id)`+same("cargo_desc")+same("weight_kg")+same("vehicle_type"),
		entity.BoardKindCargo, entity.BoardKindRepeat)
	if err != nil {
		return 0, fmt.Errorf("BoardRepo.HideRepeats: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ListAds — лента объявлений с фильтром по типу (kind: "", "cargo", "truck").
// ListAds — лента объявлений с фильтрами.
// Регионы из объявлений распознаёт ИИ, поэтому текстовые поля сравниваем
// нестрого (вхождение без учёта регистра): «Ташкент» найдёт и «г. Ташкент».
// ListAdsInCorridor выбирает объявления, у которых и начало, и конец лежат
// внутри переданного набора областей. Для подбора цепочки нельзя брать просто
// последние объявления: при 3–5 тысячах в день это всего пара часов, и нужное
// плечо Самарканд→Бухара в выборку не попадёт. Коридор — десяток областей,
// поэтому выборка остаётся небольшой.
func (r *BoardRepo) ListAdsInCorridor(
	ctx context.Context, regions []string, vehicleType string, since time.Time, limit int,
) ([]*entity.BoardAd, error) {
	if len(regions) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 3000 {
		limit = 1500
	}

	q := `SELECT ` + boardAdCols + ` FROM board_ads
		WHERE kind = $1
		  AND from_region = ANY($2) AND to_region = ANY($2)
		  AND from_region <> to_region
		  AND created_at >= $3`
	args := []any{entity.BoardKindCargo, regions, since}
	if vehicleType != "" {
		args = append(args, vehicleType)
		q += fmt.Sprintf(" AND vehicle_type = $%d", len(args))
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC LIMIT %d", limit)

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

func (r *BoardRepo) ListAds(ctx context.Context, f entity.BoardFilter) ([]*entity.BoardAd, error) {
	limit := f.Limit
	// 300 — потолок для карты и админских выгрузок; для ленты водителя
	// клиент всё равно просит меньше.
	if limit <= 0 || limit > 300 {
		limit = 30
	}
	q := `SELECT ` + boardAdCols + ` FROM board_ads`
	args := []any{}
	where := []string{}

	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}

	if f.Kind == entity.BoardKindCargo || f.Kind == entity.BoardKindTruck {
		add("kind = $%d", f.Kind)
	}
	if f.FromCountry != "" {
		add("from_country ILIKE '%%' || $%d || '%%'", f.FromCountry)
	}
	if f.FromRegion != "" {
		add("from_region ILIKE '%%' || $%d || '%%'", f.FromRegion)
	}
	if f.ToCountry != "" {
		add("to_country ILIKE '%%' || $%d || '%%'", f.ToCountry)
	}
	if f.ToRegion != "" {
		add("to_region ILIKE '%%' || $%d || '%%'", f.ToRegion)
	}
	if f.VehicleType != "" {
		add("vehicle_type = $%d", f.VehicleType)
	}

	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT %d OFFSET %d`, limit, f.Offset)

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

// DeleteOlderThan — удалить объявления старше указанного момента.
// Доска — лента актуальных грузов, старое в ней только мешает.
func (r *BoardRepo) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`DELETE FROM board_ads WHERE created_at < $1`, before)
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
