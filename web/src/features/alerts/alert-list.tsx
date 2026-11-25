import { useEffect, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Bell, CheckCircle2, Clock, Repeat, Search, XCircle } from "lucide-react";
import { EmptyState } from "@/components/page";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Badge } from "@/components/ui/badge";
import { LevelBar } from "@/components/status";
import { projectsQuery } from "@/features/projects/queries";
import { timeAgo } from "@/lib/format";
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
        <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search subject or message" className="pl-8" />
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
    </div>
  );
}

export function AlertList({ filters, onOpen, selected }: { filters: AlertFilters; onOpen: (id: string) => void; selected?: string }) {
  const q = useInfiniteQuery(alertsQuery(filters));
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const sentinel = useRef<HTMLDivElement>(null);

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
      <div className="space-y-2">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-14" />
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
    <div className="overflow-hidden rounded-lg border border-border">
      {items.map((a) => (
        <AlertRow key={a.id} a={a} onOpen={onOpen} active={a.id === selected} showProject={!filters.project} />
      ))}
      <div ref={sentinel} className="h-px" />
      {q.isFetchingNextPage && <div className="bg-surface py-3 text-center text-xs text-fg-subtle">Loading more…</div>}
    </div>
  );
}

function AlertRow({ a, onOpen, active, showProject }: { a: AlertSummary; onOpen: (id: string) => void; active: boolean; showProject: boolean }) {
  return (
    <button
      onClick={() => onOpen(a.id)}
      className={`flex w-full items-center gap-3 border-b border-border px-4 py-2.5 text-left transition-colors last:border-0 ${active ? "bg-surface-2" : "bg-surface hover:bg-surface-2/50"}`}
    >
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
      <time className="w-16 shrink-0 text-right text-xs text-fg-subtle tabular">{timeAgo(a.createdAt)}</time>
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
