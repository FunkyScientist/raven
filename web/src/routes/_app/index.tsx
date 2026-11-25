import { useState } from "react";
import { Link, createFileRoute, useNavigate } from "@tanstack/react-router";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ArrowDownRight, ArrowRight, ArrowUpRight, Bell, Plug } from "lucide-react";
import { Page, PageHeader, EmptyState } from "@/components/page";
import { Skeleton } from "@/components/ui/skeleton";
import { Segmented } from "@/components/ui/tabs";
import { LevelBar, StatusDot, statusLabel } from "@/components/status";
import { Badge } from "@/components/ui/badge";
import { VolumeChart } from "@/features/overview/volume-chart";
import { connectionsQuery } from "@/features/connections/queries";
import { KindIcon } from "@/features/connections/kinds";
import { alertsQuery } from "@/features/alerts/queries";
import { api, unwrap } from "@/lib/api/client";
import { bytes, timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/_app/")({
  component: Overview,
});

const overviewQuery = { queryKey: ["overview"], queryFn: () => unwrap(api.GET("/overview")), staleTime: 15_000 };

function Overview() {
  const { data: o } = useQuery(overviewQuery);
  const { data: conns } = useQuery(connectionsQuery);
  const [range, setRange] = useState<"hour" | "day">("hour");

  const delivered = (o?.sent24h ?? 0) + (o?.failed24h ?? 0);
  const rate = delivered ? Math.round(((o?.sent24h ?? 0) / delivered) * 1000) / 10 : null;
  const down = (conns ?? []).filter((c) => ["needs_action", "disconnected", "degraded"].includes(c.status));
  const delta = o ? o.alerts24h - o.alertsPrev24h : 0;

  return (
    <Page wide>
      <PageHeader title="Overview" description="Connection health and alert activity across every project." />

      {down.length > 0 && (
        <Link
          to="/connections/$id"
          params={{ id: down[0].id }}
          className="mb-6 flex items-center gap-3 rounded-lg border border-danger/25 bg-danger/[0.05] px-4 py-3 text-[13px] transition-colors hover:bg-danger/[0.08]"
        >
          <StatusDot status={down[0].status} />
          <span className="flex-1">
            <span className="font-medium">{down[0].name}</span> <span className="text-fg-muted">is {statusLabel(down[0].status).toLowerCase()}</span>
            {down.length > 1 && <span className="text-fg-muted"> and {down.length - 1} more</span>}
          </span>
          <ArrowRight className="size-4 text-fg-subtle" />
        </Link>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat
          label="Alerts · 24h"
          value={o?.alerts24h.toLocaleString()}
          foot={
            o && (o.alerts24h || o.alertsPrev24h) ? (
              <span className={cn("flex items-center gap-0.5", delta > 0 ? "text-fg-muted" : "text-fg-subtle")}>
                {delta >= 0 ? <ArrowUpRight className="size-3" /> : <ArrowDownRight className="size-3" />}
                {Math.abs(delta)} vs previous day
              </span>
            ) : (
              "no activity yet"
            )
          }
        />
        <Stat label="Delivered · 24h" value={rate === null ? "—" : `${rate}%`} foot={o ? `${o.sent24h.toLocaleString()} sent · ${o.failed24h} failed` : undefined} tone={o && o.failed24h > 0 ? "warn" : undefined} />
        <Stat label="Held" value={o?.held.toLocaleString()} foot={o?.held ? "waiting for a connection" : "nothing waiting"} tone={o?.held ? "orange" : undefined} />
        <Stat
          label="Connections"
          value={conns ? `${conns.filter((c) => c.status === "healthy").length}/${conns.length}` : undefined}
          foot={conns ? (down.length ? `${down.length} need attention` : "all healthy") : undefined}
          tone={down.length ? "danger" : undefined}
        />
      </div>

      <div className="mt-6 grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="min-w-0 rounded-lg border border-border bg-surface p-5">
          <div className="mb-4 flex items-center justify-between gap-3">
            <h2 className="text-sm font-medium">Alert volume</h2>
            <Segmented
              value={range}
              onChange={setRange}
              options={[
                { value: "hour", label: "24 hours" },
                { value: "day", label: "7 days" },
              ]}
            />
          </div>
          {o ? <VolumeChart points={range === "hour" ? o.hourly : o.daily} unit={range} /> : <Skeleton className="h-48" />}
        </div>

        <div className="rounded-lg border border-border bg-surface">
          <div className="flex items-center justify-between px-4 pt-4 pb-2">
            <h2 className="text-sm font-medium">Connections</h2>
            <Link to="/connections" className="text-xs text-fg-subtle hover:text-fg">
              All
            </Link>
          </div>
          {conns && !conns.length ? (
            <EmptyState icon={Plug} title="No connections" className="m-3 border-0 py-8" action={<Link to="/connections/new" className="text-[13px] text-accent hover:underline">Add one</Link>} />
          ) : (
            <div className="px-2 pb-2">
              {conns?.map((c) => (
                <Link key={c.id} to="/connections/$id" params={{ id: c.id }} className="flex items-center gap-3 rounded-md px-2 py-2 transition-colors hover:bg-surface-2">
                  <KindIcon kind={c.kind} className="text-fg-muted" />
                  <span className="min-w-0 flex-1 truncate text-[13px]">{c.name}</span>
                  {c.heldCount > 0 && <Badge tone="orange">{c.heldCount} held</Badge>}
                  <StatusDot status={c.status} />
                </Link>
              ))}
            </div>
          )}
          {o && o.attachmentDiskBytes > 0 && <div className="border-t border-border px-4 py-2.5 text-xs text-fg-subtle">Attachments on disk: {bytes(o.attachmentDiskBytes)}</div>}
        </div>
      </div>

      <RecentAlerts />
    </Page>
  );
}

function Stat({ label, value, foot, tone }: { label: string; value?: string; foot?: React.ReactNode; tone?: "warn" | "orange" | "danger" }) {
  return (
    <div className="rounded-lg border border-border bg-surface px-4 py-3.5">
      <div className="text-xs text-fg-subtle">{label}</div>
      {value === undefined ? (
        <Skeleton className="mt-1.5 h-7 w-16" />
      ) : (
        <div className={cn("mt-1 text-2xl font-semibold tracking-tight tabular", tone === "danger" && "text-danger", tone === "orange" && "text-orange", tone === "warn" && "text-warn")}>{value}</div>
      )}
      {foot && <div className="mt-1 truncate text-xs text-fg-subtle">{foot}</div>}
    </div>
  );
}

function RecentAlerts() {
  const navigate = useNavigate();
  const { data } = useInfiniteQuery(alertsQuery({}));
  const items = data?.pages[0]?.items.slice(0, 8);
  return (
    <section className="mt-6">
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-sm font-medium">Recent alerts</h2>
        <Link to="/alerts" className="text-xs text-fg-subtle hover:text-fg">
          View all
        </Link>
      </div>
      {items && !items.length ? (
        <EmptyState icon={Bell} title="No alerts yet" description="Create a project and an API key, then send your first alert." />
      ) : (
        <div className="overflow-hidden rounded-lg border border-border">
          {(items ?? []).map((a) => (
            <button
              key={a.id}
              onClick={() => navigate({ to: "/alerts", search: { alert: a.id } })}
              className="flex w-full items-center gap-3 border-b border-border bg-surface px-4 py-2.5 text-left transition-colors last:border-0 hover:bg-surface-2/50"
            >
              <LevelBar level={a.level} className="h-8" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[13px]">{a.subject || a.message}</div>
                <div className="truncate text-xs text-fg-subtle">
                  {a.projectName}
                  {a.failedCount > 0 && <span className="text-danger"> · {a.failedCount} failed</span>}
                  {a.pendingCount > 0 && <span className="text-warn"> · {a.pendingCount} pending</span>}
                </div>
              </div>
              <time className="shrink-0 text-xs text-fg-subtle tabular">{timeAgo(a.createdAt)}</time>
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
