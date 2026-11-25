import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, CornerDownRight, GitBranch, GripVertical, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Section, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { Field, Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Dropdown, DropdownContent, DropdownItem, DropdownTrigger } from "@/components/ui/dropdown";
import { ConfirmDialog } from "@/components/confirm";
import { LevelBadge } from "@/components/status";
import { KindIcon } from "@/features/connections/kinds";
import type { Project } from "@/features/projects/queries";
import { api, errorMessage, unwrap, type Schemas } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { destinationsQuery, rulesQuery } from "./queries";

type Rule = Schemas["Rule"];
type Destination = Schemas["Destination"];
type Level = "info" | "warning" | "critical";

export function RoutingTab({ project }: { project: Project }) {
  const qc = useQueryClient();
  const { data: rules } = useQuery(rulesQuery(project.slug));
  const { data: dests } = useQuery(destinationsQuery(project.slug));
  const [editing, setEditing] = useState<Rule | "new" | null>(null);
  const [removing, setRemoving] = useState<Rule | null>(null);
  const [order, setOrder] = useState<Rule[]>([]);
  const [dragging, setDragging] = useState<string | null>(null);
  useEffect(() => setOrder(rules ?? []), [rules]);

  const key = rulesQuery(project.slug).queryKey;
  const save = useMutation({
    mutationFn: (r: Rule) =>
      unwrap(
        api.PUT("/projects/{project}/rules/{ruleId}", {
          params: { path: { project: project.slug, ruleId: r.id } },
          body: { name: r.name, matchLevels: r.matchLevels, matchTags: r.matchTags, stop: r.stop, enabled: r.enabled, destinationIds: r.destinationIds },
        }),
      ),
    onSuccess: (rs) => qc.setQueryData(key, rs),
    onError: (e) => toast.error(errorMessage(e)),
  });
  const reorder = useMutation({
    mutationFn: (ids: string[]) => unwrap(api.PUT("/projects/{project}/rules-order", { params: { path: { project: project.slug } }, body: { ids } })),
    onSuccess: (rs) => qc.setQueryData(key, rs),
    onError: (e) => {
      setOrder(rules ?? []);
      toast.error(errorMessage(e));
    },
  });

  const byId = new Map((dests ?? []).map((d) => [d.id, d]));
  const defaults = (dests ?? []).filter((d) => d.isDefault && d.enabled);

  function onDragOver(overId: string) {
    if (!dragging || dragging === overId) return;
    const from = order.findIndex((r) => r.id === dragging);
    const to = order.findIndex((r) => r.id === overId);
    if (from < 0 || to < 0) return;
    const next = [...order];
    next.splice(to, 0, next.splice(from, 1)[0]);
    setOrder(next);
  }

  return (
    <Section
      title="Routing rules"
      description="Send alerts to different places based on level and tags. Rules run top to bottom; if none match, alerts go to the defaults."
      actions={
        <Button variant="primary" onClick={() => setEditing("new")} disabled={!dests?.length}>
          <Plus /> Add rule
        </Button>
      }
    >
      {rules && rules.length === 0 ? (
        <EmptyState
          icon={GitBranch}
          title="No rules yet"
          description={
            dests?.length
              ? "Every alert goes to the default destinations. Add a rule to, say, send critical alerts to WhatsApp and email."
              : "Add destinations first, then route alerts between them."
          }
          action={
            dests?.length ? (
              <Button variant="primary" onClick={() => setEditing("new")}>
                <Plus /> Add rule
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="space-y-2">
          {order.map((r, i) => (
            <div
              key={r.id}
              draggable
              onDragStart={(e) => {
                setDragging(r.id);
                e.dataTransfer.effectAllowed = "move";
              }}
              onDragOver={(e) => {
                e.preventDefault();
                onDragOver(r.id);
              }}
              onDragEnd={() => {
                setDragging(null);
                const ids = order.map((x) => x.id);
                if (ids.join() !== (rules ?? []).map((x) => x.id).join()) reorder.mutate(ids);
              }}
              className={cn(
                "group flex items-start gap-3 rounded-lg border border-border bg-surface p-3.5 transition-[opacity,border-color]",
                dragging === r.id && "border-accent/40 opacity-60",
                !r.enabled && "opacity-55",
              )}
            >
              <div className="flex items-center gap-1.5 pt-0.5">
                <GripVertical className="size-4 cursor-grab text-fg-subtle active:cursor-grabbing" />
                <span className="w-4 text-center text-xs text-fg-subtle tabular">{i + 1}</span>
              </div>
              <div className="min-w-0 flex-1 space-y-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[13px] font-medium">{r.name}</span>
                  {r.stop && <Badge>Stops here</Badge>}
                </div>
                <div className="flex flex-wrap items-center gap-1.5 text-[13px] text-fg-muted">
                  <span>When</span>
                  {r.matchLevels.length === 0 && r.matchTags.length === 0 && <span className="text-fg">any alert</span>}
                  {r.matchLevels.map((l) => (
                    <LevelBadge key={l} level={l} />
                  ))}
                  {r.matchLevels.length > 0 && r.matchTags.length > 0 && <span>and tagged</span>}
                  {r.matchLevels.length === 0 && r.matchTags.length > 0 && <span>tagged</span>}
                  {r.matchTags.map((t) => (
                    <Badge key={t} className="font-mono">
                      {t}
                    </Badge>
                  ))}
                  <ArrowRight className="mx-0.5 size-3.5 text-fg-subtle" />
                  {r.destinationIds.map((id) => (
                    <DestChip key={id} d={byId.get(id)} />
                  ))}
                </div>
              </div>
              <Switch checked={r.enabled} onCheckedChange={(enabled) => save.mutate({ ...r, enabled })} aria-label="Enabled" />
              <Dropdown>
                <DropdownTrigger asChild>
                  <Button variant="ghost" size="icon-sm" aria-label="More">
                    <MoreHorizontal />
                  </Button>
                </DropdownTrigger>
                <DropdownContent>
                  <DropdownItem onSelect={() => setEditing(r)}>
                    <Pencil /> Edit
                  </DropdownItem>
                  <DropdownItem destructive onSelect={() => setRemoving(r)}>
                    <Trash2 /> Delete
                  </DropdownItem>
                </DropdownContent>
              </Dropdown>
            </div>
          ))}
          <div className="flex flex-wrap items-center gap-1.5 rounded-lg border border-dashed border-border-strong px-4 py-3 text-[13px] text-fg-muted">
            <CornerDownRight className="size-3.5 text-fg-subtle" />
            Otherwise, send to defaults
            <ArrowRight className="mx-0.5 size-3.5 text-fg-subtle" />
            {defaults.length ? defaults.map((d) => <DestChip key={d.id} d={d} />) : <span className="text-warn">no defaults set</span>}
          </div>
        </div>
      )}

      {editing && dests && (
        <RuleDialog project={project} dests={dests} rule={editing === "new" ? undefined : editing} onClose={() => setEditing(null)} />
      )}
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={`Delete "${removing?.name}"?`}
        confirmLabel="Delete rule"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/projects/{project}/rules/{ruleId}", { params: { path: { project: project.slug, ruleId: removing!.id } } }));
          qc.invalidateQueries({ queryKey: key });
        }}
      />
    </Section>
  );
}

