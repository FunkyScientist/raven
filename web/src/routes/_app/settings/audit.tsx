import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useInfiniteQuery } from "@tanstack/react-query";
import { ScrollText } from "lucide-react";
import { Page, PageHeader, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge, type BadgeTone } from "@/components/ui/badge";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { api, unwrap } from "@/lib/api/client";
import { dateTime } from "@/lib/format";

export const Route = createFileRoute("/_app/settings/audit")({
  component: Audit,
});

const filters = [
  { value: "all", label: "All actions" },
  { value: "login", label: "Sign-ins" },
  { value: "project", label: "Projects" },
  { value: "api_key", label: "API keys" },
  { value: "connection", label: "Connections" },
  { value: "destination", label: "Destinations" },
  { value: "rule", label: "Routing rules" },
  { value: "passkey", label: "Passkeys" },
  { value: "session", label: "Sessions" },
  { value: "settings", label: "Settings" },
];

function tone(action: string): BadgeTone {
  if (action.endsWith(".failed") || action.endsWith(".delete") || action.endsWith(".revoke")) return "danger";
  if (action.endsWith(".create") || action.endsWith(".success")) return "ok";
  return "neutral";
}

function Audit() {
  const [action, setAction] = useState("all");
  const q = useInfiniteQuery({
    queryKey: ["audit", action],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/audit", { params: { query: { before: pageParam || undefined, action: action === "all" ? undefined : action, limit: 50 } } })),
    getNextPageParam: (last) => last.nextCursor || undefined,
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <Page wide>
      <PageHeader
        title="Audit log"
        description="Every sign-in and change made in this dashboard."
        actions={<Select className="w-44" value={action} onValueChange={setAction} options={filters} />}
      />
      {q.isLoading ? (
        <Skeleton className="h-64" />
      ) : items.length === 0 ? (
        <EmptyState icon={ScrollText} title="Nothing here yet" />
      ) : (
        <div className="surface overflow-x-auto rounded-xl">
          <table className="w-full text-[13px]">
            <thead>
              <tr className="border-b border-border bg-surface text-left text-xs text-fg-subtle">
                <th className="px-4 py-2.5 font-medium">Action</th>
                <th className="hidden px-4 py-2.5 font-medium sm:table-cell">Target</th>
                <th className="hidden px-4 py-2.5 font-medium md:table-cell">Details</th>
                <th className="hidden px-4 py-2.5 font-medium lg:table-cell">IP</th>
                <th className="px-4 py-2.5 text-right font-medium">When</th>
              </tr>
            </thead>
            <tbody>
              {items.map((e) => {
                const meta = Object.entries((e.metadata ?? {}) as Record<string, unknown>)
                  .filter(([k]) => k !== "changes")
                  .map(([k, v]) => `${k}: ${typeof v === "object" ? JSON.stringify(v) : String(v)}`)
                  .join(" · ");
                return (
                  <tr key={e.id} className="border-b border-border transition-colors last:border-0 hover:bg-surface-2/40">
                    <td className="px-4 py-2.5" title={meta || undefined}>
                      <Badge tone={tone(e.action)} className="font-mono">
                        {e.action}
                      </Badge>
                    </td>
                    <td className="hidden px-4 py-2.5 text-fg-muted sm:table-cell">{e.targetType || "—"}</td>
                    <td className="hidden max-w-sm truncate px-4 py-2.5 text-fg-muted md:table-cell" title={meta}>
                      {meta || "—"}
                    </td>
                    <td className="hidden px-4 py-2.5 font-mono text-xs text-fg-subtle lg:table-cell">{e.ip}</td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right text-fg-subtle tabular">{dateTime(e.at)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {q.hasNextPage && (
        <div className="mt-4 flex justify-center">
          <Button variant="ghost" onClick={() => q.fetchNextPage()} loading={q.isFetchingNextPage}>
            Load more
          </Button>
        </div>
      )}
    </Page>
  );
}
