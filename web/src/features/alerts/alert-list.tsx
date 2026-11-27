import { useEffect, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Bell, CheckCircle2, ChevronRight, Clock, Repeat, Search, X, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/page";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Badge } from "@/components/ui/badge";
import { LevelBar } from "@/components/status";
import { projectsQuery } from "@/features/projects/queries";
import { timeAgo } from "@/lib/format";
import { useArrivals, useNow } from "@/lib/hooks";
import { cn } from "@/lib/utils";
import { alertsQuery, type AlertFilters, type AlertSummary } from "./queries";

export function AlertFiltersBar({ value, onChange, hideProject }: { value: AlertFilters; onChange: (f: AlertFilters) => void; hideProject?: boolean }) {
  const { data: projects } = useQuery({ ...projectsQuery, enabled: !hideProject });
  const [q, setQ] = useState(value.q ?? "");
  useEffect(() => {
    const t = setTimeout(() => q !== (value.q ?? "") && onChange({ ...value, q: q || undefined }), 300);
    return () => clearTimeout(t);
  }, [q]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <div className="mb-4 flex flex-wrap items-center gap-2">
      <div className="relative min-w-48 flex-1">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-fg-subtle" />
        <Input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => e.key === "Escape" && q && (e.stopPropagation(), setQ(""))}
          placeholder="Search subject, message or alert ID"
          className="pl-8 pr-8"
        />
        {q && (
          <button
            type="button"
            onClick={() => setQ("")}
            className="absolute right-1.5 top-1/2 grid size-6 -translate-y-1/2 animate-pop place-items-center rounded text-fg-subtle transition-colors hover:bg-surface-3 hover:text-fg"
            aria-label="Clear search"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>
      {!hideProject && (
        <Select
          className="w-40"
          value={value.project ?? "all"}
          onValueChange={(v) => onChange({ ...value, project: v === "all" ? undefined : v })}
          options={[{ value: "all", label: "All projects" }, ...(projects ?? []).map((p) => ({ value: p.slug, label: p.name }))]}
        />
      )}
      <Select
        className="w-36"
        value={value.level ?? "all"}
        onValueChange={(v) => onChange({ ...value, level: v === "all" ? undefined : (v as AlertFilters["level"]) })}
        options={[
          { value: "all", label: "All levels" },
          { value: "critical", label: "Critical" },
          { value: "warning", label: "Warning" },
          { value: "info", label: "Info" },
        ]}
      />
      <Select
        className="w-36"
        value={value.status ?? "all"}
        onValueChange={(v) => onChange({ ...value, status: v === "all" ? undefined : (v as AlertFilters["status"]) })}
        options={[
          { value: "all", label: "Any status" },
          { value: "sent", label: "Sent" },
          { value: "failed", label: "Failed" },
          { value: "held", label: "Held" },
          { value: "pending", label: "Queued" },
          { value: "expired", label: "Expired" },
        ]}
      />
      {(value.q || value.level || value.status || (!hideProject && value.project)) && (
        <Button
          variant="ghost"
          className="animate-fade-in"
          onClick={() => {
            setQ("");
            onChange(hideProject ? { project: value.project } : {});
          }}
        >
          <X /> Clear
        </Button>
      )}
    </div>
  );
}

export function AlertList({ filters, onOpen, selected }: { filters: AlertFilters; onOpen: (id: string) => void; selected?: string }) {
  const q = useInfiniteQuery(alertsQuery(filters));
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const sentinel = useRef<HTMLDivElement>(null);
  const fresh = useArrivals(q.data && !q.isPlaceholderData ? items.map((a) => a.id) : undefined, JSON.stringify(filters));
  useNow();

  useEffect(() => {
    const el = sentinel.current;
    if (!el) return;
    const io = new IntersectionObserver((e) => {
      if (e[0].isIntersecting && q.hasNextPage && !q.isFetchingNextPage) q.fetchNextPage();
    });
    io.observe(el);
    return () => io.disconnect();
  }, [q.hasNextPage, q.isFetchingNextPage, q]);

  if (q.isLoading)
    return (
      <div className="surface overflow-hidden rounded-xl">
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} className="flex items-center gap-3 border-b border-border px-4 py-3 last:border-0" style={{ opacity: 1 - i * 0.15 }}>
            <Skeleton className="h-9 w-[3px]" />
            <div className="flex-1 space-y-1.5">
              <Skeleton className="h-3.5 w-1/3" />
              <Skeleton className="h-3 w-1/2" />
            </div>
            <Skeleton className="h-3 w-12" />
          </div>
        ))}
      </div>
    );
  if (!items.length)
    return (
      <EmptyState
        icon={Bell}
        title={filters.q || filters.level || filters.status ? "No matching alerts" : "No alerts yet"}
        description={filters.q || filters.level || filters.status ? "Try clearing the filters." : "Alerts show up here as soon as an app sends one."}
      />
    );

  return (
    <div className="surface overflow-clip rounded-xl">
      <div className="-mb-px">
      {items.map((a, i) => {
        const day = dayLabel(a.createdAt);
        const showDay = i === 0 || dayLabel(items[i - 1].createdAt) !== day;
        return (
          <div key={a.id}>
            {showDay && (
              <div className="sticky top-12 z-[1] flex items-center gap-2 border-b border-border bg-surface/90 px-4 py-1.5 text-[11px] font-medium text-fg-subtle backdrop-blur md:top-0">
                {day}
              </div>
            )}
            <AlertRow a={a} onOpen={onOpen} active={a.id === selected} showProject={!filters.project} fresh={fresh.has(a.id)} />
          </div>
        );
      })}
      </div>
      <div ref={sentinel} className="h-px" />
      {q.isFetchingNextPage && (
        <div className="flex items-center justify-center gap-2 bg-surface py-3 text-xs text-fg-subtle">
          <span className="size-1.5 animate-pulse rounded-full bg-fg-subtle" /> Loading more…
        </div>
      )}
      {!q.hasNextPage && items.length > 20 && <div className="bg-surface py-3 text-center text-xs text-fg-subtle">That's everything.</div>}
    </div>
  );
}

