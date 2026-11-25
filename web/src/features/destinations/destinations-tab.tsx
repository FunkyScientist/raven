import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MoreHorizontal, Plus, Send, Star, Trash2, Pencil } from "lucide-react";
import { toast } from "sonner";
import { Section, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { Dropdown, DropdownContent, DropdownItem, DropdownSeparator, DropdownTrigger } from "@/components/ui/dropdown";
import { ConfirmDialog } from "@/components/confirm";
import { StatusDot, statusLabel } from "@/components/status";
import { Tooltip } from "@/components/ui/tooltip";
import { KindTile } from "@/features/connections/kinds";
import type { Project } from "@/features/projects/queries";
import { api, errorMessage, unwrap, type Schemas } from "@/lib/api/client";
import { DestinationDialog } from "./destination-dialog";
import { destinationsQuery, targetSummary } from "./queries";

type Destination = Schemas["Destination"];

export function DestinationsTab({ project }: { project: Project }) {
  const qc = useQueryClient();
  const { data } = useQuery(destinationsQuery(project.slug));
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Destination | null>(null);
  const [removing, setRemoving] = useState<Destination | null>(null);

  const update = useMutation({
    mutationFn: ({ id, body }: { id: string; body: Schemas["DestinationPatch"] }) =>
      unwrap(api.PATCH("/projects/{project}/destinations/{destId}", { params: { path: { project: project.slug, destId: id } }, body })),
    onMutate: async ({ id, body }) => {
      const key = destinationsQuery(project.slug).queryKey;
      await qc.cancelQueries({ queryKey: key });
      const prev = qc.getQueryData(key);
      qc.setQueryData(key, (old) => old?.map((d) => (d.id === id ? ({ ...d, ...body } as Destination) : d)));
      return { prev };
    },
    onError: (e, _v, ctx) => {
      qc.setQueryData(destinationsQuery(project.slug).queryKey, ctx?.prev);
      toast.error(errorMessage(e));
    },
    onSettled: () => qc.invalidateQueries({ queryKey: destinationsQuery(project.slug).queryKey }),
  });

  const defaults = data?.filter((d) => d.isDefault && d.enabled).length ?? 0;

  return (
    <Section
      title={project.isSystem ? "System destinations" : "Destinations"}
      description={project.isSystem ? "Where Raven tells you about itself: connections going down, coming back and expiring credentials. Every destination here gets them, except ones on the connection that has the problem." : "Where this project's alerts go. Defaults receive every alert unless routing rules say otherwise."}
      actions={
        <Button variant="primary" onClick={() => setAdding(true)}>
          <Plus /> Add destination
        </Button>
      }
    >
      {data && data.length === 0 ? (
        <EmptyState
          icon={Send}
          title="No destinations yet"
          description="Pick a connection and where it should post: a WhatsApp group, a Discord channel or a list of email addresses."
          action={
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus /> Add destination
            </Button>
          }
        />
      ) : (
        <>
          {data && defaults === 0 && !project.isSystem && (
            <p className="rounded-md border border-warn/20 bg-warn/5 px-3 py-2 text-[13px] text-warn">
              No default destination yet. Alerts without explicit destinations will be rejected. Star one below.
            </p>
          )}
          <div className="surface overflow-hidden rounded-xl">
            {data?.map((d) => (
              <div key={d.id} className={`flex items-center gap-4 border-b border-border bg-surface px-4 py-3 transition-colors last:border-0 hover:bg-surface-2/40 ${d.enabled ? "" : "opacity-55"}`}>
                <KindTile kind={d.connectionKind} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[13px] font-medium">{d.name}</span>
                    {d.isDefault && !project.isSystem && <Badge tone="accent">Default</Badge>}
                    {d.minLevel !== "info" && <Badge>{d.minLevel}+ only</Badge>}
                  </div>
                  <div className="flex items-center gap-1.5 truncate text-xs text-fg-subtle">
                    <span className="font-mono">{d.slug}</span>
                    <span>·</span>
                    <span className="truncate">{targetSummary(d.connectionKind, d.target)}</span>
                  </div>
                </div>
                <Tooltip content={`${d.connectionName}: ${statusLabel(d.connectionStatus)}`}>
                  <Link to="/connections/$id" params={{ id: d.connectionId }} className="hidden items-center gap-2 rounded-md px-2 py-1 text-xs text-fg-muted hover:bg-surface-2 sm:flex">
                    <StatusDot status={d.connectionStatus} />
                    <span className="max-w-32 truncate">{d.connectionName}</span>
                  </Link>
                </Tooltip>
                <Switch checked={d.enabled} onCheckedChange={(enabled) => update.mutate({ id: d.id, body: { enabled } })} aria-label="Enabled" />
                <Dropdown>
                  <DropdownTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label="More">
                      <MoreHorizontal />
                    </Button>
                  </DropdownTrigger>
                  <DropdownContent>
                    {!project.isSystem && (
                      <DropdownItem onSelect={() => update.mutate({ id: d.id, body: { isDefault: !d.isDefault } })}>
                        <Star /> {d.isDefault ? "Remove from defaults" : "Make default"}
                      </DropdownItem>
                    )}
                    <DropdownItem onSelect={() => setEditing(d)}>
                      <Pencil /> Edit
                    </DropdownItem>
                    <DropdownSeparator />
                    <DropdownItem destructive onSelect={() => setRemoving(d)}>
                      <Trash2 /> Remove
                    </DropdownItem>
                  </DropdownContent>
                </Dropdown>
              </div>
            ))}
          </div>
        </>
      )}

      <DestinationDialog project={project} open={adding} onOpenChange={setAdding} />
      <DestinationDialog project={project} open={!!editing} onOpenChange={(o) => !o && setEditing(null)} editing={editing ?? undefined} />
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={`Remove ${removing?.name}?`}
        description="Alerts stop going here. The connection itself stays."
        confirmLabel="Remove"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/projects/{project}/destinations/{destId}", { params: { path: { project: project.slug, destId: removing!.id } } }));
          qc.invalidateQueries({ queryKey: destinationsQuery(project.slug).queryKey });
          qc.invalidateQueries({ queryKey: ["projects"] });
        }}
      />
    </Section>
  );
}
