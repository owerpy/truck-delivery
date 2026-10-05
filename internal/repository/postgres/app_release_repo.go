package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type AppReleaseRepo struct{ db *DB }

func NewAppReleaseRepo(db *DB) *AppReleaseRepo { return &AppReleaseRepo{db: db} }

const releaseCols = `id, platform, version, build_number, COALESCE(min_version,''),
	COALESCE(store_url,''), COALESCE(file_url,''), COALESCE(notes,''),
	is_published, created_at`

// Latest — последняя опубликованная версия для платформы.
func (r *AppReleaseRepo) Latest(ctx context.Context, platform string) (*entity.AppRelease, error) {
	var a entity.AppRelease
	err := r.db.Pool.QueryRow(ctx, `SELECT `+releaseCols+` FROM app_releases
		WHERE platform=$1 AND is_published = TRUE
		ORDER BY build_number DESC LIMIT 1`, platform).
		Scan(&a.ID, &a.Platform, &a.Version, &a.BuildNumber, &a.MinVersion,
			&a.StoreURL, &a.FileURL, &a.Notes, &a.IsPublished, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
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
			&a.StoreURL, &a.FileURL, &a.Notes, &a.IsPublished, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

func (r *AppReleaseRepo) Create(ctx context.Context, a *entity.AppRelease) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO app_releases
		(id, platform, version, build_number, min_version, store_url, file_url, notes, is_published)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		a.ID, a.Platform, a.Version, a.BuildNumber, nilStr(a.MinVersion),
		nilStr(a.StoreURL), nilStr(a.FileURL), nilStr(a.Notes), a.IsPublished)
	return err
}

func (r *AppReleaseRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM app_releases WHERE id=$1`, id)
	return err
}
