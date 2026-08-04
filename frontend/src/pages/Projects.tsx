import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import type { DeploymentType, Project } from "../api/types";

const typeLabels: Record<DeploymentType, string> = {
  "docker-compose": "Docker Compose",
  dockerfile: "Dockerfile",
  "go-binary": "Go Binary",
  node: "Node.js",
  python: "Python",
  static: "Static",
};

export default function Projects() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    api
      .projects()
      .then(setProjects)
      .catch((e) => setError(e.message));
  }, []);

  const remove = async (p: Project) => {
    if (!confirm(`Delete project "${p.name}"? This removes its proxy config.`)) return;
    await api.deleteProject(p.id);
    setProjects((ps) => ps.filter((x) => x.id !== p.id));
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold">Projects</h1>
        <button
          onClick={() => setShowForm(true)}
          className="bg-sky-600 hover:bg-sky-500 text-white rounded-md px-3 py-1.5 text-sm"
        >
          + New project
        </button>
      </div>
      {error && <div className="text-red-400 text-sm">{error}</div>}

      {showForm && (
        <NewProjectForm
          onCreated={(p) => {
            setShowForm(false);
            navigate(`/projects/${p.id}`);
          }}
          onCancel={() => setShowForm(false)}
        />
      )}

      <div className="grid md:grid-cols-2 gap-4">
        {projects.length === 0 && !showForm && (
          <div className="text-slate-500 text-sm col-span-full">No projects yet — create your first one.</div>
        )}
        {projects.map((p) => (
          <div
            key={p.id}
            className="bg-slate-900 border border-slate-800 rounded-xl p-4 flex items-center justify-between"
          >
            <div>
              <Link to={`/projects/${p.id}`} className="font-medium hover:text-sky-400">
                {p.name}
              </Link>
              <div className="text-xs text-slate-500 mt-0.5">
                {typeLabels[p.deployment_type]} · {p.branch} · {p.repo_url}
              </div>
              {p.proxy.domain && (
                <div className="text-xs text-sky-400/80 mt-0.5">{p.proxy.domain}</div>
              )}
            </div>
            <div className="flex items-center gap-2">
              {p.auto_deploy && (
                <span className="text-[10px] px-2 py-0.5 rounded-full bg-emerald-900/60 text-emerald-300">
                  auto
                </span>
              )}
              <button
                onClick={() => remove(p)}
                className="text-xs text-slate-600 hover:text-red-400"
                title="Delete project"
              >
                ✕
              </button>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function NewProjectForm({
  onCreated,
  onCancel,
}: {
  onCreated: (p: Project) => void;
  onCancel: () => void;
}) {
  const [form, setForm] = useState({
    name: "",
    repo_url: "",
    branch: "main",
    deployment_type: "dockerfile" as DeploymentType,
    domain: "",
    target_port: 8080,
    auto_deploy: true,
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const p = await api.createProject({
        name: form.name,
        repo_url: form.repo_url,
        branch: form.branch,
        deployment_type: form.deployment_type,
        auto_deploy: form.auto_deploy,
        proxy: {
          domain: form.domain || undefined,
          target_port: form.target_port,
          compression: true,
        },
        health_check: { path: "/" },
      });
      onCreated(p);
    } catch (err) {
      setError(err instanceof Error ? err.message : "create failed");
    } finally {
      setBusy(false);
    }
  };

  const input =
    "w-full bg-slate-800 border border-slate-700 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-sky-500";

  return (
    <form
      onSubmit={submit}
      className="bg-slate-900 border border-slate-800 rounded-xl p-5 space-y-4"
    >
      <div className="grid md:grid-cols-2 gap-4">
        <div>
          <label className="block text-xs text-slate-400 mb-1">Name</label>
          <input
            className={input}
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
            required
            placeholder="my-app"
          />
        </div>
        <div>
          <label className="block text-xs text-slate-400 mb-1">Repository URL</label>
          <input
            className={input}
            value={form.repo_url}
            onChange={(e) => setForm({ ...form, repo_url: e.target.value })}
            required
            placeholder="https://github.com/org/repo.git"
          />
        </div>
        <div>
          <label className="block text-xs text-slate-400 mb-1">Branch</label>
          <input
            className={input}
            value={form.branch}
            onChange={(e) => setForm({ ...form, branch: e.target.value })}
            placeholder="main"
          />
        </div>
        <div>
          <label className="block text-xs text-slate-400 mb-1">Deployment type</label>
          <select
            className={input}
            value={form.deployment_type}
            onChange={(e) =>
              setForm({ ...form, deployment_type: e.target.value as DeploymentType })
            }
          >
            <option value="docker-compose">Docker Compose</option>
            <option value="dockerfile">Dockerfile</option>
            <option value="go-binary">Go Binary</option>
            <option value="node">Node.js</option>
            <option value="python">Python</option>
            <option value="static">Static</option>
          </select>
        </div>
        <div>
          <label className="block text-xs text-slate-400 mb-1">Domain</label>
          <input
            className={input}
            value={form.domain}
            onChange={(e) => setForm({ ...form, domain: e.target.value })}
            placeholder="app.example.com"
          />
        </div>
        <div>
          <label className="block text-xs text-slate-400 mb-1">Target port</label>
          <input
            className={input}
            type="number"
            value={form.target_port}
            onChange={(e) => setForm({ ...form, target_port: Number(e.target.value) })}
          />
        </div>
      </div>
      <label className="flex items-center gap-2 text-sm text-slate-300">
        <input
          type="checkbox"
          checked={form.auto_deploy}
          onChange={(e) => setForm({ ...form, auto_deploy: e.target.checked })}
          className="accent-sky-500"
        />
        Auto-deploy on push
      </label>
      {error && <div className="text-red-400 text-sm">{error}</div>}
      <div className="flex gap-2">
        <button
          disabled={busy}
          className="bg-sky-600 hover:bg-sky-500 disabled:opacity-50 text-white rounded-md px-4 py-1.5 text-sm"
        >
          {busy ? "Creating…" : "Create project"}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="text-slate-400 hover:text-slate-200 rounded-md px-4 py-1.5 text-sm"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}