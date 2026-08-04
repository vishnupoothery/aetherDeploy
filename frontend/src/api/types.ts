export interface EnvVar {
  key: string;
  value: string;
}

export interface BuildConfig {
  go_module?: string;
  node_command?: string;
  python_command?: string;
  out_port?: number;
  static_path?: string;
}

export interface ProxyConfig {
  domain?: string;
  subdomain?: string;
  target_port?: number;
  https_redirect?: boolean;
  compression?: boolean;
  web_sockets?: boolean;
}

export interface HealthConfig {
  path?: string;
  port?: number;
  timeout_seconds?: number;
  retries?: number;
}

export type DeploymentType = "docker-compose" | "dockerfile" | "go-binary" | "node" | "python" | "static";

export interface Project {
  id: number;
  name: string;
  repo_url: string;
  branch: string;
  deployment_type: DeploymentType;
  build_config: BuildConfig;
  env: EnvVar[];
  webhook_secret?: string;
  proxy: ProxyConfig;
  health_check: HealthConfig;
  auto_deploy: boolean;
  created_at: string;
  updated_at: string;
}

export type DeploymentStatus = "queued" | "running" | "success" | "failed" | "cancelled";
export type Trigger = "webhook" | "manual" | "retry" | "rollback";

export interface Deployment {
  id: number;
  project_id: number;
  project_name?: string;
  trigger: Trigger;
  status: DeploymentStatus;
  sha?: string;
  short_sha?: string;
  git_ref?: string;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

export interface DeploymentLog {
  id: number;
  deployment_id: number;
  seq: number;
  stream: string;
  line: string;
}

export interface WebhookEvent {
  id: number;
  project_id: number;
  delivery_id: string;
  event: string;
  ref: string;
  sha: string;
  status: string;
  received_at: string;
}

export interface Metrics {
  cpu_percent: number;
  mem_total: number;
  mem_used: number;
  mem_percent: number;
  disk_total: number;
  disk_used: number;
  disk_percent: number;
  uptime_secs: number;
  os: string;
  arch: string;
}

export interface Container {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  ports: string;
}

export interface DashboardData {
  metrics: Metrics;
  docker: { docker_ok: boolean; server_version?: string; err?: string };
  nginx_ok: boolean;
  containers: Container[];
  projects: Project[];
  recent_deployments: Deployment[];
  queue_pending: number;
  queue_running: number;
  server_uptime: number;
}

export interface SettingsInfo {
  version: string;
  install_time?: string;
}
