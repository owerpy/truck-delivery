package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type DocumentRepo struct{ db *DB }

func NewDocumentRepo(db *DB) *DocumentRepo { return &DocumentRepo{db: db} }

func (r *DocumentRepo) Create(ctx context.Context, d *entity.DriverDocument) error {
	q := `INSERT INTO driver_documents
		(id, driver_id, doc_type, doc_number, expiry_date, file_url, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	_, err := r.db.Pool.Exec(ctx, q,
		d.ID, d.DriverID, d.DocType, d.DocNumber, d.ExpiryDate, d.FileURL,
		d.Status, d.CreatedAt, d.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("DocumentRepo.Create: %w", err)
	}
	return nil
}

func (r *DocumentRepo) ListByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.DriverDocument, error) {
	q := `SELECT id, driver_id, doc_type, doc_number, expiry_date, file_url, status, created_at, updated_at
		FROM driver_documents WHERE driver_id=$1 ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*entity.DriverDocument
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, nil
}

func scanDocument(row pgx.Row) (*entity.DriverDocument, error) {
	var d entity.DriverDocument
	err := row.Scan(
		&d.ID, &d.DriverID, &d.DocType, &d.DocNumber, &d.ExpiryDate, &d.FileURL,
		&d.Status, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("scanDocument: %w", err)
	}
	return &d, nil
}
