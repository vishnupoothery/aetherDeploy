import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api } from "../api/client";
import type { Deployment, EnvVar, Project } from "../api/types";
import StatusBadge, { timeAgo } from "../components/StatusBadge";

export default function ProjectDetail() {
  const { id } = useParams();
  const projectId = Number(id);
  const [project, setProject] = useState<Project | null>(null);
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [deploying, setDeploying] = useState(false);

  const load = useCallback(() => {
    api
      .project(projectId)
      .then(setProject)
      .catch((e) => setError(e.message));
    api
      .deployments({ project_id: projectId, limit: 10 })
      .then((r) => setDeployments(r.deployments))
      .catch(() => {});
  }, [projectId]);

  useEffect(() => {
    load();
    const interval = setInterval(load, 5000);
    return () => clearInterval(interval);
  }, [load]);

  const deployNow = async () => {
    setDeploying(true);
    try {
      await api.deploy(projectId);
      setTimeout(load, 500);
    } catch (e) {
      setError(e instanceof Error ? e.message : "deploy failed");
    } finally {
      setDeploying(false);
    }
  };

  if (error && !project) return <div className="text-red-400">Failed to load project: {error}</div>;
  if (!project) return <div className="text-slate-500">Loading…</div>;

  return (
    <div className="space-y-6 max-w-5xl">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold">{project.name}</h1>
          <p className="text-sm text-slate-500 mt-0.5">
            {project.deployment_type} · {project.branch} · {project.repo_url}
          </p>
        </div>
        <button
          onClick={deployNow}
          disabled={deploying}
          className="bg-sky-600 hover:bg-sky-500 disabled:opacity-50 text-white rounded-md px-4 py-2 text-sm"
        >
          {deploying ? "Deploying…" : "Deploy now"}
        </button>
      </div>
      {error && <div className="text-red-400 text-sm">{error}</div>}

      <div className="grid md:grid-cols-2 gap-4">
        <ProxyPanel project={project} onSaved={load} />
        <div className="space-y-4">
          <EnvPanel project={project} onSaved={load} />
          <WebhookPanel project={project} onRegenerated={load} />
        </div>
      </div>

      <section className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden">
        <div className="px-4 py-3 border-b border-slate-800 text-sm font-medium">
          Deployments
        </div>
        <div className="divide-y divide-slate-800">
          {deployments.length === 0 && (
            <div className="p-4 text-sm text-slate-500">No deployments yet.</div>
          )}
          {deployments.map((d) => (
            <Link
              key={d.id}
              to={`/deployments/${d.id}`}
              className="flex items-center justify-between px-4 py-3 hover:bg-slate-800/50"
            >
              <div>
                <span className="font-mono text-sm">{d.short_sha || "—"}</span>
                <span className="text-xs text-slate-500 ml-3">{timeAgo(d.started_at)}</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="text-xs text-slate-500">{d.trigger}</span>
                <StatusBadge status={d.status} />
              </div>
            </Link>
          ))}
        </div>
      </section>
    </div>
  );
}

function ProxyPanel({ project, onSaved }: { project: Project; onSaved: () => void }) {
  const [proxy, setProxy] = useState(project.proxy);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  const save = async () => {
    setSaving(true);
    setMsg(null);
    try {
      await api.updateProject(project.id, {
        proxy: { ...proxy, target_port: proxy.target_port || 8080 },
      });
      setMsg("Saved — reverse proxy config updated on next deploy.");
      onSaved();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "save failed");
    } finally {
      setSaving(false);
    }
  };

  const toggle = (k: "https_redirect" | "compression" | "web_sockets") =>
    setProxy({ ...proxy, [k]: !proxy[k] });

  return (
    <section className="bg-slate-900 border border-slate-800 rounded-xl p-4 space-y-3">
      <div className="text-sm font-medium">Reverse proxy</div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Domain">
          <input
            className={inputCls}
            value={proxy.domain ?? ""}
            onChange={(e) => setProxy({ ...proxy, domain: e.target.value })}
            placeholder="app.example.com"
          />
        </Field>
        <Field label="Target port">
          <input
            className={inputCls}
            type="number"
            value={proxy.target_port ?? 8080}
            onChange={(e) => setProxy({ ...proxy, target_port: Number(e.target.value) })}
          />
        </Field>
      </div>
      <div className="flex gap-4 text-sm">
        <label className="flex items-center gap-1.5">
          <input type="checkbox" checked={!!proxy.compression} onChange={() => toggle("compression")} className="accent-sky-500" />
          Compression
        </label>
        <label className="flex items-center gap-1.5">
          <input type="checkbox" checked={!!proxy.web_sockets} onChange={() => toggle("web_sockets")} className="accent-sky-500" />
          WebSockets
        </label>
        <label className="flex items-center gap-1.5">
          <input type="checkbox" checked={!!proxy.https_redirect} onChange={() => toggle("https_redirect")} className="accent-sky-500" />
          HTTPS redirect
        </label>
      </div>
      <div className="flex items-center gap-3">
        <button
          onClick={save}
          disabled={saving}
          className="bg-slate-700 hover:bg-slate-600 disabled:opacity-50 rounded-md px-3 py-1.5 text-sm"
        >
          {saving ? "Saving…" : "Save proxy"}
        </button>
        {msg && <span className="text-xs text-slate-400">{msg}</span>}
      </div>
    </section>
  );
}

