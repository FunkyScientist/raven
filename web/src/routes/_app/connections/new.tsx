import { useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowLeft, ChevronRight, CircleCheck, CircleX, ExternalLink } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Segmented } from "@/components/ui/tabs";
import { KindTile, kinds, kindLabel, type Kind } from "@/features/connections/kinds";
import { ConfigFields } from "@/features/connections/config-form";
import { smtpPresets, splitValues } from "@/features/connections/fields";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { spotlight } from "@/lib/hooks";

type Search = { kind?: Kind };

export const Route = createFileRoute("/_app/connections/new")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    kind: kinds.some((k) => k.kind === s.kind) ? (s.kind as Kind) : undefined,
  }),
  component: NewConnection,
});

const defaultNames: Record<Kind, string> = {
  whatsapp: "WhatsApp",
  discord: "Discord alerts",
  graph: "Microsoft 365 mail",
  smtp: "Email",
};

function NewConnection() {
  const { kind } = Route.useSearch();
  const navigate = useNavigate();

  return (
    <Page>
      <PageHeader
        crumbs={[{ label: "Connections", to: "/connections" }]}
        title={kind ? `Connect ${kindLabel(kind)}` : "Add connection"}
        description={kind ? undefined : "Pick a platform. You can add as many connections as you like."}
      />
      {!kind ? (
        <div className="stagger grid gap-3 sm:grid-cols-2">
          {kinds.map((k) => (
            <button
              key={k.kind}
              onPointerMove={spotlight}
              onClick={() => navigate({ to: "/connections/new", search: { kind: k.kind } })}
              className="surface spotlight group flex items-center gap-4 rounded-xl p-4 text-left transition-[border-color,transform,box-shadow] duration-200 hover:-translate-y-0.5 hover:border-border-strong hover:shadow-[var(--shadow-pop)]"
            >
              <KindTile kind={k.kind} className="size-11 transition-transform duration-300 ease-[var(--ease-spring)] group-hover:scale-110" />
              <div className="min-w-0 flex-1">
                <div className="text-sm font-medium">{k.label}</div>
                <div className="text-[13px] text-fg-muted">{k.description}</div>
              </div>
              <ChevronRight className="size-4 -translate-x-1 text-fg-subtle opacity-0 transition-all group-hover:translate-x-0 group-hover:opacity-100" />
            </button>
          ))}
        </div>
      ) : (
        <ConnectionForm kind={kind} key={kind} />
      )}
    </Page>
  );
}

