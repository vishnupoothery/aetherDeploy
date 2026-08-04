import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api/client";
import type { DashboardData } from "../api/types";
import StatusBadge, { Meter, formatBytes, formatUptime } from "../components/StatusBadge";

export default function Dashboard() {
  const [data, setData] = useState<DashboardData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    const load = () => {
      api
        .dashboard()
        .then((d) => alive && setData(d))
        .catch((e) => alive && setError(e.message));
    };
    load();
    const id = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, []);

  if (error && !data) return <div className="text-red-400">Failed to load dashboard: {error}</div>;
  if (!data) return <div className="text-slate-500">Loading…</div>;

  const { metrics, docker, nginx_ok, containers, projects, recent_deployments } = data;

  const statCard = (label: string, value: string) => (
    <div className="bg-slate-900 border border-slate-800 rounded-xl p-4">
      <div className="text-xs text-slate-500">{label}</div>
      <div className="text-xl font-semibold mt-1">{value}</div>
    </div>
  );

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold">Dashboard</h1>
        <Link to="/projects" className="text-sm text-sky-400 hover:text-sky-300">
          + New project
        </Link>
      </div>

      <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
        {statCard("CPU", `${metrics.cpu_percent.toFixed(1)}%`)}
        {statCard("Memory", `${formatBytes(metrics.mem_used)} / ${formatBytes(metrics.mem_total)}`)}
        {statCard("Disk", `${formatBytes(metrics.disk_used)} / ${formatBytes(metrics.disk_total)}`)}
        {statCard("Uptime", formatUptime(metrics.uptime_secs))}
      </div>

      <div className="grid md:grid-cols-2 gap-4">
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 space-y-3">
          <div className="text-sm text-slate-400">Resource usage</div>
          <Meter value={metrics.cpu_percent} label="CPU" />
          <Meter value={metrics.mem_percent} label="Memory" color="bg-emerald-500" />
          <Meter value={metrics.disk_percent} label="Disk" color="bg-amber-500" />
        </div>
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-4">
          <div className="text-sm text-slate-400 mb-3">System status</div>
          <div className="space-y-2 text-sm">
            <Row label="Docker">
              {docker.docker_ok ? (
                <span className="text-emerald-400">Operational</span>
              ) : (
                <span className="text-red-400">Unreachable</span>
              )}
            </Row>
            <Row label="Nginx">
              {nginx_ok ? (
                <span className="text-emerald-400">Operational</span>
              ) : (
                <span className="text-slate-400">Not configured</span>
              )}
            </Row>
            <Row label="Queue">{`${data.queue_running} running · ${data.queue_pending} queued`}</Row>
            <Row label="Containers">{containers.length}</Row>
            <Row label="Projects">{projects.length}</Row>
          </div>
        </div>
      </div>

      <div className="grid md:grid-cols-2 gap-4">
        <section className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden">
          <div className="px-4 py-3 border-b border-slate-800 text-sm font-medium">
            Recent deployments
          </div>
          <div className="divide-y divide-slate-800">
            {recent_deployments.length === 0 && (
              <div className="p-4 text-sm text-slate-500">No deployments yet.</div>
            )}
            {recent_deployments.map((d) => (
              <Link
                key={d.id}
                to={`/deployments/${d.id}`}
                className="flex items-center justify-between px-4 py-3 hover:bg-slate-800/50"
              >
                <div>
                  <div className="text-sm font-medium">{d.project_name ?? `#${d.project_id}`}</div>
                  <div className="text-xs text-slate-500">
                    {d.short_sha || "—"} · {d.trigger}
                  </div>
                </div>
                <StatusBadge status={d.status} />
              </Link>
            ))}
          </div>
        </section>

        <section className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden">
          <div className="px-4 py-3 border-b border-slate-800 text-sm font-medium">Containers</div>
          <div className="divide-y divide-slate-800">
            {containers.length === 0 && (
              <div className="p-4 text-sm text-slate-500">No containers reported by Docker.</div>
            )}
            {containers.slice(0, 8).map((c, i) => (
              <div key={c.id ?? i} className="flex items-center justify-between px-4 py-3">
                <div className="text-sm truncate">{c.name}</div>
                <div className="text-xs text-slate-400">{c.state}</div>
              </div>
            ))}
          </div>
        </section>
      </div>
    </div>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between">
      <span className="text-slate-500">{label}</span>
      <span>{children}</span>
    </div>
  );
}