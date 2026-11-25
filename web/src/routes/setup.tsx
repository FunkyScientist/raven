import { useState } from "react";
import { CircleAlert } from "lucide-react";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { AuthLayout } from "@/features/auth/auth-layout";
import { authStateQuery } from "@/features/auth/queries";
import { Button } from "@/components/ui/button";
import { Field, Input, PasswordInput } from "@/components/ui/input";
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
        <Field label="Password" htmlFor="password">
          <PasswordInput id="password" value={form.password} onChange={set("password")} required minLength={12} autoComplete="new-password" />
          <Strength value={form.password} />
        </Field>
        {error && (
          <p role="alert" className="flex animate-slide-up items-start gap-2 rounded-md border border-danger/20 bg-danger/10 px-3 py-2 text-[13px] text-danger">
            <CircleAlert className="mt-0.5 size-3.5 shrink-0" />
            {error}
          </p>
        )}
        <Button type="submit" variant="primary" size="lg" className="w-full" loading={busy}>
          Create account
        </Button>
      </form>
    </AuthLayout>
  );
}

/** Length-based meter: the server's rule is 12+ characters, longer is better. */
function Strength({ value }: { value: string }) {
  const n = value.length;
  const level = n === 0 ? 0 : n < 12 ? 1 : n < 16 ? 2 : n < 20 ? 3 : 4;
  const label = ["At least 12 characters.", `${12 - n} more character${12 - n === 1 ? "" : "s"} to go`, "Good", "Strong", "Excellent"][level];
  const color = ["bg-surface-3", "bg-orange", "bg-warn", "bg-ok", "bg-accent"][level];
  return (
    <div className="space-y-1.5 pt-0.5">
      <div className="flex gap-1">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="h-1 flex-1 overflow-hidden rounded-full bg-surface-3">
            <div className={`h-full rounded-full transition-all duration-300 ${i <= level ? `${color} w-full` : "w-0"}`} />
          </div>
        ))}
      </div>
      <p className="text-xs text-fg-subtle">{label}</p>
    </div>
  );
}
