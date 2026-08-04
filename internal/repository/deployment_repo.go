package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

type deploymentRepo struct{ db *sql.DB }

var _ domain.DeploymentRepository = (*deploymentRepo)(nil)

const deploymentCols = `id, project_id, trigger, status, git_ref, sha, short_sha, error, started_at, finished_at`

func (r *deploymentRepo) Create(ctx context.Context, d *domain.Deployment) (*domain.Deployment, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO deployments (project_id, trigger, status, git_ref, sha, short_sha, error, created_at)
		 VALUES (?,?,?,?,?,?,?,?)`,
		d.ProjectID, string(d.Trigger), string(d.Status), d.GitRef, d.Sha, d.ShortSha, d.Error,
		time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	d.ID, _ = res.LastInsertId()
	return d, nil
}

func (r *deploymentRepo) FindByID(ctx context.Context, id int64) (*domain.Deployment, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+deploymentCols+` FROM deployments WHERE id = ?`, id)
	return scanDeployment(row)
}

func (r *deploymentRepo) FindByProject(ctx context.Context, projectID int64, limit, offset int) ([]*domain.Deployment, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+deploymentCols+` FROM deployments WHERE project_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`,
		projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Deployment
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *deploymentRepo) FindAll(ctx context.Context, filter domain.DeploymentFilter) ([]*domain.Deployment, error) {
	q := `SELECT ` + deploymentCols + ` FROM deployments`
	conds, args := []string{}, []any{}
	if filter.ProjectID > 0 {
		conds = append(conds, `project_id = ?`)
		args = append(args, filter.ProjectID)
	}
	if filter.Status != "" {
		conds = append(conds, `status = ?`)
		args = append(args, string(filter.Status))
	}
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, " AND ")
	}
	q += ` ORDER BY id DESC`
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	q += ` LIMIT ? OFFSET ?`
	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Deployment
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *deploymentRepo) Count(ctx context.Context, filter domain.DeploymentFilter) (int64, error) {
	q := `SELECT COUNT(*) FROM deployments`
	args := []any{}
	if filter.ProjectID > 0 {
		q += ` WHERE project_id = ?`
		args = append(args, filter.ProjectID)
	}
	var n int64
	err := r.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func (r *deploymentRepo) UpdateStatus(ctx context.Context, id int64, status domain.DeploymentStatus, errMsg string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE deployments SET status = ?, error = ? WHERE id = ?`, string(status), errMsg, id)
	return err
}

func (r *deploymentRepo) SetRunning(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE deployments SET status = ?, started_at = ? WHERE id = ?`,
		string(domain.StatusRunning), time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (r *deploymentRepo) SetFinished(ctx context.Context, id int64, status domain.DeploymentStatus, errMsg string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE deployments SET status = ?, error = ?, finished_at = ? WHERE id = ?`,
		string(status), errMsg, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (r *deploymentRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM deployments WHERE id = ?`, id)
	return err
}

func scanDeployment(r rowScanner) (*domain.Deployment, error) {
	var d domain.Deployment
	var trigger, status string
	var started, finished sql.NullString
	if err := r.Scan(&d.ID, &d.ProjectID, &trigger, &status, &d.GitRef, &d.Sha, &d.ShortSha, &d.Error, &started, &finished); err != nil {
		return nil, err
	}
	d.Trigger = domain.Trigger(trigger)
	d.Status = domain.DeploymentStatus(status)
	if started.Valid {
		t, _ := parseTime(started.String)
		t = t.UTC()
		d.StartedAt = &t
	}
	if finished.Valid {
		t, _ := parseTime(finished.String)
		t = t.UTC()
		d.FinishedAt = &t
	}
	return &d, nil
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}