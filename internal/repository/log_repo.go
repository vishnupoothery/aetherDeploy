package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

type logRepo struct{ db *sql.DB }

var _ domain.LogRepository = (*logRepo)(nil)

func (r *logRepo) Append(ctx context.Context, deploymentID int64, stream, line string) error {
	seq, err := r.NextSeq(ctx, deploymentID)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx,
		`INSERT INTO deployment_logs (deployment_id, seq, stream, line, ts) VALUES (?,?,?,?,?)`,
		deploymentID, seq, stream, line, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (r *logRepo) NextSeq(ctx context.Context, deploymentID int64) (int64, error) {
	var seq int64
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM deployment_logs WHERE deployment_id = ?`,
		deploymentID).Scan(&seq)
	return seq, err
}

func (r *logRepo) LastSeq(ctx context.Context, deploymentID int64) (int64, error) {
	var seq int64
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM deployment_logs WHERE deployment_id = ?`,
		deploymentID).Scan(&seq)
	return seq, err
}

func (r *logRepo) FindAfter(ctx context.Context, deploymentID, afterSeq int64, limit int) ([]*domain.DeploymentLog, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, deployment_id, seq, stream, line FROM deployment_logs
		 WHERE deployment_id = ? AND seq > ? ORDER BY seq ASC LIMIT ?`,
		deploymentID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows)
}

func (r *logRepo) FindAll(ctx context.Context, deploymentID int64) ([]*domain.DeploymentLog, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, deployment_id, seq, stream, line FROM deployment_logs
		 WHERE deployment_id = ? ORDER BY seq ASC`, deploymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows)
}

func scanLogs(rows *sql.Rows) ([]*domain.DeploymentLog, error) {
	var out []*domain.DeploymentLog
	for rows.Next() {
		var l domain.DeploymentLog
		if err := rows.Scan(&l.ID, &l.DeploymentID, &l.Seq, &l.Stream, &l.Line); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

// Export writes all logs for a deployment to w in a plain-text stream format.
func (r *logRepo) Export(ctx context.Context, deploymentID int64, write func(stream, line string)) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT stream, line FROM deployment_logs WHERE deployment_id = ? ORDER BY seq ASC`,
		deploymentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var stream, line string
		if err := rows.Scan(&stream, &line); err != nil {
			return fmt.Errorf("scan export row: %w", err)
		}
		write(stream, line)
	}
	return rows.Err()
}