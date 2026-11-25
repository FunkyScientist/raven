import { useEffect, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Check, Plus, RefreshCw, Search, Users, User, X } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { StatusDot } from "@/components/status";
import { KindTile, kindLabel } from "@/features/connections/kinds";
import { connectionsQuery, targetsQuery, type Connection } from "@/features/connections/queries";
import type { Project } from "@/features/projects/queries";
import { api, errorMessage, unwrap, type Schemas } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { destinationsQuery } from "./queries";

type Destination = Schemas["Destination"];
type Target = Schemas["Target"];

const levelOptions = [
  { value: "info", label: "All alerts" },
  { value: "warning", label: "Warning and critical" },
  { value: "critical", label: "Critical only" },
];

export function DestinationDialog({
  project,
  open,
  onOpenChange,
  editing,
}: {
  project: Project;
  open: boolean;
  onOpenChange: (o: boolean) => void;
  editing?: Destination;
}) {
  const { data: connections } = useQuery({ ...connectionsQuery, enabled: open });
  const [connId, setConnId] = useState<string | null>(null);
  useEffect(() => {
    if (open) setConnId(editing?.connectionId ?? null);
  }, [open, editing]);
  const conn = connections?.find((c) => c.id === connId);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={editing ? `Edit ${editing.name}` : conn ? `Add ${kindLabel(conn.kind)} destination` : "Add destination"}
        description={!conn && !editing ? "Pick the connection to send through." : undefined}
        className="sm:max-w-lg"
      >
        {!conn ? (
          <ConnectionPicker connections={connections} onPick={setConnId} />
        ) : (
          <TargetForm
            key={conn.id + (editing?.id ?? "")}
            project={project}
            conn={conn}
            editing={editing}
            onBack={editing ? undefined : () => setConnId(null)}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function ConnectionPicker({ connections, onPick }: { connections?: Connection[]; onPick: (id: string) => void }) {
  if (!connections) return <div className="h-24" />;
  if (!connections.length)
    return (
      <div className="space-y-4 text-center">
        <p className="text-[13px] text-fg-muted">You don't have any connections yet.</p>
        <Button variant="primary" asChild>
          <Link to="/connections/new">
            <Plus /> Add a connection
          </Link>
        </Button>
      </div>
    );
  return (
    <div className="space-y-2">
      {connections.map((c) => (
        <button
          key={c.id}
          onClick={() => onPick(c.id)}
          className="flex w-full items-center gap-3 rounded-lg border border-border bg-bg/40 p-3 text-left transition-colors hover:border-accent/40 hover:bg-surface-2"
        >
          <KindTile kind={c.kind} />
          <div className="min-w-0 flex-1">
            <div className="truncate text-[13px] font-medium">{c.name}</div>
            <div className="text-xs text-fg-subtle">{kindLabel(c.kind)}</div>
          </div>
          <StatusDot status={c.status} />
        </button>
      ))}
      <Link to="/connections/new" className="flex items-center gap-2 px-1 pt-2 text-[13px] text-fg-muted hover:text-fg">
        <Plus className="size-3.5" /> New connection
      </Link>
    </div>
  );
}

function TargetForm({
  project,
  conn,
  editing,
  onBack,
  onDone,
}: {
  project: Project;
  conn: Connection;
  editing?: Destination;
  onBack?: () => void;
  onDone: () => void;
}) {
  const qc = useQueryClient();
  const t = (editing?.target ?? {}) as Record<string, unknown>;
  const [name, setName] = useState(editing?.name ?? (conn.kind === "discord" ? conn.name : ""));
  const [slug, setSlug] = useState(editing?.slug ?? "");
  const [isDefault, setIsDefault] = useState(editing?.isDefault ?? true);
  const [minLevel, setMinLevel] = useState<string>(editing?.minLevel ?? "info");
  const [to, setTo] = useState(((t.to as string[]) ?? []).join(", "));
  const [cc, setCc] = useState(((t.cc as string[]) ?? []).join(", "));
  const [roleId, setRoleId] = useState((t.mention_role_id as string) ?? "");
  const [picked, setPicked] = useState<Target[]>(editing && t.jid ? [{ id: t.jid as string, name: (t.display as string) ?? "", kind: "" }] : []);
  const [manualJid, setManualJid] = useState("");

  const split = (s: string) =>
    s
      .split(/[,;\s]+/)
      .map((x) => x.trim())
      .filter(Boolean);

  const save = useMutation({
    mutationFn: async () => {
      const base = { isDefault, minLevel: minLevel as "info" };
      if (conn.kind === "whatsapp") {
        const targets = [...picked];
        if (manualJid.trim()) targets.push({ id: normalizeJid(manualJid.trim()), name: manualJid.trim(), kind: "contact" });
        if (!targets.length) throw new Error("Pick at least one chat");
        if (editing) {
          const tg = targets[0];
          return unwrap(
            api.PATCH("/projects/{project}/destinations/{destId}", {
              params: { path: { project: project.slug, destId: editing.id } },
              body: { ...base, name: name || tg.name, target: { jid: tg.id, display: tg.name } },
            }),
          );
        }
        for (const tg of targets) {
          await unwrap(
            api.POST("/projects/{project}/destinations", {
              params: { path: { project: project.slug } },
              body: { ...base, connectionId: conn.id, name: tg.name || tg.id, target: { jid: tg.id, display: tg.name } },
            }),
          );
        }
        return;
      }
      let target: Record<string, unknown> = {};
      if (conn.kind === "smtp" || conn.kind === "graph") {
        const toList = split(to);
        if (!toList.length) throw new Error("Add at least one recipient");
        target = { to: toList, cc: split(cc) };
      } else if (conn.kind === "discord") {
        target = roleId ? { mention_role_id: roleId } : {};
      }
      if (editing) {
        return unwrap(
          api.PATCH("/projects/{project}/destinations/{destId}", {
            params: { path: { project: project.slug, destId: editing.id } },
            body: { ...base, name, slug: slug || undefined, target },
          }),
        );
      }
      return unwrap(
        api.POST("/projects/{project}/destinations", {
          params: { path: { project: project.slug } },
          body: { ...base, connectionId: conn.id, name, slug: slug || undefined, target },
        }),
      );
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: destinationsQuery(project.slug).queryKey });
      qc.invalidateQueries({ queryKey: ["projects"], exact: true });
      toast.success(editing ? "Destination updated" : "Destination added");
      onDone();
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
      className="space-y-4"
    >
      <div className="flex items-center gap-3 rounded-md border border-border bg-bg/40 px-3 py-2">
        <KindTile kind={conn.kind} className="size-7 [&_svg]:size-3.5" />
        <span className="flex-1 truncate text-[13px]">{conn.name}</span>
        {onBack && (
          <button type="button" onClick={onBack} className="flex items-center gap-1 text-xs text-fg-muted hover:text-fg">
            <ArrowLeft className="size-3" /> Change
          </button>
        )}
      </div>

      {conn.kind === "whatsapp" ? (
        <>
          <ChatPicker conn={conn} picked={picked} onChange={setPicked} single={!!editing} />
          {!editing && (
            <Field label="Or enter a phone number" hint="International format, digits only. e.g. 923001234567">
              <Input value={manualJid} onChange={(e) => setManualJid(e.target.value)} placeholder="923001234567" className="font-mono" />
            </Field>
          )}
          {editing && (
            <Field label="Name">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
          )}
        </>
      ) : (
        <>
          <Field label="Name">
            <Input value={name} onChange={(e) => setName(e.target.value)} required placeholder={conn.kind === "discord" ? "#alerts" : "On-call team"} autoFocus />
          </Field>
          {(conn.kind === "smtp" || conn.kind === "graph") && (
            <>
              <Field label="To" hint="Separate addresses with commas.">
                <Input value={to} onChange={(e) => setTo(e.target.value)} placeholder="oncall@example.com, boss@example.com" />
              </Field>
              <Field label="Cc">
                <Input value={cc} onChange={(e) => setCc(e.target.value)} placeholder="Optional" />
              </Field>
            </>
          )}
          {conn.kind === "discord" && (
            <Field label="Mention a role" hint="Optional role ID to ping. Raven never pings @everyone.">
              <Input value={roleId} onChange={(e) => setRoleId(e.target.value.replace(/\D/g, ""))} placeholder="123456789012345678" className="font-mono" />
            </Field>
          )}
          <Field label="Slug" hint="Used to target this destination from the API. Defaults to the name.">
            <Input value={slug} onChange={(e) => setSlug(e.target.value.toLowerCase())} placeholder="auto" className="font-mono" pattern="[a-z0-9][a-z0-9-]*" />
          </Field>
        </>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Send">
          <Select value={minLevel} onValueChange={setMinLevel} options={levelOptions} />
        </Field>
        <label className={cn("flex items-center justify-between gap-3 self-end rounded-md border border-border bg-surface px-3 py-2", project.isSystem && "hidden")}>
          <span className="text-[13px]">Default destination</span>
          <Switch checked={isDefault} onCheckedChange={setIsDefault} />
        </label>
      </div>

      <DialogFooter>
        <Button type="submit" variant="primary" loading={save.isPending}>
          {editing ? "Save" : conn.kind === "whatsapp" && picked.length > 1 ? `Add ${picked.length} destinations` : "Add destination"}
        </Button>
      </DialogFooter>
    </form>
  );
}

function normalizeJid(s: string) {
  if (s.includes("@")) return s;
  return s.replace(/\D/g, "") + "@s.whatsapp.net";
}

function ChatPicker({ conn, picked, onChange, single }: { conn: Connection; picked: Target[]; onChange: (t: Target[]) => void; single?: boolean }) {
  const qc = useQueryClient();
  const [q, setQ] = useState("");
  const { data, isLoading, error, isFetching } = useQuery({ ...targetsQuery(conn.id), retry: false });
  const filtered = useMemo(() => {
    const s = q.toLowerCase();
    return (data ?? []).filter((t) => !s || t.name.toLowerCase().includes(s) || t.id.includes(s)).slice(0, 200);
  }, [data, q]);
  const isPicked = (t: Target) => picked.some((p) => p.id === t.id);
  const toggle = (t: Target) => {
    if (single) return onChange([t]);
    onChange(isPicked(t) ? picked.filter((p) => p.id !== t.id) : [...picked, t]);
  };

  if (conn.status !== "healthy" && conn.status !== "degraded") {
    return <p className="rounded-md border border-border bg-bg/40 p-3 text-[13px] text-fg-muted">This WhatsApp connection isn't connected right now, so chats can't be listed. You can still enter a number below.</p>;
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <div className="relative flex-1">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-fg-subtle" />
          <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search groups and contacts" className="pl-8" />
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="Refresh"
          onClick={async () => {
            const fresh = await unwrap(api.GET("/connections/{id}/targets", { params: { path: { id: conn.id }, query: { refresh: true } } }));
            qc.setQueryData(targetsQuery(conn.id).queryKey, fresh);
          }}
        >
          <RefreshCw className={isFetching ? "animate-spin" : ""} />
        </Button>
      </div>
      {picked.length > 0 && !single && (
        <div className="flex flex-wrap gap-1.5">
          {picked.map((p) => (
            <span key={p.id} className="inline-flex items-center gap-1 rounded-md border border-accent/25 bg-accent-soft py-0.5 pl-2 pr-1 text-xs text-accent">
              {p.name || p.id}
              <button type="button" onClick={() => toggle(p)} className="rounded p-0.5 hover:bg-accent/15">
                <X className="size-3" />
              </button>
            </span>
          ))}
        </div>
      )}
      <div className="h-60 overflow-y-auto rounded-md border border-border bg-bg/40">
        {isLoading ? (
          <div className="grid h-full place-items-center text-[13px] text-fg-subtle">Loading chats…</div>
        ) : error ? (
          <div className="grid h-full place-items-center px-4 text-center text-[13px] text-danger">{errorMessage(error)}</div>
        ) : !filtered.length ? (
          <div className="grid h-full place-items-center text-[13px] text-fg-subtle">No chats found</div>
        ) : (
          filtered.map((t) => (
            <button
              type="button"
              key={t.id}
              onClick={() => toggle(t)}
              className={cn("flex w-full items-center gap-3 px-3 py-2 text-left transition-colors hover:bg-surface-2", isPicked(t) && "bg-accent-soft")}
            >
              <div className="grid size-7 shrink-0 place-items-center rounded-full bg-surface-3 text-fg-muted">
                {t.kind === "group" ? <Users className="size-3.5" /> : <User className="size-3.5" />}
              </div>
              <div className="min-w-0 flex-1">
                <div className="truncate text-[13px]">{t.name || t.id}</div>
                {t.subtitle && <div className="truncate text-xs text-fg-subtle">{t.subtitle}</div>}
              </div>
              {isPicked(t) && <Check className="size-4 text-accent" />}
            </button>
          ))
        )}
      </div>
    </div>
  );
}
