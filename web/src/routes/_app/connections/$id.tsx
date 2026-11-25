import { useEffect, useState } from "react";
import { Link, createFileRoute, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight, Link2, MoreHorizontal, RefreshCw, Send, Trash2, Unlink } from "lucide-react";
import { toast } from "sonner";
import { Page, Section, EmptyState, useDocTitle } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Field, Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Dropdown, DropdownContent, DropdownItem, DropdownTrigger } from "@/components/ui/dropdown";
import { ConfirmDialog } from "@/components/confirm";
import { LevelBar, StatusBadge, StatusDot, statusLabel } from "@/components/status";
import { Row } from "@/features/projects/settings";
import { KindTile, kindLabel, type Kind } from "@/features/connections/kinds";
import { ConfigFields } from "@/features/connections/config-form";
import { fieldsByKind, splitValues } from "@/features/connections/fields";
import {
  connectionDestinationsQuery,
  connectionHeldQuery,
  connectionHistoryQuery,
  connectionQuery,
  type Connection,
} from "@/features/connections/queries";
import { WhatsAppLinkDialog, unlinkWhatsApp } from "@/features/connections/whatsapp-link";
import { api, errorMessage, unwrap, type Schemas } from "@/lib/api/client";
import { dateTime, plural, timeAgo } from "@/lib/format";

type Search = { link?: boolean };

export const Route = createFileRoute("/_app/connections/$id")({
  validateSearch: (s: Record<string, unknown>): Search => ({ link: s.link === true || s.link === "true" ? true : undefined }),
  component: ConnectionPage,
});

