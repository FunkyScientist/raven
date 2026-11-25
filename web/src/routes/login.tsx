import { useState } from "react";
import { CircleAlert } from "lucide-react";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AuthLayout } from "@/features/auth/auth-layout";
import { authStateQuery } from "@/features/auth/queries";
import { PasskeyLoginButton, PasskeyConfirm } from "@/features/auth/passkey";
import { Button } from "@/components/ui/button";
import { Field, Input, PasswordInput } from "@/components/ui/input";
import { api, errorMessage, unwrap } from "@/lib/api/client";

type Search = { next?: string };

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): Search => ({ next: typeof s.next === "string" ? s.next : undefined }),
  beforeLoad: async ({ context }) => {
    const s = await context.queryClient.fetchQuery(authStateQuery);
    if (s.setupRequired) throw redirect({ to: "/setup" });
    if (s.authenticated) throw redirect({ to: "/" });
  },
  component: Login,
});

function safeNext(next?: string) {
  return next && next.startsWith("/") && !next.startsWith("//") ? next : "/";
}

function Login() {
  const { next } = Route.useSearch();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data: state } = useQuery(authStateQuery);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function done() {
    await qc.invalidateQueries({ queryKey: ["auth"] });
    navigate({ to: safeNext(next) });
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const res = await unwrap(api.POST("/auth/login", { body: { email, password } }));
      if (res.stage === "needs_passkey") {
        await qc.invalidateQueries({ queryKey: ["auth"] });
        return;
      }
      await done();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  if (state?.stage === "needs_passkey") {
    return (
      <AuthLayout title="Confirm it's you" subtitle="Your account requires a passkey after the password.">
        <PasskeyConfirm onDone={done} />
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title="Sign in to Raven" subtitle="Welcome back.">
      <div className="space-y-4">
        {state?.passkeyLogin && (
          <>
            <PasskeyLoginButton onDone={done} onError={setError} />
            {state.passwordLogin && (
              <div className="flex items-center gap-3 text-[11px] uppercase tracking-wider text-fg-subtle">
                <div className="h-px flex-1 bg-border" />
                or
                <div className="h-px flex-1 bg-border" />
              </div>
            )}
          </>
        )}
        {state?.passwordLogin !== false && (
          <form onSubmit={submit} className="space-y-4">
            <Field label="Email" htmlFor="email">
              <Input id="email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus={!state?.passkeyLogin} autoComplete="username webauthn" />
            </Field>
            <Field label="Password" htmlFor="password">
              <PasswordInput id="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="current-password" />
            </Field>
            <Button type="submit" variant={state?.passkeyLogin ? "secondary" : "primary"} size="lg" className="w-full" loading={busy}>
              Sign in
            </Button>
          </form>
        )}
        {error && (
          <p role="alert" className="flex animate-slide-up items-start gap-2 rounded-md border border-danger/20 bg-danger/10 px-3 py-2 text-[13px] text-danger">
            <CircleAlert className="mt-0.5 size-3.5 shrink-0" />
            {error}
          </p>
        )}
      </div>
    </AuthLayout>
  );
}
