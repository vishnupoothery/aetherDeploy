import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, streamDeploymentLogs } from "../api/client";
import type { Deployment, DeploymentLog } from "../api/types";
import StatusBadge from "../components/StatusBadge";

const streamColors: Record<string, string> = {
  build: "text-sky-300",
  deploy: "text-emerald-300",
  health: "text-amber-300",
  git: "text-fuchsia-300",
  proxy: "text-teal-300",
  system: "text-slate-400",
};

export default function DeploymentDetail() {
  const { id } = useParams();
  const deploymentId = Number(id);
  const [deployment, setDeployment] = useState<Deployment | null>(null);
  const [logs, setLogs] = useState<DeploymentLog[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const bottomRef = useRef<HTMLDivElement>(null);
  const lastSeq = useRef(0);

  useEffect(() => {
    api
      .deployment(deploymentId)
      .then(setDeployment)
      .catch((e) => setError(e.message));
    api
      .deploymentLogs(deploymentId)
      .then((r) => {
        setLogs(r.logs);
        lastSeq.current = r.logs.length ? r.logs[r.logs.length - 1].seq : 0;
        scrollBottom();
      })
      .catch(() => {});

    const poll = setInterval(() => {
      api.deployment(deploymentId).then(setDeployment).catch(() => {});
      api
        .deploymentLogs(deploymentId, lastSeq.current)
        .then((r) => {
          if (r.logs.length) {
            setLogs((prev) => [...prev, ...r.logs]);
            lastSeq.current = r.logs[r.logs.length - 1].seq;
            scrollBottom();
          }
        })
        .catch(() => {});
    }, 2000);

    const close = streamDeploymentLogs(deploymentId, (line) => {
      setLogs((prev) => {
        if (prev.some((l) => l.seq === line.seq)) return prev;
        if (line.seq > lastSeq.current) lastSeq.current = line.seq;
        return [...prev, line];
      });
      scrollBottom();
    });

    return () => {
      clearInterval(poll);
      close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [deploymentId]);

  const scrollBottom = () => {
    requestAnimationFrame(() => {
      bottomRef.current?.scrollIntoView({ behavior: "auto" });
    });
  };

  const filtered = useMemo(
    () => (filter ? logs.filter((l) => l.stream === filter) : logs),
    [logs, filter]
  );

  const retry = async (kind: "retry" | "cancel") => {
    setError(null);
    try {
      if (kind === "retry") await api.retryDeployment(deploymentId);
      else await api.cancelDeployment(deploymentId);
      api.deployment(deploymentId).then(setDeployment).catch(() => {});
    } catch (e) {
      setError(e instanceof Error ? e.message : "action failed");
    }
  };

  if (error && !deployment) return <div className="text-red-400">Failed to load: {error}</div>;
  if (!deployment) return <div className="text-slate-500">Loading…</div>;

  const streams = Array.from(new Set(logs.map((l) => l.stream)));

  return (
    <div className="space-y-4 max-w-6xl">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold">
            Deployment <span className="text-slate-500">#{deployment.id}</span>
          </h1>
          <div className="text-sm text-slate-500 mt-0.5">
            {deployment.project_name && (
              <Link to={`/projects/${deployment.project_id}`} className="text-sky-400 hover:text-sky-300">
                {deployment.project_name}
              </Link>
            )}
            <span className="mx-2">·</span>
            <span className="font-mono">{deployment.sha || deployment.short_sha || "—"}</span>
            <span className="mx-2">·</span>
            {deployment.trigger}
          </div>
          {deployment.error && (
            <div className="text-red-400 text-sm mt-1 break-all">{deployment.error}</div>
          )}
        </div>
        <div className="flex items-center gap-2">
          <StatusBadge status={deployment.status} />
          {(deployment.status === "failed" || deployment.status === "cancelled") && (
            <button
              onClick={() => retry("retry")}
              className="bg-slate-700 hover:bg-slate-600 rounded-md px-3 py-1.5 text-sm"
            >
              Retry
            </button>
          )}
          {(deployment.status === "running" || deployment.status === "queued") && (
            <button
              onClick={() => retry("cancel")}
              className="bg-red-900/40 hover:bg-red-900 text-red-300 rounded-md px-3 py-1.5 text-sm"
            >
              Cancel
            </button>
          )}
          <a
            href={`/api/deployments/${deploymentId}/logs/export`}
            className="bg-slate-800 hover:bg-slate-700 rounded-md px-3 py-1.5 text-sm"
          >
            Export
          </a>
        </div>
      </div>

      <div className="flex items-center gap-3">
        <input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter logs…"
          className="bg-slate-800 border border-slate-700 rounded-md px-3 py-1.5 text-sm w-64"
        />
        <span className="text-xs text-slate-500">{logs.length} lines</span>
        <div className="flex gap-2">
          {streams.map((s) => (
            <span key={s} className={`text-[10px] px-2 py-0.5 rounded-full bg-slate-800 ${streamColors[s] ?? "text-slate-400"}`}>
              {s}
            </span>
          ))}
        </div>
      </div>

      <div className="bg-black/60 border border-slate-800 rounded-xl p-4 text-sm font-mono h-[60vh] overflow-auto">
        {filtered.length === 0 && <div className="text-slate-600">No logs yet.</div>}
        {filtered.map((l, i) => (
          <div key={l.seq || i} className="flex gap-3 py-0.5">
            <span className="text-slate-700 shrink-0 w-6 text-right">{l.seq}</span>
            <span className={`shrink-0 w-16 ${streamColors[l.stream] ?? "text-slate-400"}`}>{l.stream}</span>
            <span className="whitespace-pre-wrap break-all text-slate-200">{l.line}</span>
          </div>
        ))}
        <div ref={bottomRef} />
      </div>
    </div>
  );
}