function ConnectionForm({ kind }: { kind: Kind }) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState(defaultNames[kind]);
  const [preset, setPreset] = useState<keyof typeof smtpPresets>("gmail");
  const [values, setValues] = useState<Record<string, unknown>>(kind === "smtp" ? { ...smtpPresets.gmail } : kind === "graph" ? { save_to_sent_items: false } : {});
  const [expires, setExpires] = useState("");
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);

  const body = () => {
    const { config, secret } = splitValues(kind, values);
    return {
      kind,
      name,
      config,
      secret,
      credentialExpiresAt: expires ? new Date(expires + "T00:00:00Z").toISOString() : undefined,
    };
  };

  const test = useMutation({
    mutationFn: () => unwrap(api.POST("/connections/test", { body: body() })),
    onSuccess: setResult,
    onError: (e) => setResult({ ok: false, message: errorMessage(e) }),
  });

  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/connections", { body: body() })),
    onSuccess: (c) => {
      qc.invalidateQueries({ queryKey: ["connections"] });
      toast.success(`${c.name} added`);
      navigate({ to: "/connections/$id", params: { id: c.id }, search: kind === "whatsapp" ? { link: true } : {} });
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <form
      className="max-w-2xl space-y-6"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <button type="button" onClick={() => navigate({ to: "/connections/new" })} className="-mt-2 flex items-center gap-1.5 text-[13px] text-fg-muted hover:text-fg">
        <ArrowLeft className="size-3.5" /> Choose a different platform
      </button>

      {kind === "graph" && <GraphChecklist />}
      {kind === "whatsapp" && (
        <div className="surface rounded-xl p-4 text-[13px] text-fg-muted">
          <p>
            After saving, you'll link the number by scanning a QR code or entering a pairing code on the phone. Use a <span className="text-fg">dedicated number</span> and keep that phone online.
          </p>
        </div>
      )}

      <div className="space-y-4 surface rounded-xl p-5">
        <Field label="Name" hint="Shown in the dashboard. Something like “Ops WhatsApp” or “Team Gmail”.">
          <Input value={name} onChange={(e) => setName(e.target.value)} required maxLength={80} />
        </Field>

        {kind === "smtp" && (
          <div className="space-y-3">
            <Segmented
              value={preset}
              onChange={(p) => {
                setPreset(p);
                setValues((v) => ({ ...v, ...smtpPresets[p] }));
              }}
              options={[
                { value: "gmail", label: "Gmail" },
                { value: "outlook", label: "Outlook / M365" },
                { value: "custom", label: "Custom" },
              ]}
            />
            {preset === "gmail" && (
              <p className="text-xs text-fg-muted">
                Needs 2-Step Verification and an{" "}
                <a className="text-accent hover:underline" href="https://myaccount.google.com/apppasswords" target="_blank" rel="noreferrer">
                  app password <ExternalLink className="inline size-3" />
                </a>
                . Use your Gmail address as username.
              </p>
            )}
            {preset === "outlook" && (
              <p className="flex gap-2 rounded-md border border-warn/20 bg-warn/5 p-2.5 text-xs text-warn">
                <AlertTriangle className="mt-px size-3.5 shrink-0" />
                Microsoft is phasing out basic SMTP authentication. The Microsoft 365 (Graph) connection is more reliable.
              </p>
            )}
          </div>
        )}

        <ConfigFields kind={kind} values={values} onChange={(k, v) => setValues((s) => ({ ...s, [k]: v }))} />

        {kind === "graph" && (
          <Field label="Client secret expires" hint="Raven warns you 14, 7 and 1 days before.">
            <Input type="date" value={expires} onChange={(e) => setExpires(e.target.value)} className="w-48" />
          </Field>
        )}
      </div>

      {result && (
        <div
          className={cn(
            "flex items-start gap-2.5 rounded-lg border px-4 py-3 text-[13px] animate-slide-up",
            result.ok ? "border-ok/25 bg-ok/5 text-ok" : "border-danger/25 bg-danger/5 text-danger",
          )}
        >
          {result.ok ? <CircleCheck className="mt-px size-4 shrink-0" /> : <CircleX className="mt-px size-4 shrink-0" />}
          <span className="break-words">{result.ok ? "Connection works." : result.message}</span>
        </div>
      )}

      <div className="flex items-center justify-end gap-2">
        {kind !== "whatsapp" && (
          <Button type="button" onClick={() => test.mutate()} loading={test.isPending}>
            Test connection
          </Button>
        )}
        <Button type="submit" variant="primary" loading={create.isPending}>
          {kind === "whatsapp" ? "Continue to linking" : "Save connection"}
        </Button>
      </div>
    </form>
  );
}

function GraphChecklist() {
  const steps = [
    <>
      In the{" "}
      <a className="text-accent hover:underline" href="https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade" target="_blank" rel="noreferrer">
        Entra admin center
      </a>
      , register an app.
    </>,
    <>
      Under API permissions, add the <span className="font-mono text-fg">Mail.Send</span> application permission and grant admin consent.
    </>,
    <>Create a client secret and note its expiry date.</>,
    <>
      Recommended: add an Exchange Application Access Policy so the app can only send as one mailbox.
    </>,
  ];
  return (
    <div className="surface rounded-xl p-5">
      <div className="mb-3 text-[13px] font-medium">Azure setup</div>
      <ol className="space-y-2.5">
        {steps.map((s, i) => (
          <li key={i} className="flex gap-3 text-[13px] text-fg-muted">
            <span className="grid size-5 shrink-0 place-items-center rounded-full border border-accent/30 bg-accent-soft text-[11px] font-medium text-accent tabular">{i + 1}</span>
            <span>{s}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}

