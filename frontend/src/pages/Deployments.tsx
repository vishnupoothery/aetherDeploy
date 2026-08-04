import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api/client";
import type { Deployment, DeploymentStatus } from "../api/types";
import StatusBadge, { timeAgo } from "../components/StatusBadge";

const statuses: (DeploymentStatus | "")[] = ["", "queued", "running", "success", "failed", "cancelled"];

export default function Deployments() {
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [status, setStatus] = useState<DeploymentStatus | "">("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    const load = () => {
      api
        .deployments({ status: status || undefined, limit: 100 })
        .then((r) => alive && setDeployments(r.deployments))
        .catch((e) => alive && setError(e.message));
    };
    load();
    const id = setInterval(load, 4000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [status]);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold">Deployments</h1>
        <select
          value={status}
          onChange={(e) => setStatus(e.target.value as DeploymentStatus | "")}
          className="bg-slate-800 border border-slate-700 rounded-md px-3 py-1.5 text-sm"
        >
          {statuses.map((s) => (
            <option key={s || "all"} value={s}>
              {s || "All statuses"}
            </option>
          ))}
        </select>
      </div>
      {error && <div className="text-red-400 text-sm">{error}</div>}
      <div className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden">
        <div className="divide-y divide-slate-800">
          {deployments.length === 0 && (
            <div className="p-6 text-sm text-slate-500">No deployments match.</div>
          )}
          {deployments.map((d) => (
            <Link
              key={d.id}
              to={`/deployments/${d.id}`}
              className="flex items-center justify-between px-4 py-3 hover:bg-slate-800/50"
            >
              <div>
                <div className="text-sm">
                  <span className="text-slate-300">{d.project_name ?? `Project #${d.project_id}`}</span>
                  <span className="text-slate-600 mx-2">·</span>
                  <span className="font-mono text-xs">{d.short_sha || "—"}</span>
                </div>
                <div className="text-xs text-slate-500 mt-0.5">
                  #{d.id} · {d.trigger} · {timeAgo(d.started_at)}
                </div>
              </div>
              <StatusBadge status={d.status} />
            </Link>
          ))}
        </div>
      </div>
    </div>
  );
}