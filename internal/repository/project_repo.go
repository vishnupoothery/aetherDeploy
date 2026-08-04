package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

type projectRepo struct{ db *sql.DB }

var _ domain.ProjectRepository = (*projectRepo)(nil)

const projectCols = `id, name, repo_url, branch, deployment_type, build_type, build_config, env_json,
	webhook_secret, proxy_config, health_config, auto_deploy, created_by, created_at, updated_at`

func (r *projectRepo) Create(ctx context.Context, p *domain.Project) (*domain.Project, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	bc, _ := json.Marshal(p.BuildConfig)
	env, _ := json.Marshal(p.Env)
	pc, _ := json.Marshal(p.Proxy)
	hc, _ := json.Marshal(p.HealthCheck)
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO projects (name, repo_url, branch, deployment_type, build_type, build_config, env_json,
		 webhook_secret, proxy_config, health_config, auto_deploy, created_by, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.Name, p.RepoURL, p.Branch, string(p.DeploymentType), string(p.BuildType), string(bc), string(env),
		p.WebhookSecret, string(pc), string(hc), boolInt(p.AutoDeploy), p.CreatedBy, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	p.ID = id
	return p, nil
}

func (r *projectRepo) FindByID(ctx context.Context, id int64) (*domain.Project, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE id = ?`, id)
	return scanProject(row)
}

func (r *projectRepo) FindAll(ctx context.Context) ([]*domain.Project, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+projectCols+` FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *projectRepo) Update(ctx context.Context, p *domain.Project) error {
	bc, _ := json.Marshal(p.BuildConfig)
	env, _ := json.Marshal(p.Env)
	pc, _ := json.Marshal(p.Proxy)
	hc, _ := json.Marshal(p.HealthCheck)
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET name=?, repo_url=?, branch=?, deployment_type=?, build_type=?,
		 build_config=?, env_json=?, webhook_secret=?, proxy_config=?, health_config=?, auto_deploy=?, updated_at=?
		 WHERE id=?`,
		p.Name, p.RepoURL, p.Branch, string(p.DeploymentType), string(p.BuildType), string(bc), string(env),
		p.WebhookSecret, string(pc), string(hc), boolInt(p.AutoDeploy), now, p.ID)
	return err
}

func (r *projectRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM projects WHERE id=?`, id)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(r rowScanner) (*domain.Project, error) {
	var p domain.Project
	var dt, bt string
	var bc, env, pc, hc string
	var autoDeploy int
	var created, updated string
	if err := r.Scan(&p.ID, &p.Name, &p.RepoURL, &p.Branch, &dt, &bt, &bc, &env,
		&p.WebhookSecret, &pc, &hc, &autoDeploy, &p.CreatedBy, &created, &updated); err != nil {
		return nil, err
	}
	p.DeploymentType = domain.DeploymentType(dt)
	p.BuildType = domain.BuildType(bt)
	_ = json.Unmarshal([]byte(bc), &p.BuildConfig)
	_ = json.Unmarshal([]byte(env), &p.Env)
	_ = json.Unmarshal([]byte(pc), &p.Proxy)
	_ = json.Unmarshal([]byte(hc), &p.HealthCheck)
	p.AutoDeploy = autoDeploy == 1
	if t, err := parseTime(created); err == nil {
		p.CreatedAt = domain.CreatedAt{Time: t}
	}
	if t, err := parseTime(updated); err == nil {
		p.UpdatedAt = domain.CreatedAt{Time: t}
	}
	return &p, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}