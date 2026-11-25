import { useEffect, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Check, Phone, Plus, RefreshCw, Search, Users } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Segmented } from "@/components/ui/tabs";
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
  const editJid = (t.jid as string) ?? "";
  const editIsGroup = editJid.endsWith("@g.us");
  const [waMode, setWaMode] = useState<WaMode>(editJid && !editIsGroup ? "phone" : "group");
  const [group, setGroup] = useState<Target | null>(editIsGroup ? { id: editJid, name: (t.display as string) ?? "", kind: "group" } : null);
  const [phone, setPhone] = useState(editJid && !editIsGroup ? editJid.split("@")[0] : "");
  const [nameTouched, setNameTouched] = useState(!!editing);
  const phoneDigits = phone.replace(/\D/g, "");
  const phoneError = phoneProblem(phone);

  const split = (s: string) =>
    s
      .split(/[,;\s]+/)
      .map((x) => x.trim())
      .filter(Boolean);

  const save = useMutation({
    mutationFn: async () => {
      const base = { isDefault, minLevel: minLevel as "info" };
      let target: Record<string, unknown> = {};
      if (conn.kind === "whatsapp") {
        if (waMode === "group") {
          if (!group) throw new Error("Pick a group");
          target = { jid: group.id, display: group.name };
        } else {
          if (phoneError || !phoneDigits) throw new Error(phoneError ?? "Enter a phone number");
          target = { jid: `${phoneDigits}@s.whatsapp.net`, display: `+${phoneDigits}` };
        }
        if (!name.trim()) throw new Error("Give this destination a name");
      } else if (conn.kind === "smtp" || conn.kind === "graph") {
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

      {conn.kind === "whatsapp" && (
        <div className="space-y-3">
          <Segmented<WaMode>
            value={waMode}
            onChange={setWaMode}
            options={[
              {
                value: "group",
                label: (
                  <span className="flex items-center gap-1.5">
                    <Users className="size-3.5" /> Group
                  </span>
                ),
              },
              {
                value: "phone",
                label: (
                  <span className="flex items-center gap-1.5">
                    <Phone className="size-3.5" /> Phone number
                  </span>
                ),
              },
            ]}
          />
          {waMode === "group" ? (
            <GroupPicker
              conn={conn}
              picked={group}
              onPick={(g) => {
                setGroup(g);
                if (!nameTouched) setName(g.name);
              }}
              onUsePhone={() => setWaMode("phone")}
            />
          ) : (
            <PhoneInput value={phone} onChange={setPhone} error={phoneError} />
          )}
        </div>
      )}

      <div className="space-y-1.5">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Name">
            <Input
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setNameTouched(true);
              }}
              required
              placeholder={conn.kind === "discord" ? "#alerts" : conn.kind === "whatsapp" ? "Ops team" : "On-call team"}
              autoFocus={conn.kind !== "whatsapp"}
            />
          </Field>
          <Field label="Slug">
            <Input
              value={slug}
              onChange={(e) => setSlug(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "-"))}
              placeholder={slugify(name) || "auto"}
              className="font-mono"
              pattern="[a-z0-9][a-z0-9-]*"
            />
          </Field>
        </div>
        <p className="text-xs text-fg-subtle">The slug picks this destination from the API. Leave it empty to use the name.</p>
      </div>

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
          {editing ? "Save" : "Add destination"}
        </Button>
      </DialogFooter>
    </form>
  );
}

type WaMode = "group" | "phone";

function slugify(s: string) {
  return s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48);
}

function phoneProblem(raw: string): string | undefined {
  const d = raw.replace(/\D/g, "");
  if (!d) return undefined;
  if (/[^\d\s()+.-]/.test(raw)) return "Only digits, spaces, dashes and + are allowed.";
  if (d.startsWith("0")) return "Start with the country code instead of 0, e.g. 0300 1234567 becomes 92 300 1234567.";
  if (d.length < 8) return "Too short. Include the country code.";
  if (d.length > 15) return "Too long. Phone numbers have at most 15 digits.";
  return undefined;
}

const phoneExamples = [
  { country: "Pakistan", local: "0300 1234567", intl: "92 300 1234567" },
  { country: "United States", local: "(415) 555-0123", intl: "1 415 555 0123" },
];