function ConnectionPage() {
  const { id } = Route.useParams();
  const { link } = Route.useSearch();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data: c } = useQuery(connectionQuery(id));
  const [deleting, setDeleting] = useState(false);
  const [unlinking, setUnlinking] = useState(false);
  useDocTitle(c?.name);

  const update = useMutation({
    mutationFn: (body: Parameters<typeof patch>[1]) => patch(id, body),
    onSuccess: (nc) => {
      qc.setQueryData(connectionQuery(id).queryKey, nc);
      qc.invalidateQueries({ queryKey: ["connections"], exact: true });
    },
    onError: (e) => toast.error(errorMessage(e)),
  });
  const check = useMutation({
    mutationFn: () => unwrap(api.POST("/connections/{id}/check", { params: { path: { id } } })),
    onSuccess: (nc) => {
      qc.setQueryData(connectionQuery(id).queryKey, nc);
      qc.invalidateQueries({ queryKey: ["connections", id, "history"] });
      nc.status === "healthy" ? toast.success("Connection is healthy") : toast.error(nc.statusReason || statusLabel(nc.status));
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  if (!c) {
    return (
      <Page>
        <div className="mb-8 flex items-center gap-4">
          <Skeleton className="size-11 rounded-lg" />
          <div className="space-y-2">
            <Skeleton className="h-6 w-56" />
            <Skeleton className="h-4 w-28" />
          </div>
        </div>
        <Skeleton className="h-32 rounded-xl" />
      </Page>
    );
  }

  const isWA = c.kind === "whatsapp";
  const needsLink = isWA && (c.status === "pending_link" || (c.status === "needs_action" && !c.waJid) || c.status === "needs_action");

  return (
    <Page>
      <div className="mb-3 flex items-center gap-1 text-[13px] text-fg-subtle">
        <Link to="/connections" className="transition-colors hover:text-fg">
          Connections
        </Link>
        <ChevronRight className="size-3.5 opacity-60" />
      </div>
      <div className="mb-8 flex flex-wrap items-center gap-4">
        <KindTile kind={c.kind} className="size-11" />
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-2xl font-semibold tracking-[-0.02em]">{c.name}</h1>
          <div className="flex items-center gap-2 text-[13px] text-fg-muted">
            {kindLabel(c.kind)}
            {c.waJid && <span className="font-mono text-xs text-fg-subtle">+{c.waJid.split(/[:@.]/)[0]}</span>}
          </div>
        </div>
        <div className="flex items-center gap-2">
          {isWA && needsLink && (
            <Button variant="primary" onClick={() => navigate({ to: ".", search: { link: true }, replace: true })}>
              <Link2 /> {c.waJid ? "Re-link" : "Link device"}
            </Button>
          )}
          <Button onClick={() => check.mutate()} loading={check.isPending} disabled={c.status === "pending_link" || !c.enabled}>
            <RefreshCw /> Check now
          </Button>
          <Dropdown>
            <DropdownTrigger asChild>
              <Button variant="ghost" size="icon" aria-label="More">
                <MoreHorizontal />
              </Button>
            </DropdownTrigger>
            <DropdownContent>
              {isWA && c.waJid && (
                <DropdownItem onSelect={() => setUnlinking(true)}>
                  <Unlink /> Unlink device
                </DropdownItem>
              )}
              <DropdownItem destructive onSelect={() => setDeleting(true)}>
                <Trash2 /> Delete connection
              </DropdownItem>
            </DropdownContent>
          </Dropdown>
        </div>
      </div>

      <div className="space-y-10">
        <StatusCard c={c} />
        <HeldSection c={c} />
        <DestinationsSection id={id} />
        <SettingsSection c={c} onSave={(b) => update.mutateAsync(b)} saving={update.isPending} />
        <HistorySection id={id} />
      </div>

      {isWA && (
        <WhatsAppLinkDialog
          connection={c}
          open={!!link}
          onOpenChange={(o) => navigate({ to: ".", search: o ? { link: true } : {}, replace: true })}
        />
      )}

      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${c.name}?`}
        description="Remove any destinations that use it first. Held alerts on this connection are dropped."
        confirmLabel="Delete"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/connections/{id}", { params: { path: { id } } }));
          qc.invalidateQueries({ queryKey: ["connections"] });
          toast.success("Connection deleted");
          navigate({ to: "/connections" });
        }}
      />
      <ConfirmDialog
        open={unlinking}
        onOpenChange={setUnlinking}
        title="Unlink this device?"
        description="Raven logs out of WhatsApp. Destinations stay, and alerts are held until you link again."
        confirmLabel="Unlink"
        destructive
        onConfirm={async () => {
          await unlinkWhatsApp(id);
          qc.invalidateQueries({ queryKey: ["connections"] });
        }}
      />
    </Page>
  );
}

function patch(id: string, body: Schemas["ConnectionPatch"]) {
  return unwrap(api.PATCH("/connections/{id}", { params: { path: { id } }, body }));
}

function StatusCard({ c }: { c: Connection }) {
  const bad = c.status === "needs_action" || c.status === "disconnected" || c.status === "degraded";
  return (
    <div
      className={`relative overflow-hidden rounded-xl border p-5 shadow-[var(--shadow-card)] ${bad ? "border-danger/25 bg-danger/[0.04]" : "border-border bg-surface"}`}
    >
      <div
        aria-hidden
        className={`pointer-events-none absolute -right-16 -top-24 size-64 rounded-full blur-3xl ${bad ? "bg-danger/15" : c.status === "healthy" ? "bg-ok/10" : "bg-fg/5"}`}
      />
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="relative space-y-1.5">
          <StatusBadge status={c.status} />
          <p className="text-[13px] text-fg-muted">
            {c.statusReason || (c.status === "healthy" ? "Everything looks good." : c.status === "pending_link" ? "Link a phone to start sending." : "Waiting for the first check.")}
          </p>
        </div>
        <dl className="relative grid grid-cols-3 gap-6 text-xs">
          <Stat label="Since" value={timeAgo(c.statusChangedAt)} />
          <Stat label="Last check" value={timeAgo(c.lastCheckAt)} />
          <Stat label="Last healthy" value={timeAgo(c.lastHealthyAt)} />
        </dl>
      </div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-fg-subtle">{label}</dt>
      <dd className="mt-0.5 text-[13px] text-fg tabular">{value}</dd>
    </div>
  );
}

function HeldSection({ c }: { c: Connection }) {
  const qc = useQueryClient();
  const { data: held } = useQuery(connectionHeldQuery(c.id));
  const release = useMutation({
    mutationFn: () => unwrap(api.POST("/connections/{id}/release", { params: { path: { id: c.id } } })),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["connections"] });
      toast.success(r.digests ? `Released ${r.released} and sent ${r.digests} digest${r.digests > 1 ? "s" : ""}` : `Released ${plural(r.released, "alert")}`);
    },
    onError: (e) => toast.error(errorMessage(e)),
  });
  const cancel = useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/deliveries/{id}/cancel", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["connections", c.id, "held"] }),
    onError: (e) => toast.error(errorMessage(e)),
  });
  if (!held?.length) return null;
  return (
    <Section
      title={`Held alerts · ${held.length}`}
      description="Waiting for this connection to come back. They'll send automatically, or you can release them now."
      actions={
        <Button onClick={() => release.mutate()} loading={release.isPending}>
          <Send /> Release now
        </Button>
      }
    >
      <div className="max-h-96 surface overflow-y-auto rounded-xl">
        {held.map((h) => (
          <div key={h.id} className="flex items-center gap-3 border-b border-border bg-surface px-4 py-2.5 last:border-0 transition-colors hover:bg-surface-2/40">
            <LevelBar level={h.level} className="h-8" />
            <Link to="/alerts" search={{ alert: h.alertId }} className="min-w-0 flex-1">
              <div className="truncate text-[13px]">{h.subject || h.message}</div>
              <div className="truncate text-xs text-fg-subtle">
                {h.project} → {h.destination} · held {timeAgo(h.heldSince)}
              </div>
            </Link>
            <Button variant="ghost" size="sm" onClick={() => cancel.mutate(h.id)}>
              Cancel
            </Button>
          </div>
        ))}
      </div>
    </Section>
  );
}

function DestinationsSection({ id }: { id: string }) {
  const { data } = useQuery(connectionDestinationsQuery(id));
  return (
    <Section title="Used by" description="Project destinations that send through this connection.">
      {!data?.length ? (
        <EmptyState title="Not used yet" description="Open a project and add a destination that uses this connection." className="py-8" />
      ) : (
        <div className="surface overflow-hidden rounded-xl">
          {data.map((d) => (
            <Link
              key={d.id}
              to="/projects/$slug"
              params={{ slug: d.projectSlug }}
              search={{ tab: "destinations" }}
              className="flex items-center justify-between gap-4 border-b border-border bg-surface px-4 py-2.5 text-[13px] transition-colors last:border-0 hover:bg-surface-2/50"
            >
              <span>
                <span className="text-fg-muted">{d.projectName}</span> <span className="text-fg-subtle">/</span> {d.name}
              </span>
              <span className="font-mono text-xs text-fg-subtle">{d.slug}</span>
            </Link>
          ))}
        </div>
      )}
    </Section>
  );
}

type PatchBody = Parameters<typeof patch>[1];

function SettingsSection({ c, onSave, saving }: { c: Connection; onSave: (b: PatchBody) => Promise<unknown>; saving: boolean }) {
  const kind = c.kind as Kind;
  const initial = () => ({ ...(c.config as Record<string, unknown>) });
  const [name, setName] = useState(c.name);
  const [values, setValues] = useState<Record<string, unknown>>(initial);
  const [expires, setExpires] = useState(c.credentialExpiresAt?.slice(0, 10) ?? "");
  const [key, setKey] = useState(0);
  useEffect(() => {
    setName(c.name);
    setValues(initial());
    setExpires(c.credentialExpiresAt?.slice(0, 10) ?? "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [c.id, c.name, JSON.stringify(c.config), c.secretSetAt, c.credentialExpiresAt]);

  const hasFields = fieldsByKind[kind].length > 0;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const { config, secret } = splitValues(kind, values);
    const body: PatchBody = { name };
    if (hasFields) body.config = config;
    if (Object.keys(secret).length) body.secret = secret;
    if (kind === "graph") {
      if (expires) body.credentialExpiresAt = new Date(expires + "T00:00:00Z").toISOString();
      else body.clearCredentialExpiry = true;
    }
    await onSave(body);
    setKey((k) => k + 1); // re-lock secret fields
    toast.success("Saved");
  }

  return (
    <Section title="Settings">
      <div className="divide-y divide-border overflow-hidden surface rounded-xl">
        <Row title="Enabled" description="When off, deliveries on this connection fail instead of sending.">
          <Switch checked={c.enabled} onCheckedChange={(enabled) => onSave({ enabled })} />
        </Row>
        <Row title="Notify when it goes down" description="Send a system alert to your system destinations.">
          <Switch checked={c.notifyOnStatus} onCheckedChange={(notifyOnStatus) => onSave({ notifyOnStatus })} />
        </Row>
      </div>
      <form onSubmit={save} className="space-y-4 surface rounded-xl p-5" key={key}>
        <Field label="Name">
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} required />
        </Field>
        {hasFields && <ConfigFields kind={kind} values={values} onChange={(k, v) => setValues((s) => ({ ...s, [k]: v }))} secretSetAt={c.secretSetAt} />}
        {kind === "graph" && (
          <Field label="Client secret expires" hint="Raven warns you 14, 7 and 1 days before.">
            <Input type="date" value={expires} onChange={(e) => setExpires(e.target.value)} className="w-48" />
          </Field>
        )}
        <div className="flex justify-end">
          <Button type="submit" variant="primary" loading={saving}>
            Save changes
          </Button>
        </div>
      </form>
    </Section>
  );
}

function HistorySection({ id }: { id: string }) {
  const { data } = useQuery(connectionHistoryQuery(id));
  if (!data?.length) return null;
  return (
    <Section title="Status history">
      <ol className="surface relative space-y-0 rounded-xl px-5 py-2">
        {data.slice(0, 20).map((e, i, all) => (
          <li key={i} className="relative flex items-start gap-3 py-2.5">
            {/* timeline rail */}
            {i < all.length - 1 && i < 19 && <span aria-hidden className="absolute left-[3.5px] top-[22px] -bottom-[6px] w-px bg-border-strong" />}
            <StatusDot status={e.status} className="mt-1.5" />
            <div className="min-w-0 flex-1">
              <div className="text-[13px]">{statusLabel(e.status)}</div>
              {e.reason && <div className="break-words text-xs text-fg-subtle">{e.reason}</div>}
            </div>
            <time className="shrink-0 text-xs text-fg-subtle tabular">{dateTime(e.at)}</time>
          </li>
        ))}
      </ol>
    </Section>
  );
}
