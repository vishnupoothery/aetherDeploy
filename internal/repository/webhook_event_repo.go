package repository

import (
	"context"
	"database/sql"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

type webhookEventRepo struct{ db *sql.DB }

var _ domain.WebhookEventRepository = (*webhookEventRepo)(nil)

func (r *webhookEventRepo) Create(ctx context.Context, ev *domain.WebhookEvent) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO webhook_events (project_id, delivery_id, event, ref, sha, status, received_at)
		 VALUES (?,?,?,?,?,?,?)`,
		ev.ProjectID, ev.DeliveryID, ev.Event, ev.Ref, ev.Sha, ev.Status,
		domain.NewCreatedAt().Format("2006-01-02T15:04:05Z07:00"))
	if err != nil {
		return err
	}
	ev.ID, _ = res.LastInsertId()
	return nil
}

func (r *webhookEventRepo) FindByID(ctx context.Context, id int64) (*domain.WebhookEvent, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, project_id, delivery_id, event, ref, sha, status, received_at FROM webhook_events WHERE id = ?`, id)
	return scanEvent(row)
}

func (r *webhookEventRepo) FindAll(ctx context.Context, projectID int64, limit, offset int) ([]*domain.WebhookEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT id, project_id, delivery_id, event, ref, sha, status, received_at FROM webhook_events`
	args := []any{}
	if projectID > 0 {
		q += ` WHERE project_id = ?`
		args = append(args, projectID)
	}
	q += ` ORDER BY id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.WebhookEvent
	for rows.Next() {
		ev, err := evFromScanner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *webhookEventRepo) UpdateStatus(ctx context.Context, id int64, status string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE webhook_events SET status = ? WHERE id = ?`, status, id)
	return err
}

func scanEvent(r rowScanner) (*domain.WebhookEvent, error) {
	return evFromScanner(r)
}

func evFromScanner(r rowScanner) (*domain.WebhookEvent, error) {
	var ev domain.WebhookEvent
	var received string
	if err := r.Scan(&ev.ID, &ev.ProjectID, &ev.DeliveryID, &ev.Event, &ev.Ref, &ev.Sha, &ev.Status, &received); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	ev.ReceivedAt = domain.CreatedAt{}
	_ = ev.ReceivedAt.UnmarshalJSON([]byte(`"` + received + `"`))
	return &ev, nil
}

type settingRepo struct{ db *sql.DB }

var _ domain.SettingRepository = (*settingRepo)(nil)

func (r *settingRepo) Get(ctx context.Context, key string) (string, error) {
	var v string
	err := r.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func (r *settingRepo) Set(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?,?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (r *settingRepo) All(ctx context.Context) (domain.Settings, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := domain.Settings{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}