function PhoneInput({ value, onChange, error }: { value: string; onChange: (v: string) => void; error?: string }) {
  return (
    <div className="space-y-2.5">
      <Field label="Phone number" error={error}>
        <div
          className={cn(
            "flex h-9 items-center rounded-md border bg-surface pl-3 transition-colors focus-within:ring-2",
            error ? "border-danger/60 focus-within:ring-danger/20" : "border-border focus-within:border-accent/60 focus-within:ring-accent/20",
          )}
        >
          <span className="font-mono text-[13px] text-fg-subtle">+</span>
          <input
            value={value.replace(/^\s*\+/, "")}
            onChange={(e) => onChange(e.target.value)}
            placeholder="92 300 1234567"
            inputMode="tel"
            autoComplete="off"
            autoFocus
            aria-invalid={!!error}
            className="h-full min-w-0 flex-1 bg-transparent px-1.5 font-mono text-[13px] outline-none placeholder:text-fg-subtle/60"
          />
        </div>
      </Field>
      <div className="rounded-md border border-border bg-bg/40 px-3 py-2.5">
        <p className="mb-2 text-xs text-fg-muted">Country code first, then the number without its leading 0.</p>
        <div className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-1.5 text-xs">
          {phoneExamples.map((ex) => (
            <div key={ex.country} className="contents">
              <span className="text-fg-subtle">{ex.country}</span>
              <span className="flex flex-wrap items-center gap-x-1.5 font-mono">
                <span className="text-fg-subtle line-through decoration-fg-subtle/60">{ex.local}</span>
                <span className="text-fg-subtle">→</span>
                <span className="text-fg">+{ex.intl}</span>
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function GroupPicker({
  conn,
  picked,
  onPick,
  onUsePhone,
}: {
  conn: Connection;
  picked: Target | null;
  onPick: (t: Target) => void;
  onUsePhone: () => void;
}) {
  const qc = useQueryClient();
  const [q, setQ] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const connected = conn.status === "healthy" || conn.status === "degraded";
  const { data, isLoading, error } = useQuery({ ...targetsQuery(conn.id), retry: false, enabled: connected });
  const groups = useMemo(() => {
    const s = q.trim().toLowerCase();
    return (data ?? []).filter((t) => t.kind === "group" && (!s || t.name.toLowerCase().includes(s)));
  }, [data, q]);

  if (!connected) {
    return (
      <div className="rounded-md border border-border bg-bg/40 p-4 text-center text-[13px] text-fg-muted">
        This WhatsApp connection isn't connected, so its groups can't be listed.
        <button type="button" onClick={onUsePhone} className="mx-auto mt-1 block text-accent hover:underline">
          Use a phone number instead
        </button>
      </div>
    );
  }

  return (
    <div className="overflow-hidden rounded-md border border-border bg-bg/40">
      <div className="flex items-center gap-1 border-b border-border pr-1">
        <Search className="ml-3 size-3.5 shrink-0 text-fg-subtle" />
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Search groups"
          aria-label="Search groups"
          autoFocus
          className="h-9 min-w-0 flex-1 bg-transparent px-2 text-[13px] outline-none placeholder:text-fg-subtle"
        />
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="Refresh groups"
          title="Refresh groups"
          className="size-7"
          onClick={async () => {
            setRefreshing(true);
            try {
              const fresh = await unwrap(api.GET("/connections/{id}/targets", { params: { path: { id: conn.id }, query: { refresh: true } } }));
              qc.setQueryData(targetsQuery(conn.id).queryKey, fresh);
            } catch (e) {
              toast.error(errorMessage(e));
            } finally {
              setRefreshing(false);
            }
          }}
        >
          <RefreshCw className={cn("size-3.5", refreshing && "animate-spin")} />
        </Button>
      </div>
      <div role="listbox" aria-label="Groups" className="h-56 overflow-y-auto p-1">
        {isLoading ? (
          <div className="space-y-1">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="flex items-center gap-3 px-2 py-1.5">
                <div className="size-8 animate-pulse rounded-full bg-surface-3" />
                <div className="space-y-1.5">
                  <div className="h-2.5 w-36 animate-pulse rounded bg-surface-3" />
                  <div className="h-2 w-16 animate-pulse rounded bg-surface-2" />
                </div>
              </div>
            ))}
          </div>
        ) : error ? (
          <div className="grid h-full place-items-center px-4 text-center text-[13px] text-danger">{errorMessage(error)}</div>
        ) : !groups.length ? (
          <div className="grid h-full place-items-center px-6 text-center text-[13px] text-fg-subtle">
            {q ? "No groups match your search." : "This number isn't in any groups yet. Add it to a group on the phone, then refresh."}
          </div>
        ) : (
          groups.map((g) => {
            const on = picked?.id === g.id;
            return (
              <button
                type="button"
                role="option"
                aria-selected={on}
                key={g.id}
                onClick={() => onPick(g)}
                className={cn("flex w-full items-center gap-3 rounded-[5px] px-2 py-1.5 text-left transition-colors", on ? "bg-accent-soft" : "hover:bg-surface-2")}
              >
                <div
                  className={cn(
                    "grid size-8 shrink-0 place-items-center rounded-full text-[11px] font-semibold transition-colors",
                    on ? "bg-accent text-bg" : "bg-surface-3 text-fg-muted",
                  )}
                >
                  {on ? <Check className="size-4" /> : initials(g.name)}
                </div>
                <div className="min-w-0 flex-1">
                  <div className={cn("truncate text-[13px]", on && "font-medium")}>{g.name || "Unnamed group"}</div>
                  {g.subtitle && <div className="truncate text-xs text-fg-subtle">{g.subtitle}</div>}
                </div>
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}

function initials(name: string) {
  const parts = name
    .trim()
    .split(/\s+/)
    .filter((p) => /[\p{L}\p{N}]/u.test(p));
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? "")).toUpperCase() || "#";
}
