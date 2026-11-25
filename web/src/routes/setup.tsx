import { useState } from "react";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { AuthLayout } from "@/features/auth/auth-layout";
import { authStateQuery } from "@/features/auth/queries";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { api, errorMessage, unwrap } from "@/lib/api/client";

export const Route = createFileRoute("/setup")({
  beforeLoad: async ({ context }) => {
    const s = await context.queryClient.fetchQuery(authStateQuery);
    if (!s.setupRequired) throw redirect({ to: "/login" });
  },
  component: Setup,
});

function Setup() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [form, setForm] = useState({ setupToken: "", email: "", password: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await unwrap(api.POST("/auth/setup", { body: form }));
      await qc.invalidateQueries({ queryKey: ["auth"] });
      navigate({ to: "/" });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const set = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement>) => setForm({ ...form, [k]: e.target.value });

  return (
    <AuthLayout
      title="Set up Raven"
      subtitle="Create the admin account for this instance."
      footer={<>The setup token is printed in the server logs on startup.</>}
    >
      <form onSubmit={submit} className="space-y-4">
        <Field label="Setup token" htmlFor="token">
          <Input id="token" className="font-mono" value={form.setupToken} onChange={set("setupToken")} autoFocus required autoComplete="off" spellCheck={false} />
        </Field>
        <Field label="Email" htmlFor="email">
          <Input id="email" type="email" value={form.email} onChange={set("email")} required autoComplete="username" />
        </Field>
        <Field label="Password" htmlFor="password" hint="At least 12 characters.">
          <Input id="password" type="password" value={form.password} onChange={set("password")} required minLength={12} autoComplete="new-password" />
        </Field>
        {error && <p className="rounded-md border border-danger/20 bg-danger/10 px-3 py-2 text-[13px] text-danger">{error}</p>}
        <Button type="submit" variant="primary" size="lg" className="w-full" loading={busy}>
          Create account
        </Button>
      </form>
    </AuthLayout>
  );
}
