import { useEffect, useState } from "react";
import { api } from "../api/client";
import type { SettingsInfo, WebhookEvent } from "../api/types";
import { timeAgo } from "../components/StatusBadge";

export default function Settings() {
  const [info, setInfo] = useState<SettingsInfo | null>(null);
  const [events, setEvents] = useState<WebhookEvent[]>([]);

  useEffect(() => {
    api.settings().then(setInfo).catch(() => {});
    const loadEvents = () =>
      api.events({ limit: 50 }).then((r) => setEvents(r.events)).catch(() => {});
    loadEvents();
    const id = setInterval(loadEvents, 8000);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="space-y-6 max-w-4xl">
      <h1 className="text-xl font-semibold">Settings</h1>

      <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 grid grid-cols-2 gap-4 text-sm">
        <Row label="Version">{info?.version ?? "…"}</Row>
        <Row label="Install time">{info?.install_time ?? "…"}</Row>
        <Row label="Webhook endpoint">
          <code className="text-xs">{window.location.origin}/api/webhooks/github/&lt;project-id&gt;</code>
        </Row>
      </div>

      <section className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden">
        <div className="px-4 py-3 border-b border-slate-800 text-sm font-medium">
          Webhook activity
        </div>
        <div className="divide-y divide-slate-800">
          {events.length === 0 && (
            <div className="p-4 text-sm text-slate-500">No webhook deliveries yet.</div>
          )}
          {events.map((ev) => (
            <div key={ev.id} className="flex items-center justify-between px-4 py-3 text-sm">
              <div>
                <span className="font-mono text-xs text-slate-400">{ev.delivery_id}</span>
                <span className="mx-2 text-slate-600">·</span>
                <span className="text-slate-200 truncate">{ev.ref}</span>
              </div>
              <div className="flex items-center gap-3">
                <span className="text-xs text-slate-500">{timeAgo(ev.received_at)}</span>
                <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300">
                  {ev.status}
                </span>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="text-xs text-slate-500 mb-0.5">{label}</div>
      <div className="text-slate-200">{children}</div>
    </div>
  );
}