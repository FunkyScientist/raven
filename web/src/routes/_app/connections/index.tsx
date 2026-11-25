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
        <Skeleton className="h-48" />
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
        <div className="overflow-hidden rounded-lg border border-border">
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
    <div className="group flex items-center gap-4 border-b border-border bg-surface px-4 py-3 transition-colors last:border-0 hover:bg-surface-2/40">
      <KindTile kind={c.kind} />
      <Link to="/connections/$id" params={{ id: c.id }} className="min-w-0 flex-1">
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
      <StatusBadge status={c.status} />
      <Button variant="ghost" size="icon-sm" onClick={() => check.mutate()} disabled={check.isPending || c.status === "pending_link"} aria-label="Check now">
        <RefreshCw className={check.isPending ? "animate-spin" : ""} />
      </Button>
    </div>
  );
}
