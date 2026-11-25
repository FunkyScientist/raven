import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Laptop, Smartphone } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader, Section } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Field, Input } from "@/components/ui/input";
import { ConfirmDialog } from "@/components/confirm";
import { PasskeysSection } from "@/features/auth/passkeys-section";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { timeAgo } from "@/lib/format";

export const Route = createFileRoute("/_app/settings/security")({
  component: Security,
});

const sessionsQuery = { queryKey: ["auth", "sessions"], queryFn: () => unwrap(api.GET("/auth/sessions")) };

function Security() {
  return (
    <Page>
      <PageHeader title="Security" description="How you sign in, and where you're signed in." />
      <div className="space-y-12">
        <PasskeysSection />
        <PasswordSection />
        <SessionsSection />
      </div>
    </Page>
  );
}

function PasswordSection() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const change = useMutation({
    mutationFn: () => unwrap(api.POST("/auth/password", { body: { current, next } })),
    onSuccess: () => {
      setCurrent("");
      setNext("");
      toast.success("Password changed. Other sessions were signed out.");
    },
    onError: (e) => toast.error(errorMessage(e)),
  });
  return (
    <Section title="Password" description="Changing it signs out every other session.">
      <form
        className="grid max-w-xl gap-4 surface rounded-xl p-4 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate();
        }}
      >
        <Field label="Current password">
          <Input type="password" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
        </Field>
        <Field label="New password" hint="At least 12 characters.">
          <Input type="password" value={next} onChange={(e) => setNext(e.target.value)} autoComplete="new-password" minLength={12} required />
        </Field>
        <div className="sm:col-span-2">
          <Button type="submit" loading={change.isPending} disabled={!current || next.length < 12}>
            Change password
          </Button>
        </div>
      </form>
    </Section>
  );
}

function deviceLabel(ua: string) {
  const browser = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : /curl/.test(ua) ? "curl" : "Browser";
  const os = /iPhone|iPad/.test(ua) ? "iOS" : /Android/.test(ua) ? "Android" : /Mac OS X/.test(ua) ? "macOS" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  return { label: os ? `${browser} on ${os}` : browser, mobile: /iPhone|Android/.test(ua) };
}

function SessionsSection() {
  const qc = useQueryClient();
  const { data: sessions } = useQuery(sessionsQuery);
  const [confirmAll, setConfirmAll] = useState(false);
  const others = sessions?.filter((s) => !s.current).length ?? 0;
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/auth/sessions/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: sessionsQuery.queryKey }),
    onError: (e) => toast.error(errorMessage(e)),
  });
  return (
    <Section
      title="Active sessions"
      description="Devices currently signed in to this dashboard."
      actions={
        others > 0 && (
          <Button variant="ghost" size="sm" onClick={() => setConfirmAll(true)}>
            Sign out everywhere else
          </Button>
        )
      }
    >
      <div className="surface overflow-hidden rounded-xl">
        {sessions?.map((s) => {
          const d = deviceLabel(s.userAgent);
          const Icon = d.mobile ? Smartphone : Laptop;
          return (
            <div key={s.id} className="flex items-center gap-4 border-b border-border bg-surface px-4 py-3 last:border-0 transition-colors hover:bg-surface-2/40">
              <Icon className="size-4 text-fg-subtle" />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 text-[13px] font-medium">
                  {d.label}
                  {s.current && <Badge tone="accent">This device</Badge>}
                </div>
                <div className="text-xs text-fg-subtle">
                  {s.ip || "unknown IP"} · active {timeAgo(s.lastSeenAt)}
                </div>
              </div>
              {!s.current && (
                <Button variant="ghost" size="sm" onClick={() => revoke.mutate(s.id)}>
                  Revoke
                </Button>
              )}
            </div>
          );
        })}
      </div>
      <ConfirmDialog
        open={confirmAll}
        onOpenChange={setConfirmAll}
        title="Sign out other sessions?"
        description={`${others} other session${others === 1 ? "" : "s"} will be signed out.`}
        confirmLabel="Sign out"
        onConfirm={async () => {
          await unwrap(api.DELETE("/auth/sessions"));
          qc.invalidateQueries({ queryKey: sessionsQuery.queryKey });
        }}
      />
    </Section>
  );
}
