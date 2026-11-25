import { useState } from "react";
import { Link, createFileRoute, useNavigate } from "@tanstack/react-router";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ArrowDownRight, ArrowRight, ArrowUpRight, Bell, CheckCheck, ChevronRight, Hourglass, Plug, Send } from "lucide-react";
import { Page, EmptyState, useDocTitle } from "@/components/page";
import { Skeleton } from "@/components/ui/skeleton";
import { Segmented } from "@/components/ui/tabs";
import { LevelBar, StatusDot, statusLabel } from "@/components/status";
import { Badge } from "@/components/ui/badge";
import { Sparkline } from "@/components/sparkline";
import { VolumeChart } from "@/features/overview/volume-chart";
import { connectionsQuery } from "@/features/connections/queries";
import { KindTile } from "@/features/connections/kinds";
import { alertsQuery } from "@/features/alerts/queries";
import { api, unwrap } from "@/lib/api/client";
import { bytes, timeAgo } from "@/lib/format";
import { liveStatus } from "@/lib/sse";
import { useArrivals, useCountUp, useNow } from "@/lib/hooks";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/_app/")({
  component: Overview,
});

const overviewQuery = { queryKey: ["overview"], queryFn: () => unwrap(api.GET("/overview")), staleTime: 15_000 };

function greeting() {
  const h = new Date().getHours();
  return h < 5 ? "Working late" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function Overview() {
  useDocTitle("Overview");
  const { data: o } = useQuery(overviewQuery);
  const { data: conns } = useQuery(connectionsQuery);
  const [range, setRange] = useState<"hour" | "day">("hour");

  const delivered = (o?.sent24h ?? 0) + (o?.failed24h ?? 0);
  const rate = delivered ? Math.round(((o?.sent24h ?? 0) / delivered) * 1000) / 10 : null;
  const down = (conns ?? []).filter((c) => ["needs_action", "disconnected", "degraded"].includes(c.status));
  const healthy = (conns ?? []).filter((c) => c.status === "healthy").length;
  const delta = o ? o.alerts24h - o.alertsPrev24h : 0;
  const hourlyTotals = o?.hourly.map((p) => p.info + p.warning + p.critical);
  const points = o ? (range === "hour" ? o.hourly : o.daily) : undefined;
  const rangeTotal = points?.reduce((n, p) => n + p.info + p.warning + p.critical, 0);

  return (
    <Page wide>
      <div className="mb-8 flex flex-wrap items-end justify-between gap-4">
        <div className="space-y-1.5">
          <p className="text-[13px] text-fg-subtle">
            {new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" })}
          </p>
          <h1 className="text-2xl font-semibold leading-tight tracking-[-0.02em]">{greeting()}</h1>
          <p className="text-[13px] text-fg-muted">
            {!o || !conns ? (
              "Gathering the latest numbers…"
            ) : down.length ? (
              <>Some connections need a look. Alerts for them are held until they're back.</>
            ) : o.alerts24h ? (
              <>Everything is flowing. {o.alerts24h.toLocaleString()} alerts in the last day.</>
            ) : (
              <>All quiet. Nothing has been sent in the last 24 hours.</>
            )}
          </p>
        </div>
        <LivePill />
      </div>

      {down.length > 0 && (
        <Link
          to="/connections/$id"
          params={{ id: down[0].id }}
          className="group relative mb-6 flex animate-slide-up items-center gap-3 overflow-hidden rounded-xl border border-danger/25 bg-danger/[0.06] px-4 py-3 text-[13px] transition-colors hover:bg-danger/[0.1]"
        >
          <div aria-hidden className="absolute inset-y-0 left-0 w-0.5 bg-danger shadow-[0_0_12px_oklch(0.68_0.2_25)]" />
          <StatusDot status={down[0].status} />
          <span className="flex-1">
            <span className="font-medium">{down[0].name}</span> <span className="text-fg-muted">is {statusLabel(down[0].status).toLowerCase()}</span>
            {down[0].statusReason && <span className="text-fg-subtle"> · {down[0].statusReason}</span>}
            {down.length > 1 && <span className="text-fg-muted"> and {down.length - 1} more</span>}
          </span>
          <span className="flex items-center gap-1 text-xs text-fg-muted transition-colors group-hover:text-fg">
            Fix it <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
          </span>
        </Link>
      )}

      <div className="stagger grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat
          to="/alerts"
          icon={Bell}
          label="Alerts · 24h"
          value={o?.alerts24h}
          foot={
            o && (o.alerts24h || o.alertsPrev24h) ? (
              <span className={cn("flex items-center gap-0.5", delta > 0 ? "text-fg-muted" : "text-fg-subtle")}>
                {delta >= 0 ? <ArrowUpRight className="size-3" /> : <ArrowDownRight className="size-3" />}
                {Math.abs(delta).toLocaleString()} vs previous day
              </span>
            ) : (
              "no activity yet"
            )
          }
          spark={hourlyTotals}
        />
        <Stat
          to="/alerts"
          search={o && o.failed24h > 0 ? { status: "failed" } : undefined}
          icon={CheckCheck}
          label="Delivered · 24h"
          value={rate ?? undefined}
          empty={o && rate === null ? "—" : undefined}
          suffix="%"
          decimals={rate !== null && rate % 1 ? 1 : 0}
          foot={o ? `${o.sent24h.toLocaleString()} sent · ${o.failed24h.toLocaleString()} failed` : undefined}
          tone={o && o.failed24h > 0 ? "warn" : undefined}
          meter={rate ?? undefined}
        />
        <Stat to="/alerts" search={{ status: "held" }} icon={Hourglass} label="Held" value={o?.held} foot={o ? (o.held ? "waiting for a connection" : "nothing waiting") : undefined} tone={o?.held ? "orange" : undefined} />
        <Stat
          to="/connections"
          icon={Plug}
          label="Connections"
          value={conns ? healthy : undefined}
          suffix={conns ? ` / ${conns.length}` : undefined}
          foot={conns ? (down.length ? `${down.length} need${down.length === 1 ? "s" : ""} attention` : conns.length ? "all healthy" : "none yet") : undefined}
          tone={down.length ? "danger" : undefined}
          health={conns?.map((c) => c.status)}
        />
      </div>

      <div className="mt-3 grid gap-3 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="surface min-w-0 animate-rise rounded-xl p-5 [animation-delay:120ms]">
          <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-sm font-medium">Alert volume</h2>
              <p className="mt-0.5 text-xs text-fg-subtle tabular">
                {rangeTotal === undefined ? " " : `${rangeTotal.toLocaleString()} in the last ${range === "hour" ? "24 hours" : "7 days"}`}
              </p>
            </div>
            <Segmented
              value={range}
              onChange={setRange}
              options={[
                { value: "hour", label: "24 hours" },
                { value: "day", label: "7 days" },
              ]}
            />
          </div>
          {points ? <VolumeChart key={range} points={points} unit={range} /> : <Skeleton className="h-[206px]" />}
        </div>

        <div className="surface flex animate-rise flex-col rounded-xl [animation-delay:160ms]">
          <div className="flex items-center justify-between px-4 pt-4 pb-2">
            <h2 className="text-sm font-medium">Connections</h2>
            <Link to="/connections" className="flex items-center gap-0.5 text-xs text-fg-subtle transition-colors hover:text-fg">
              All <ChevronRight className="size-3" />
            </Link>
          </div>
          {!conns ? (
            <div className="space-y-2 p-4 pt-2">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-10" />
              ))}
            </div>
          ) : !conns.length ? (
            <EmptyState
              icon={Plug}
              title="No connections"
              description="Connect WhatsApp, Discord or email to start sending."
              className="m-3 border-0 py-8"
              action={
                <Link to="/connections/new" className="text-[13px] font-medium text-accent hover:underline">
                  Add one
                </Link>
              }
            />
          ) : (
            <div className="flex-1 px-2 pb-2">
              {conns.map((c) => (
                <Link key={c.id} to="/connections/$id" params={{ id: c.id }} className="group flex items-center gap-3 rounded-lg px-2 py-2 transition-colors hover:bg-surface-2">
                  <KindTile kind={c.kind} className="size-8 rounded-md" />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13px]">{c.name}</div>
                    <div className="truncate text-[11px] text-fg-subtle">{statusLabel(c.status)} · checked {timeAgo(c.lastCheckAt)}</div>
                  </div>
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

function LivePill() {
  const live = liveStatus.use();
  return (
    <div
      className={cn(
        "flex items-center gap-2 rounded-full border px-3 py-1 text-xs transition-colors",
        live === "live" ? "border-ok/20 bg-ok/[0.06] text-ok" : "border-border bg-surface text-fg-subtle",
      )}
      title={live === "live" ? "Updates stream in as they happen" : "Reconnecting to live updates"}
    >
      <span className="relative flex size-1.5">
        {live === "live" && <span className="absolute inset-0 animate-ping rounded-full bg-ok opacity-60" />}
        <span className={cn("relative size-1.5 rounded-full", live === "live" ? "bg-ok" : "bg-fg-subtle")} />
      </span>
      {live === "live" ? "Live" : live === "offline" ? "Reconnecting" : "Connecting"}
    </div>
  );
}

function Stat({
  to,
  search,
  icon: Icon,
  label,
  value,
  suffix,
  decimals = 0,
  empty,
  foot,
  tone,
  spark,
  meter,
  health,
}: {
  to: "/alerts" | "/connections";
  search?: { status: "failed" | "held" };
  icon: typeof Bell;
  label: string;
  value?: number;
  suffix?: string;
  decimals?: number;
  empty?: string;
  foot?: React.ReactNode;
  tone?: "warn" | "orange" | "danger";
  spark?: number[];
  meter?: number;
  health?: string[];
}) {
  const n = useCountUp(value);
  const loading = value === undefined && !empty;
  return (
    <Link to={to} search={search} className="surface lift group relative flex flex-col overflow-hidden rounded-xl px-4 pt-3.5 pb-3">
      <div className="flex items-center justify-between">
        <span className="text-xs text-fg-subtle">{label}</span>
        <Icon className={cn("size-3.5 text-fg-subtle transition-colors group-hover:text-fg-muted", tone === "danger" && "text-danger", tone === "orange" && "text-orange", tone === "warn" && "text-warn")} />
      </div>
      {loading ? (
        <Skeleton className="mt-2 h-7 w-20" />
      ) : (
        <div className={cn("mt-1 text-[26px] font-semibold leading-tight tracking-tight tabular", tone === "danger" && "text-danger", tone === "orange" && "text-orange", tone === "warn" && "text-warn")}>
          {empty ?? n.toLocaleString(undefined, { minimumFractionDigits: decimals, maximumFractionDigits: decimals })}
          {suffix && !empty && <span className="text-base font-medium text-fg-subtle">{suffix}</span>}
        </div>
      )}
      <div className="mt-0.5 truncate text-xs text-fg-subtle">{foot ?? " "}</div>
      <div className="mt-auto pt-3">
        {spark ? (
          <Sparkline values={spark} className="-mx-1 h-7" />
        ) : meter !== undefined ? (
          <div className="h-1.5 overflow-hidden rounded-full bg-surface-3">
            <div
              className={cn("h-full origin-left rounded-full transition-[width] duration-700 ease-[var(--ease-out-expo)]", meter >= 99 ? "bg-ok" : meter >= 90 ? "bg-warn" : "bg-danger")}
              style={{ width: `${meter}%` }}
            />
          </div>
        ) : health && health.length ? (
          <div className="flex h-1.5 gap-1">
            {health.map((s, i) => (
              <div
                key={i}
                className={cn(
                  "flex-1 rounded-full",
                  s === "healthy" ? "bg-ok/80" : s === "degraded" ? "bg-warn" : s === "disconnected" ? "bg-orange" : s === "needs_action" ? "bg-danger" : "bg-surface-3",
                )}
              />
            ))}
          </div>
        ) : (
          <div className="h-1.5 rounded-full bg-surface-3/60" />
        )}
      </div>
    </Link>
  );
}

function RecentAlerts() {
  useNow();
  const navigate = useNavigate();
  const { data } = useInfiniteQuery(alertsQuery({}));
  const items = data?.pages[0]?.items.slice(0, 8);
  const fresh = useArrivals(items?.map((a) => a.id));
  return (
    <section className="mt-8 animate-rise [animation-delay:200ms]">
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-sm font-medium">Recent alerts</h2>
        <Link to="/alerts" className="flex items-center gap-0.5 text-xs text-fg-subtle transition-colors hover:text-fg">
          View all <ChevronRight className="size-3" />
        </Link>
      </div>
      {!items ? (
        <div className="space-y-2">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-14" />
          ))}
        </div>
      ) : !items.length ? (
        <EmptyState
          icon={Send}
          title="No alerts yet"
          description="Create a project and an API key, then send your first alert. It'll show up here the moment it arrives."
          action={
            <Link to="/projects" className="text-[13px] font-medium text-accent hover:underline">
              Go to projects
            </Link>
          }
        />
      ) : (
        <div className="surface overflow-hidden rounded-xl">
          {items.map((a) => (
            <button
              key={a.id}
              onClick={() => navigate({ to: "/alerts", search: { alert: a.id } })}
              className={cn(
                "group flex w-full items-center gap-3 border-b border-border px-4 py-2.5 text-left transition-colors last:border-0 hover:bg-surface-2/60",
                fresh.has(a.id) && "animate-row-in",
              )}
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
              <ChevronRight className="size-3.5 shrink-0 -translate-x-1 text-fg-subtle opacity-0 transition-all group-hover:translate-x-0 group-hover:opacity-100" />
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