function EnvPanel({ project, onSaved }: { project: Project; onSaved: () => void }) {
  const [env, setEnv] = useState<EnvVar[]>(project.env ?? []);
  const [saving, setSaving] = useState(false);

  const update = (i: number, patch: Partial<EnvVar>) =>
    setEnv(env.map((e, j) => (i === j ? { ...e, ...patch } : e)));

  const save = async () => {
    setSaving(true);
    try {
      await api.updateProject(project.id, { env: env.filter((e) => e.key.trim()) });
      onSaved();
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="bg-slate-900 border border-slate-800 rounded-xl p-4 space-y-3">
      <div className="flex items-center justify-between">
        <div className="text-sm font-medium">Environment variables</div>
        <button
          onClick={() => setEnv([...env, { key: "", value: "" }])}
          className="text-xs text-sky-400 hover:text-sky-300"
        >
          + add
        </button>
      </div>
      {env.length === 0 && <div className="text-xs text-slate-500">No variables defined.</div>}
      <div className="space-y-2">
        {env.map((e, i) => (
          <div key={i} className="flex gap-2">
            <input
              className={inputCls + " flex-1"}
              value={e.key}
              placeholder="KEY"
              onChange={(ev) => update(i, { key: ev.target.value })}
            />
            <input
              className={inputCls + " flex-1"}
              value={e.value}
              placeholder="value"
              onChange={(ev) => update(i, { value: ev.target.value })}
            />
            <button onClick={() => setEnv(env.filter((_, j) => i !== j))} className="text-slate-600 hover:text-red-400 text-sm px-1">
              ✕
            </button>
          </div>
        ))}
      </div>
      <button
        onClick={save}
        disabled={saving}
        className="bg-slate-700 hover:bg-slate-600 disabled:opacity-50 rounded-md px-3 py-1.5 text-sm"
      >
        {saving ? "Saving…" : "Save variables"}
      </button>
    </section>
  );
}

function WebhookPanel({ project, onRegenerated }: { project: Project; onRegenerated: () => void }) {
  const [secret, setSecret] = useState(project.webhook_secret ?? "");
  const [shown, setShown] = useState(false);

  const regenerate = async () => {
    const r = await api.regenerateSecret(project.id);
    setSecret(r.webhook_secret);
    setShown(true);
    onRegenerated();
  };

  return (
    <section className="bg-slate-900 border border-slate-800 rounded-xl p-4 space-y-3">
      <div className="text-sm font-medium">GitHub webhook</div>
      <div className="text-xs text-slate-500 break-all bg-slate-800 rounded p-2 font-mono">
        {window.location.origin}/api/webhooks/github/{project.id}
      </div>
      <div>
        <div className="text-xs text-slate-500 mb-1">Secret</div>
        <div className="flex gap-2 items-center">
          <code className="text-xs bg-slate-800 rounded px-2 py-1 flex-1 truncate">
            {shown ? secret : "••••••••••••••••"}
          </code>
          <button
            onClick={() => setShown(!shown)}
            className="text-xs text-slate-400 hover:text-slate-200"
          >
            {shown ? "hide" : "show"}
          </button>
        </div>
      </div>
      <button
        onClick={regenerate}
        className="text-xs text-amber-400/80 hover:text-amber-300"
      >
        Regenerate secret
      </button>
    </section>
  );
}

const inputCls =
  "w-full bg-slate-800 border border-slate-700 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-sky-500";

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="block text-xs text-slate-400 mb-1">{label}</label>
      {children}
    </div>
  );
}