function dayLabel(iso: string) {
  const d = new Date(iso);
  const today = new Date();
  const y = new Date();
  y.setDate(today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return "Today";
  if (d.toDateString() === y.toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "long", month: "short", day: "numeric", year: d.getFullYear() === today.getFullYear() ? undefined : "numeric" });
}

function AlertRow({ a, onOpen, active, showProject, fresh }: { a: AlertSummary; onOpen: (id: string) => void; active: boolean; showProject: boolean; fresh: boolean }) {
  return (
    <button
      onClick={() => onOpen(a.id)}
      className={cn(
        "group relative flex w-full items-center gap-3 border-b border-border px-4 py-2.5 text-left transition-colors",
        active ? "bg-surface-2" : "bg-surface hover:bg-surface-2/60",
        fresh && "animate-row-in",
      )}
    >
      {active && <span aria-hidden className="absolute inset-y-0 left-0 w-0.5 bg-accent" />}
      <LevelBar level={a.level} className="h-9" />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-[13px] font-medium">{a.subject || a.message}</span>
          {a.isTest && <Badge>Test</Badge>}
          {a.isSystem && <Badge tone="accent">System</Badge>}
          {a.repeatCount > 1 && (
            <Badge>
              <Repeat className="size-3" />×{a.repeatCount}
            </Badge>
          )}
        </div>
        <div className="truncate text-xs text-fg-subtle">
          {showProject && <span className="text-fg-muted">{a.projectName} · </span>}
          {a.subject ? a.message : a.tags.join(", ")}
        </div>
      </div>
      <DeliverySummary a={a} />
      <time className="w-16 shrink-0 text-right text-xs text-fg-subtle tabular" title={new Date(a.createdAt).toLocaleString()}>
        {timeAgo(a.createdAt)}
      </time>
      <ChevronRight className="hidden size-3.5 shrink-0 text-fg-subtle opacity-0 transition-opacity group-hover:opacity-100 sm:block" />
    </button>
  );
}

function DeliverySummary({ a }: { a: AlertSummary }) {
  return (
    <div className="hidden items-center gap-2.5 text-xs tabular sm:flex">
      {a.sentCount > 0 && (
        <span className="flex items-center gap-1 text-ok">
          <CheckCircle2 className="size-3.5" />
          {a.sentCount}
        </span>
      )}
      {a.pendingCount > 0 && (
        <span className="flex items-center gap-1 text-warn">
          <Clock className="size-3.5" />
          {a.pendingCount}
        </span>
      )}
      {a.failedCount > 0 && (
        <span className="flex items-center gap-1 text-danger">
          <XCircle className="size-3.5" />
          {a.failedCount}
        </span>
      )}
    </div>
  );
}
