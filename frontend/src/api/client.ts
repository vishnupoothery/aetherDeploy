import type {
  DashboardData,
  Deployment,
  DeploymentLog,
  Project,
  SettingsInfo,
  WebhookEvent,
} from "./types";

const TOKEN_KEY = "aetherdeploy_token";

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token);
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;

  const res = await fetch(`/api${path}`, { ...init, headers });
  if (res.status === 401) {
    clearToken();
    window.location.href = "/login";
    throw new ApiError(401, "unauthorized");
  }
  if (!res.ok) {
    let message = res.statusText;
    try {
      const body = await res.json();
      if (body.error) message = body.error;
    } catch {
      /* non-json body */
    }
    throw new ApiError(res.status, message);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export const api = {
  login: (username: string, password: string) =>
    request<{ token: string }>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),

  me: () => request<{ username: string; role: string }>("/auth/me"),

  settings: () => request<SettingsInfo>("/settings"),

  dashboard: () => request<DashboardData>("/dashboard"),

  projects: () =>
    request<{ projects: Project[] }>("/projects").then((r) => r.projects),
  project: (id: number) => request<Project>(`/projects/${id}`),
  createProject: (p: Partial<Project>) =>
    request<Project>("/projects", { method: "POST", body: JSON.stringify(p) }),
  updateProject: (id: number, p: Partial<Project>) =>
    request<Project>(`/projects/${id}`, { method: "PUT", body: JSON.stringify(p) }),
  deleteProject: (id: number) =>
    request<void>(`/projects/${id}`, { method: "DELETE" }),
  regenerateSecret: (id: number) =>
    request<{ webhook_secret: string }>(`/projects/${id}/secret`, { method: "POST" }),
  deploy: (id: number, ref?: string) =>
    request<Deployment>(`/projects/${id}/deploy`, {
      method: "POST",
      body: JSON.stringify({ ref }),
    }),

  deployments: (params?: { project_id?: number; status?: string; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.project_id) qs.set("project_id", String(params.project_id));
    if (params?.status) qs.set("status", params.status);
    if (params?.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs}` : "";
    return request<{ deployments: Deployment[]; count: number }>(`/deployments${suffix}`);
  },
  deployment: (id: number) => request<Deployment>(`/deployments/${id}`),
  deploymentLogs: (id: number, after = 0) =>
    request<{ logs: DeploymentLog[] }>(`/deployments/${id}/logs?after=${after}`),
  retryDeployment: (id: number) =>
    request<Deployment>(`/deployments/${id}/retry`, { method: "POST" }),
  cancelDeployment: (id: number) =>
    request<void>(`/deployments/${id}/cancel`, { method: "POST" }),

  events: (params?: { project_id?: number; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.project_id) qs.set("project_id", String(params.project_id));
    if (params?.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs}` : "";
    return request<{ events: WebhookEvent[] }>(`/webhooks/events${suffix}`);
  },
};

export function streamDeploymentLogs(deploymentId: number, onLine: (line: DeploymentLog) => void): () => void {
  const es = new EventSource(`/api/deployments/${deploymentId}/logs/stream`);
  es.onmessage = (ev) => {
    try {
      onLine(JSON.parse(ev.data) as DeploymentLog);
    } catch {
      /* ignore malformed frames */
    }
  };
  return () => es.close();
}
