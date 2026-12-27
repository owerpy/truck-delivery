package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type AppReleaseRepo struct{ db *DB }

func NewAppReleaseRepo(db *DB) *AppReleaseRepo { return &AppReleaseRepo{db: db} }

const releaseCols = `id, platform, version, build_number, COALESCE(min_version,''),
	COALESCE(store_url,''), COALESCE(file_url,''), COALESCE(notes,''), COALESCE(notes_uz,''),
	is_published, created_at`

// Latest — последняя показанная версия, на которую можно перейти: без ссылки
// предлагать нечего.
func (r *AppReleaseRepo) Latest(ctx context.Context, platform string) (*entity.AppRelease, error) {
	var a entity.AppRelease
	err := r.db.Pool.QueryRow(ctx, `SELECT `+releaseCols+` FROM app_releases
		WHERE platform=$1 AND is_published AND COALESCE(store_url, file_url) IS NOT NULL
		ORDER BY build_number DESC LIMIT 1`, platform).
		Scan(&a.ID, &a.Platform, &a.Version, &a.BuildNumber, &a.MinVersion,
			&a.StoreURL, &a.FileURL, &a.Notes, &a.NotesUz, &a.IsPublished, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// RequiredAfter — вышла ли после этой сборки обязательная версия. Смотрим все,
// а не только последнюю: иначе обычная версия снимала бы прошлое требование.
func (r *AppReleaseRepo) RequiredAfter(ctx context.Context, platform string, build int) (bool, error) {
	var ok bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_releases
		WHERE platform=$1 AND is_published AND build_number > $2 AND min_version = build_number::text)`,
		platform, build).Scan(&ok)
	return ok, err
}

// SetFlags — показать или скрыть версию, сделать обязательной или обычной.
func (r *AppReleaseRepo) SetFlags(ctx context.Context, id uuid.UUID, published, required bool) (*entity.AppRelease, error) {
	var a entity.AppRelease
	err := r.db.Pool.QueryRow(ctx, `UPDATE app_releases SET is_published=$2,
		min_version = CASE WHEN $3 THEN build_number::text END
		WHERE id=$1 RETURNING `+releaseCols, id, published, required).
		Scan(&a.ID, &a.Platform, &a.Version, &a.BuildNumber, &a.MinVersion,
			&a.StoreURL, &a.FileURL, &a.Notes, &a.NotesUz, &a.IsPublished, &a.CreatedAt)
	return &a, err
}

func (r *AppReleaseRepo) List(ctx context.Context) ([]*entity.AppRelease, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+releaseCols+` FROM app_releases
		ORDER BY platform, build_number DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entity.AppRelease
	for rows.Next() {
		var a entity.AppRelease
		if err := rows.Scan(&a.ID, &a.Platform, &a.Version, &a.BuildNumber, &a.MinVersion,
			&a.StoreURL, &a.FileURL, &a.Notes, &a.NotesUz, &a.IsPublished, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

func (r *AppReleaseRepo) Create(ctx context.Context, a *entity.AppRelease) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO app_releases
		(id, platform, version, build_number, min_version, store_url, file_url, notes, notes_uz, is_published)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		a.ID, a.Platform, a.Version, a.BuildNumber, nilStr(a.MinVersion),
		nilStr(a.StoreURL), nilStr(a.FileURL), nilStr(a.Notes), nilStr(a.NotesUz), a.IsPublished)
	return err
}

func (r *AppReleaseRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM app_releases WHERE id=$1`, id)
	return err
}
