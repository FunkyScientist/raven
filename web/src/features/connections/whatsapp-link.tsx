import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { Check, Loader2, RotateCw, Smartphone } from "lucide-react";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Segmented } from "@/components/ui/tabs";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { onEvent } from "@/lib/sse";
import type { Connection } from "./queries";

type Method = "qr" | "pair_code";
type State =
  | { s: "idle" }
  | { s: "starting" }
  | { s: "qr"; code: string; expiresAt: number }
  | { s: "pair"; code: string }
  | { s: "linked"; jid: string }
  | { s: "failed"; reason: string };

export function WhatsAppLinkDialog({ connection, open, onOpenChange }: { connection: Connection; open: boolean; onOpenChange: (o: boolean) => void }) {
  const qc = useQueryClient();
  const [method, setMethod] = useState<Method>("qr");
  const [phone, setPhone] = useState("");
  const [state, setState] = useState<State>({ s: "idle" });
  const startedFor = useRef<string | null>(null);

  async function start(m: Method) {
    setState({ s: "starting" });
    try {
      await unwrap(api.POST("/connections/{id}/whatsapp/link", { params: { path: { id: connection.id } }, body: { method: m, phone: m === "pair_code" ? phone : undefined } }));
    } catch (e) {
      setState({ s: "failed", reason: errorMessage(e) });
    }
  }

  useEffect(() => {
    if (!open) return;
    return onEvent((type, raw) => {
      const d = raw as Record<string, string | number>;
      if (d.connectionId !== connection.id) return;
      if (type === "wa.qr") setState({ s: "qr", code: d.code as string, expiresAt: Date.now() + Number(d.expiresIn) * 1000 });
      if (type === "wa.pair_code") setState({ s: "pair", code: d.code as string });
      if (type === "wa.linked") {
        setState({ s: "linked", jid: d.jid as string });
        qc.invalidateQueries({ queryKey: ["connections"] });
      }
      if (type === "wa.link_failed") setState({ s: "failed", reason: d.reason as string });
    });
  }, [open, connection.id, qc]);

  // auto-start QR when the dialog opens
  useEffect(() => {
    if (open && method === "qr" && startedFor.current !== connection.id) {
      startedFor.current = connection.id;
      start("qr");
    }
    if (!open) {
      startedFor.current = null;
      setState({ s: "idle" });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const linked = state.s === "linked";

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={linked ? "WhatsApp linked" : `Link ${connection.name}`}
        description={linked ? undefined : "Use the phone that has the number you want Raven to send from."}
        className="sm:max-w-md"
        onInteractOutside={(e) => e.preventDefault()}
      >
        {linked ? (
          <div className="flex flex-col items-center py-4 text-center">
            <div className="mb-4 grid size-14 place-items-center rounded-full bg-accent text-accent-fg animate-[slide-up_300ms_cubic-bezier(0.34,1.56,0.64,1)]">
              <Check className="size-7" strokeWidth={2.5} />
            </div>
            <p className="text-[13px] text-fg-muted">
              Connected as <span className="font-mono text-fg">+{state.jid.split(/[:@.]/)[0]}</span>. Now add groups or chats as destinations in a project.
            </p>
            <div className="mt-6 flex gap-2">
              <Button variant="ghost" onClick={() => onOpenChange(false)}>
                Done
              </Button>
              <Button variant="primary" asChild>
                <Link to="/projects">Choose chats</Link>
              </Button>
            </div>
          </div>
        ) : (
          <div className="space-y-5">
            <Segmented<Method>
              className="w-full [&>button]:flex-1"
              value={method}
              onChange={(m) => {
                setMethod(m);
                if (m === "qr") start("qr");
                else setState({ s: "idle" });
              }}
              options={[
                { value: "qr", label: "QR code" },
                { value: "pair_code", label: "Phone number" },
              ]}
            />

            {method === "qr" ? (
              <QRPane state={state} onRetry={() => start("qr")} />
            ) : (
              <PairPane state={state} phone={phone} setPhone={setPhone} onStart={() => start("pair_code")} />
            )}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

function QRPane({ state, onRetry }: { state: State; onRetry: () => void }) {
  return (
    <div className="space-y-4">
      <div className="mx-auto grid size-[232px] place-items-center rounded-xl bg-white p-3">
        {state.s === "qr" ? (
          <QRCodeSVG value={state.code} size={208} level="L" marginSize={0} />
        ) : state.s === "failed" ? (
          <div className="space-y-3 px-4 text-center">
            <p className="text-[13px] text-zinc-600">{state.reason}</p>
            <Button size="sm" variant="primary" onClick={onRetry}>
              <RotateCw /> Try again
            </Button>
          </div>
        ) : (
          <Loader2 className="size-6 animate-spin text-zinc-400" />
        )}
      </div>
      <div className="h-4 text-center text-[11px] text-fg-subtle tabular">{state.s === "qr" && <Countdown key={state.code} until={state.expiresAt} />}</div>
      <ol className="space-y-1.5 text-[13px] text-fg-muted">
        <Step n={1}>Open WhatsApp on the phone.</Step>
        <Step n={2}>
          Go to <span className="text-fg">Settings → Linked devices → Link a device</span>.
        </Step>
        <Step n={3}>Point the camera at this code.</Step>
      </ol>
    </div>
  );
}

function PairPane({ state, phone, setPhone, onStart }: { state: State; phone: string; setPhone: (p: string) => void; onStart: () => void }) {
  if (state.s === "pair") {
    const c = state.code.replace(/-/g, "");
    return (
      <div className="space-y-4">
        <div className="rounded-lg border border-border bg-bg py-6 text-center">
          <div className="font-mono text-3xl font-semibold tracking-[0.3em] text-accent">
            {c.slice(0, 4)}
            <span className="text-fg-subtle">-</span>
            {c.slice(4)}
          </div>
          <div className="mt-2 flex items-center justify-center gap-1.5 text-xs text-fg-subtle">
            <Loader2 className="size-3 animate-spin" /> Waiting for the phone
          </div>
        </div>
        <ol className="space-y-1.5 text-[13px] text-fg-muted">
          <Step n={1}>On the phone, open the WhatsApp notification, or go to <span className="text-fg">Settings → Linked devices → Link a device</span>.</Step>
          <Step n={2}>
            Tap <span className="text-fg">Link with phone number instead</span>.
          </Step>
          <Step n={3}>Enter the code above.</Step>
        </ol>
      </div>
    );
  }
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        onStart();
      }}
    >
      <Field label="Phone number" hint="Country code and number, digits only.">
        <div className="relative">
          <Smartphone className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-fg-subtle" />
          <Input value={phone} onChange={(e) => setPhone(e.target.value.replace(/[^\d+]/g, ""))} placeholder="923001234567" className="pl-8 font-mono" autoFocus />
        </div>
      </Field>
      {state.s === "failed" && <p className="text-[13px] text-danger">{state.reason}</p>}
      <Button type="submit" variant="primary" className="w-full" loading={state.s === "starting"} disabled={phone.replace(/\D/g, "").length < 7}>
        Get pairing code
      </Button>
    </form>
  );
}

function Step({ n, children }: { n: number; children: React.ReactNode }) {
  return (
    <li className="flex gap-2.5">
      <span className="grid size-5 shrink-0 place-items-center rounded-full border border-border-strong text-[11px] text-fg-subtle">{n}</span>
      <span>{children}</span>
    </li>
  );
}

function Countdown({ until }: { until: number }) {
  const [left, setLeft] = useState(() => Math.max(0, Math.round((until - Date.now()) / 1000)));
  useEffect(() => {
    const t = setInterval(() => setLeft(Math.max(0, Math.round((until - Date.now()) / 1000))), 500);
    return () => clearInterval(t);
  }, [until]);
  return <>{left > 0 ? `refreshes in ${left}s` : "refreshing…"}</>;
}

export async function unlinkWhatsApp(id: string) {
  await unwrap(api.POST("/connections/{id}/whatsapp/unlink", { params: { path: { id } } }));
}
