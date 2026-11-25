import { useEffect, useState, type ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Field, Input, Textarea } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { ConfirmDialog } from "@/components/confirm";
import type { Project } from "./queries";
import { api, errorMessage, unwrap } from "@/lib/api/client";

type Form = Pick<
  Project,
  | "name"
  | "description"
  | "enabled"
  | "queueWhenDisconnected"
  | "digestOnReconnect"
  | "digestThreshold"
  | "dedupeWindowSeconds"
  | "rateLimitPerMinute"
  | "defaultFormat"
  | "retentionDays"
> & { maxAlertAgeSeconds: number };

const ageOptions = [
  { value: "3600", label: "1 hour" },
  { value: "21600", label: "6 hours" },
  { value: "86400", label: "24 hours" },
  { value: "259200", label: "3 days" },
  { value: "604800", label: "7 days" },
  { value: "0", label: "Never expire" },
];

const dedupeOptions = [
  { value: "0", label: "Off" },
  { value: "60", label: "1 minute" },
  { value: "300", label: "5 minutes" },
  { value: "600", label: "10 minutes" },
  { value: "1800", label: "30 minutes" },
  { value: "3600", label: "1 hour" },
];

function toForm(p: Project): Form {
  return {
    name: p.name,
    description: p.description,
    enabled: p.enabled,
    queueWhenDisconnected: p.queueWhenDisconnected,
    maxAlertAgeSeconds: p.maxAlertAgeSeconds ?? 0,
    digestOnReconnect: p.digestOnReconnect,
    digestThreshold: p.digestThreshold,
    dedupeWindowSeconds: p.dedupeWindowSeconds,
    rateLimitPerMinute: p.rateLimitPerMinute,
    defaultFormat: p.defaultFormat,
    retentionDays: p.retentionDays,
  };
}

function withCurrent(opts: { value: string; label: string }[], v: number, fmt: (n: number) => string) {
  return opts.some((o) => o.value === String(v)) ? opts : [...opts, { value: String(v), label: fmt(v) }];
}

