import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Cloud, KeyRound, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Section, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Field, Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Dropdown, DropdownContent, DropdownItem, DropdownTrigger } from "@/components/ui/dropdown";
import { ConfirmDialog } from "@/components/confirm";
import { meQuery } from "./queries";
import { passkeyError, passkeysSupported, registerPasskey } from "./passkey";
import { api, errorMessage, unwrap, type Schemas } from "@/lib/api/client";
import { timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";

type Passkey = Schemas["Passkey"];
const passkeysQuery = { queryKey: ["auth", "passkeys"], queryFn: () => unwrap(api.GET("/auth/passkeys")) };

function guessName() {
  const ua = navigator.userAgent;
  if (/iPhone/.test(ua)) return "iPhone";
  if (/iPad/.test(ua)) return "iPad";
  if (/Android/.test(ua)) return "Android phone";
  if (/Mac OS X/.test(ua)) return "Mac";
  if (/Windows/.test(ua)) return "Windows Hello";
  return "Passkey";
}

export function PasskeysSection() {
  const qc = useQueryClient();
  const { data: keys } = useQuery(passkeysQuery);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<Passkey | null>(null);
  const [removing, setRemoving] = useState<Passkey | null>(null);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["auth"] });
  };

  return (
    <>
      <Section
        title="Passkeys"
        description="Sign in with Touch ID, Windows Hello, your phone or a security key. Nothing to type, nothing to phish."
        actions={
          <Button variant="primary" onClick={() => setAdding(true)} disabled={!passkeysSupported()}>
            <Plus /> Add passkey
          </Button>
        }
      >
        {keys && keys.length === 0 ? (
          <EmptyState icon={KeyRound} title="No passkeys yet" description="Add one on each device you use, so you're never locked out." className="py-10" />
        ) : (
          <div className="surface overflow-hidden rounded-xl">
            {keys?.map((k) => (
              <div key={k.id} className="flex items-center gap-4 border-b border-border bg-surface px-4 py-3 last:border-0 transition-colors hover:bg-surface-2/40">
                <KeyRound className="size-4 text-fg-subtle" />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 text-[13px] font-medium">
                    {k.name}
                    {k.synced && (
                      <Badge>
                        <Cloud className="size-3" /> Synced
                      </Badge>
                    )}
                  </div>
                  <div className="text-xs text-fg-subtle">
                    Added {timeAgo(k.createdAt)} · {k.lastUsedAt ? `used ${timeAgo(k.lastUsedAt)}` : "never used"}
                  </div>
                </div>
                <Dropdown>
                  <DropdownTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label="More">
                      <MoreHorizontal />
                    </Button>
                  </DropdownTrigger>
                  <DropdownContent>
                    <DropdownItem onSelect={() => setRenaming(k)}>
                      <Pencil /> Rename
                    </DropdownItem>
                    <DropdownItem destructive onSelect={() => setRemoving(k)}>
                      <Trash2 /> Remove
                    </DropdownItem>
                  </DropdownContent>
                </Dropdown>
              </div>
            ))}
          </div>
        )}
      </Section>

      <LoginModeSection passkeys={keys?.length ?? 0} />

      <NameDialog
        open={adding}
        title="Add a passkey"
        description="Give it a name so you can tell your devices apart."
        initial={guessName()}
        submit="Continue"
        onClose={() => setAdding(false)}
        onSubmit={async (name) => {
          try {
            await registerPasskey(name);
            toast.success("Passkey added. Other sessions were signed out.");
            refresh();
            setAdding(false);
          } catch (e) {
            toast.error(passkeyError(e));
          }
        }}
      />
      <NameDialog
        open={!!renaming}
        title="Rename passkey"
        initial={renaming?.name ?? ""}
        submit="Save"
        onClose={() => setRenaming(null)}
        onSubmit={async (name) => {
          try {
            await unwrap(api.PATCH("/auth/passkeys/{id}", { params: { path: { id: renaming!.id } }, body: { name } }));
            refresh();
            setRenaming(null);
          } catch (e) {
            toast.error(errorMessage(e));
          }
        }}
      />
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={`Remove "${removing?.name}"?`}
        description="You won't be able to sign in with it any more. Other sessions are signed out."
        confirmLabel="Remove"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/auth/passkeys/{id}", { params: { path: { id: removing!.id } } }));
          refresh();
        }}
      />
    </>
  );
}

function NameDialog({
  open,
  title,
  description,
  initial,
  submit,
  onClose,
  onSubmit,
}: {
  open: boolean;
  title: string;
  description?: string;
  initial: string;
  submit: string;
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(initial);
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (o) setName(initial);
        else onClose();
      }}
    >
      <DialogContent title={title} description={description} onOpenAutoFocus={() => setName(initial)}>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            await onSubmit(name.trim() || initial);
            setBusy(false);
          }}
        >
          <Field label="Name">
            <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={60} autoFocus />
          </Field>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={busy}>
              {submit}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

const modes = [
  { value: "password_or_passkey", title: "Password or passkey", description: "Either one signs you in.", needs: 0 },
  { value: "password_and_passkey", title: "Password, then passkey", description: "Two steps: your password, then a passkey to confirm.", needs: 1 },
  { value: "passkey_only", title: "Passkey only", description: "Password sign-in is turned off. Needs at least 2 passkeys.", needs: 2 },
] as const;

function LoginModeSection({ passkeys }: { passkeys: number }) {
  const qc = useQueryClient();
  const { data: me } = useQuery(meQuery);
  const set = useMutation({
    mutationFn: (mode: (typeof modes)[number]["value"]) => unwrap(api.PUT("/auth/login-mode", { body: { mode } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["auth"] });
      toast.success("Sign-in method updated");
    },
    onError: (e) => toast.error(errorMessage(e)),
  });
  return (
    <Section title="Sign-in method" description="Recovery always works from the server with raven admin reset-password or reset-passkeys.">
      <div className="grid gap-2 sm:grid-cols-3">
        {modes.map((m) => {
          const active = me?.loginMode === m.value;
          const locked = passkeys < m.needs;
          return (
            <button
              key={m.value}
              type="button"
              disabled={locked || active || set.isPending}
              onClick={() => set.mutate(m.value)}
              className={cn(
                "rounded-lg border p-3.5 text-left transition-colors disabled:cursor-default",
                active ? "border-accent/50 bg-accent-soft" : "border-border bg-surface hover:border-border-strong",
                locked && "opacity-50",
              )}
            >
              <div className="flex items-center justify-between gap-2 text-[13px] font-medium">
                {m.title}
                <span className={cn("size-3.5 rounded-full border", active ? "border-accent bg-accent shadow-[inset_0_0_0_3px_var(--color-bg)]" : "border-border-strong")} />
              </div>
              <div className="mt-1 text-xs text-fg-muted">{m.description}</div>
              {locked && <div className="mt-2 text-[11px] text-fg-subtle">Add {m.needs - passkeys} more passkey{m.needs - passkeys > 1 ? "s" : ""}</div>}
            </button>
          );
        })}
      </div>
    </Section>
  );
}
