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

// Usage — кто на какой версии. Считаем людей, а не телефоны: человек с
// приложением и мини-аппом относится к приложению. Сотрудников панели нет.
func (r *AppReleaseRepo) Usage(ctx context.Context, days int) (*entity.AppUsage, error) {
	rows, err := r.db.Pool.Query(ctx, `
		WITH a AS (
			SELECT role::text AS role, last_seen_at,
			       COALESCE(app_version_at > NOW() - make_interval(days => $1), FALSE) AS known,
			       COALESCE(last_seen_source, '') = 'tma' AS tma,
			       app_platform, app_version, app_build
			FROM users
			WHERE deleted_at IS NULL AND role <> 'admin' AND last_seen_at > NOW() - make_interval(days => $1)
		)
		SELECT (tma AND NOT known), CASE WHEN known THEN app_platform ELSE '' END, CASE WHEN known THEN app_version ELSE '' END,
		       CASE WHEN known THEN app_build ELSE 0 END, COUNT(*), COUNT(*) FILTER (WHERE role = 'driver'), MAX(last_seen_at)
		FROM a GROUP BY 1, 2, 3, 4 ORDER BY 4 DESC, 2, 3 DESC`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &entity.AppUsage{Days: days, Rows: []entity.AppUsageRow{}}
	for rows.Next() {
		var x entity.AppUsageRow
		var tma bool
		if err := rows.Scan(&tma, &x.Platform, &x.Version, &x.Build, &x.People, &x.Drivers, &x.LastSeen); err != nil {
			return nil, err
		}
		if tma {
			out.TMAOnly = x.People
			continue
		}
		out.People += x.People
		out.Rows = append(out.Rows, x)
	}
	return out, rows.Err()
}