function DestChip({ d }: { d?: Destination }) {
  if (!d) return <Badge tone="danger">deleted</Badge>;
  return (
    <span className="inline-flex h-5 items-center gap-1 rounded-md border border-border bg-surface-2 px-1.5 text-[11px] text-fg">
      <KindIcon kind={d.connectionKind} className="size-3" />
      {d.name}
    </span>
  );
}

const levels: { value: Level; label: string }[] = [
  { value: "info", label: "Info" },
  { value: "warning", label: "Warning" },
  { value: "critical", label: "Critical" },
];

function RuleDialog({ project, dests, rule, onClose }: { project: Project; dests: Destination[]; rule?: Rule; onClose: () => void }) {
  const qc = useQueryClient();
  const [name, setName] = useState(rule?.name ?? "");
  const [lv, setLv] = useState<string[]>(rule?.matchLevels ?? ["critical"]);
  const [tags, setTags] = useState((rule?.matchTags ?? []).join(", "));
  const [picked, setPicked] = useState<string[]>(rule?.destinationIds ?? []);
  const [stop, setStop] = useState(rule?.stop ?? false);

  const toggle = <T,>(list: T[], v: T) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
  const autoName = () => {
    const parts = [lv.length ? lv.join(" or ") : "", tags.trim() ? `tagged ${tags.trim()}` : ""].filter(Boolean);
    return parts.length ? parts.join(", ").replace(/^./, (c) => c.toUpperCase()) : "Everything";
  };

  const save = useMutation({
    mutationFn: () => {
      const body = {
        name: name.trim() || autoName(),
        matchLevels: lv as Level[],
        matchTags: tags.split(",").map((t) => t.trim()).filter(Boolean),
        stop,
        enabled: rule?.enabled ?? true,
        destinationIds: picked,
      };
      return rule
        ? unwrap(api.PUT("/projects/{project}/rules/{ruleId}", { params: { path: { project: project.slug, ruleId: rule.id } }, body }))
        : unwrap(api.POST("/projects/{project}/rules", { params: { path: { project: project.slug } }, body }));
    },
    onSuccess: (rs) => {
      qc.setQueryData(rulesQuery(project.slug).queryKey, rs);
      toast.success(rule ? "Rule saved" : "Rule added");
      onClose();
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={rule ? "Edit rule" : "New rule"} className="max-w-lg">
        <form
          className="space-y-5"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <Field label="When the level is" hint="Pick none to match any level.">
            <div className="flex gap-1.5">
              {levels.map((l) => (
                <Chip key={l.value} on={lv.includes(l.value)} onClick={() => setLv(toggle(lv, l.value))}>
                  {l.label}
                </Chip>
              ))}
            </div>
          </Field>
          <Field label="And it has any of these tags" hint="Comma separated. Leave empty to match any tags.">
            <Input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="payments, db" className="font-mono text-[12.5px]" />
          </Field>
          <Field label="Send to">
            <div className="flex flex-wrap gap-1.5">
              {dests.map((d) => (
                <Chip key={d.id} on={picked.includes(d.id)} onClick={() => setPicked(toggle(picked, d.id))}>
                  <KindIcon kind={d.connectionKind} className="size-3.5" />
                  {d.name}
                </Chip>
              ))}
            </div>
          </Field>
          <label className="flex items-center justify-between gap-4 rounded-md border border-border bg-surface px-3 py-2.5">
            <span>
              <span className="block text-[13px] font-medium">Stop here</span>
              <span className="block text-xs text-fg-muted">Don't check the rules below once this one matches.</span>
            </span>
            <Switch checked={stop} onCheckedChange={setStop} />
          </label>
          <Field label="Name" hint="Optional.">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={autoName()} maxLength={80} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={save.isPending} disabled={!picked.length}>
              {rule ? "Save rule" : "Add rule"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-xs transition-colors",
        on ? "border-accent/40 bg-accent-soft text-accent" : "border-border text-fg-muted hover:border-border-strong hover:text-fg",
      )}
    >
      {children}
    </button>
  );
}