export function SettingsTab({ project }: { project: Project }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [form, setForm] = useState<Form>(() => toForm(project));
  const [deleting, setDeleting] = useState(false);
  useEffect(() => setForm(toForm(project)), [project]);

  const dirty = JSON.stringify(form) !== JSON.stringify(toForm(project));
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setForm((f) => ({ ...f, [k]: v }));

  const save = useMutation({
    mutationFn: () => unwrap(api.PATCH("/projects/{project}", { params: { path: { project: project.id } }, body: form })),
    onSuccess: (p) => {
      qc.setQueryData(["projects", project.slug], p);
      qc.invalidateQueries({ queryKey: ["projects"], exact: true });
      toast.success("Settings saved");
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <div className="max-w-3xl space-y-10 pb-20">
      <Group title="General">
        <div className="grid gap-4 p-4 sm:grid-cols-2">
          <Field label="Name">
            <Input value={form.name} onChange={(e) => set("name", e.target.value)} maxLength={80} />
          </Field>
          <Field label="Slug" hint="Can't be changed.">
            <Input value={project.slug} disabled className="font-mono" />
          </Field>
          <Field label="Description" className="sm:col-span-2">
            <Textarea value={form.description} onChange={(e) => set("description", e.target.value)} maxLength={500} rows={2} placeholder="What this app is" />
          </Field>
        </div>
        {!project.isSystem && (
          <Row title="Accept alerts" description="When off, the API returns 403 for this project.">
            <Switch checked={form.enabled} onCheckedChange={(v) => set("enabled", v)} />
          </Row>
        )}
      </Group>

      <Group title="Delivery">
        <Row title="Hold alerts while a connection is down" description="Held alerts are sent when the connection comes back. Otherwise they fail right away.">
          <Switch checked={form.queueWhenDisconnected} onCheckedChange={(v) => set("queueWhenDisconnected", v)} />
        </Row>
        <Row title="Expire alerts after" description="Held or retrying alerts older than this are dropped.">
          <Select
            className="w-40"
            value={String(form.maxAlertAgeSeconds)}
            onValueChange={(v) => set("maxAlertAgeSeconds", Number(v))}
            options={withCurrent(ageOptions, form.maxAlertAgeSeconds, (n) => `${n}s`)}
          />
        </Row>
        <Row title="Send a digest on reconnect" description="When many alerts were held, send one summary instead of each one.">
          <Switch checked={form.digestOnReconnect} onCheckedChange={(v) => set("digestOnReconnect", v)} />
        </Row>
        {form.digestOnReconnect && (
          <Row title="Digest threshold" description="Minimum number of held alerts that triggers a digest.">
            <Input type="number" className="w-24 text-right tabular" min={2} max={1000} value={form.digestThreshold} onChange={(e) => set("digestThreshold", Number(e.target.value))} />
          </Row>
        )}
        <Row title="Default format" description="Used when an alert doesn't set its own format.">
          <Select
            className="w-40"
            value={form.defaultFormat}
            onValueChange={(v) => set("defaultFormat", v as Form["defaultFormat"])}
            options={[
              { value: "text", label: "Plain text" },
              { value: "markdown", label: "Markdown" },
              { value: "html", label: "HTML" },
            ]}
          />
        </Row>
      </Group>

      <Group title="Noise control">
        <Row title="Dedupe window" description="Repeats with the same dedupeKey inside this window are counted, not sent.">
          <Select
            className="w-40"
            value={String(form.dedupeWindowSeconds)}
            onValueChange={(v) => set("dedupeWindowSeconds", Number(v))}
            options={withCurrent(dedupeOptions, form.dedupeWindowSeconds, (n) => `${n}s`)}
          />
        </Row>
        <Row title="Rate limit" description="Alerts per minute before the API returns 429.">
          <Input type="number" className="w-24 text-right tabular" min={1} max={10000} value={form.rateLimitPerMinute} onChange={(e) => set("rateLimitPerMinute", Number(e.target.value))} />
        </Row>
        <Row title="Keep alert history for" description="Days of alerts and delivery logs to keep.">
          <div className="flex items-center gap-2">
            <Input type="number" className="w-24 text-right tabular" min={1} max={3650} value={form.retentionDays} onChange={(e) => set("retentionDays", Number(e.target.value))} />
            <span className="text-[13px] text-fg-muted">days</span>
          </div>
        </Row>
      </Group>

      {!project.isSystem && (
        <Group title="Danger zone" danger>
          <Row title="Delete project" description="Removes the project, its keys, destinations and alert history.">
            <Button variant="danger" onClick={() => setDeleting(true)}>
              Delete project
            </Button>
          </Row>
        </Group>
      )}

      <div
        className={`fixed bottom-5 left-1/2 z-40 flex -translate-x-1/2 items-center gap-3 rounded-lg border border-border-strong bg-surface-2 py-2 pl-4 pr-2 shadow-2xl shadow-black/60 transition-all duration-200 md:left-[calc(50%+116px)] ${dirty ? "translate-y-0 opacity-100" : "pointer-events-none translate-y-4 opacity-0"}`}
      >
        <span className="text-[13px] text-fg-muted">Unsaved changes</span>
        <Button variant="ghost" size="sm" onClick={() => setForm(toForm(project))}>
          Reset
        </Button>
        <Button variant="primary" size="sm" loading={save.isPending} onClick={() => save.mutate()}>
          Save
        </Button>
      </div>

      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${project.name}?`}
        description="All API keys stop working and alert history is removed. This can't be undone."
        confirmLabel="Delete project"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/projects/{project}", { params: { path: { project: project.id } } }));
          qc.invalidateQueries({ queryKey: ["projects"] });
          toast.success("Project deleted");
          navigate({ to: "/projects" });
        }}
      />
    </div>
  );
}

function Group({ title, children, danger }: { title: string; children: ReactNode; danger?: boolean }) {
  return (
    <section>
      <h3 className={`mb-3 text-[13px] font-medium ${danger ? "text-danger" : "text-fg"}`}>{title}</h3>
      <div className={`divide-y divide-border overflow-hidden rounded-lg border bg-surface ${danger ? "border-danger/25" : "border-border"}`}>{children}</div>
    </section>
  );
}

export function Row({ title, description, children }: { title: string; description?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 px-4 py-3.5 transition-colors hover:bg-surface-2/25">
      <div className="min-w-[12rem] max-w-md flex-1">
        <div className="text-[13px] font-medium">{title}</div>
        {description && <div className="mt-0.5 text-[13px] text-fg-muted">{description}</div>}
      </div>
      <div className="max-w-full shrink-0">{children}</div>
    </div>
  );
}
