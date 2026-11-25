import { Link, createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plug, Plus, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Badge } from "@/components/ui/badge";
import { StatusBadge } from "@/components/status";
import { connectionsQuery, type Connection } from "@/features/connections/queries";
import { KindTile, kindLabel } from "@/features/connections/kinds";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { plural, timeAgo } from "@/lib/format";

export const Route = createFileRoute("/_app/connections/")({
  component: Connections,
});

function Connections() {
  const { data, isLoading } = useQuery(connectionsQuery);
  return (
    <Page wide>
      <PageHeader
        title="Connections"
        description="Accounts Raven sends through. Shared by every project."
        actions={
          <Button variant="primary" asChild>
            <Link to="/connections/new">
              <Plus /> Add connection
            </Link>
          </Button>
        }
      />
      {isLoading ? (
        <div className="surface overflow-hidden rounded-xl">
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex items-center gap-4 border-b border-border px-4 py-3 last:border-0">
              <Skeleton className="size-9 rounded-lg" />
              <div className="flex-1 space-y-1.5">
                <Skeleton className="h-3.5 w-40" />
                <Skeleton className="h-3 w-64" />
              </div>
            </div>
          ))}
        </div>
      ) : !data?.length ? (
        <EmptyState
          icon={Plug}
          title="No connections yet"
          description="Connect WhatsApp, Discord or email, then add them as destinations in a project."
          action={
            <Button variant="primary" asChild>
              <Link to="/connections/new">
                <Plus /> Add connection
              </Link>
            </Button>
          }
        />
      ) : (
        <div className="surface stagger overflow-hidden rounded-xl">
          {data.map((c) => (
            <ConnectionRow key={c.id} c={c} />
          ))}
        </div>
      )}
    </Page>
  );
}

function ConnectionRow({ c }: { c: Connection }) {
  const qc = useQueryClient();
  const check = useMutation({
    mutationFn: () => unwrap(api.POST("/connections/{id}/check", { params: { path: { id: c.id } } })),
    onSuccess: (nc) => {
      qc.invalidateQueries({ queryKey: ["connections"] });
      if (nc.status === "healthy") toast.success(`${c.name} is healthy`);
      else toast.error(`${c.name}: ${nc.statusReason || nc.status}`);
    },
    onError: (e) => toast.error(errorMessage(e)),
  });
  const bad = c.status === "needs_action" || c.status === "disconnected" || c.status === "degraded";
  return (
    <div className="group relative flex items-center gap-4 border-b border-border bg-surface px-4 py-3 transition-colors last:border-0 hover:bg-surface-2/50">
      {bad && <span aria-hidden className="absolute inset-y-2 left-0 w-0.5 rounded-r-full bg-danger shadow-[0_0_8px_oklch(0.68_0.2_25)]" />}
      <KindTile kind={c.kind} />
      <Link to="/connections/$id" params={{ id: c.id }} className="min-w-0 flex-1 after:absolute after:inset-0 after:content-['']">
        <div className="flex items-center gap-2">
          <span className="truncate text-[13px] font-medium">{c.name}</span>
          {c.heldCount > 0 && <Badge tone="orange">{plural(c.heldCount, "held alert")}</Badge>}
        </div>
        <div className="truncate text-xs text-fg-subtle">
          {bad && c.statusReason ? (
            <span className="text-fg-muted">{c.statusReason}</span>
          ) : (
            <>
              {kindLabel(c.kind)} · {plural(c.destinationCount, "destination")} · checked {timeAgo(c.lastCheckAt)}
            </>
          )}
        </div>
      </Link>
      <span className="relative z-10">
        <StatusBadge status={c.status} reason={c.statusReason || undefined} />
      </span>
      <Button variant="ghost" size="icon-sm" className="relative z-10" onClick={() => check.mutate()} disabled={check.isPending || c.status === "pending_link"} aria-label="Check now">
        <RefreshCw className={check.isPending ? "animate-spin" : "transition-transform duration-500 group-hover:rotate-90"} />
      </Button>
    </div>
  );
}
