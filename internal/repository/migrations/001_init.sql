-- 001_init.sql
-- Initial AetherDeploy schema.

CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'admin',
    created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT NOT NULL UNIQUE,
    repo_url        TEXT NOT NULL,
    branch          TEXT NOT NULL DEFAULT 'main',
    deployment_type TEXT NOT NULL,
    build_type      TEXT NOT NULL,
    build_config    TEXT NOT NULL DEFAULT '{}',
    env_json        TEXT NOT NULL DEFAULT '[]',
    webhook_secret  TEXT NOT NULL DEFAULT '',
    proxy_config    TEXT NOT NULL DEFAULT '{}',
    health_config   TEXT NOT NULL DEFAULT '{}',
    auto_deploy     INTEGER NOT NULL DEFAULT 1,
    created_by      INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS deployments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    trigger     TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'queued',
    git_ref     TEXT NOT NULL DEFAULT '',
    sha         TEXT NOT NULL DEFAULT '',
    short_sha   TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    started_at  TEXT,
    finished_at TEXT,
    created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS deployment_logs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    deployment_id INTEGER NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
    seq           INTEGER NOT NULL,
    stream        TEXT NOT NULL DEFAULT 'system',
    line          TEXT NOT NULL,
    ts            TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_logs_deployment ON deployment_logs(deployment_id, seq);

CREATE TABLE IF NOT EXISTS webhook_events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    delivery_id TEXT NOT NULL,
    event       TEXT NOT NULL,
    ref         TEXT NOT NULL,
    sha         TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'received',
    received_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_events_project ON webhook_events(project_id, id);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_deployments_project ON deployments(project_id, id);