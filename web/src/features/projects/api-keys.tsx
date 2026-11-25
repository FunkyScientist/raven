import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookOpen, KeyRound, Plus } from "lucide-react";
import { toast } from "sonner";
import { Section, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { CodeBlock, CopyField } from "@/components/copy";
import { ConfirmDialog } from "@/components/confirm";
import { apiKeysQuery, type APIKey, type Project } from "./queries";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { timeAgo } from "@/lib/format";
import { useConfig } from "@/features/system/config";

export function ApiKeysTab({ project }: { project: Project }) {
  const { data: keys } = useQuery(apiKeysQuery(project.slug));
  const [creating, setCreating] = useState(false);
  const [revoke, setRevoke] = useState<APIKey | null>(null);
  const qc = useQueryClient();
  const { apiUrl } = useConfig();

  const active = keys?.filter((k) => !k.revokedAt) ?? [];
  const revoked = keys?.filter((k) => k.revokedAt) ?? [];

  return (
    <Section
      title="API keys"
      description="Apps use these to send alerts to this project. Keys are shown once when created."
      actions={
        <>
          <Button variant="ghost" asChild>
            <a href={`${apiUrl}/docs`} target="_blank" rel="noreferrer">
              <BookOpen /> API docs
            </a>
          </Button>
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus /> Create key
          </Button>
        </>
      }
    >
      {keys && keys.length === 0 ? (
        <EmptyState icon={KeyRound} title="No API keys" description="Create a key and use it as a Bearer token on POST /v1/alerts." />
      ) : (
        <div className="surface overflow-hidden rounded-xl">
          {[...active, ...revoked].map((k) => (
            <div key={k.id} className="flex items-center gap-4 border-b border-border bg-surface px-4 py-3 last:border-0 transition-colors hover:bg-surface-2/40">
              <KeyRound className="size-4 shrink-0 text-fg-subtle" />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="text-[13px] font-medium">{k.name}</span>
                  {k.revokedAt && <Badge tone="danger">Revoked</Badge>}
                </div>
                <div className="font-mono text-xs text-fg-subtle">{k.prefix}…</div>
              </div>
              <div className="hidden text-right text-xs text-fg-subtle sm:block">
                <div>Created {timeAgo(k.createdAt)}</div>
                <div>Used {timeAgo(k.lastUsedAt)}</div>
              </div>
              {!k.revokedAt ? (
                <Button variant="ghost" size="sm" onClick={() => setRevoke(k)}>
                  Revoke
                </Button>
              ) : (
                <div className="w-[62px]" />
              )}
            </div>
          ))}
        </div>
      )}

      <CreateKeyDialog project={project} open={creating} onOpenChange={setCreating} />
      <ConfirmDialog
        open={!!revoke}
        onOpenChange={(o) => !o && setRevoke(null)}
        title={`Revoke "${revoke?.name}"?`}
        description="Apps using this key will immediately get 401 errors. This can't be undone."
        confirmLabel="Revoke key"
        destructive
        onConfirm={async () => {
          await unwrap(api.DELETE("/projects/{project}/api-keys/{keyId}", { params: { path: { project: project.slug, keyId: revoke!.id } } }));
          qc.invalidateQueries({ queryKey: apiKeysQuery(project.slug).queryKey });
          toast.success("Key revoked");
        }}
      />
    </Section>
  );
}

function CreateKeyDialog({ project, open, onOpenChange }: { project: Project; open: boolean; onOpenChange: (o: boolean) => void }) {
  const qc = useQueryClient();
  const [name, setName] = useState("production");
  const [key, setKey] = useState<string | null>(null);
  const { apiUrl } = useConfig();
  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/projects/{project}/api-keys", { params: { path: { project: project.slug } }, body: { name } })),
    onSuccess: (k) => {
      setKey(k.key);
      qc.invalidateQueries({ queryKey: apiKeysQuery(project.slug).queryKey });
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  function close(o: boolean) {
    onOpenChange(o);
    if (!o) {
      setTimeout(() => {
        setKey(null);
        setName("production");
      }, 200);
    }
  }

  const curl = key
    ? `curl -X POST ${apiUrl}/v1/alerts \\
  -H "Authorization: Bearer ${key}" \\
  -H "Content-Type: application/json" \\
  -d '{"level":"warning","subject":"Disk 85%","message":"db-1 /var at 85%"}'`
    : "";

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent
        title={key ? "Save your key" : "Create API key"}
        description={key ? "This is the only time the full key is shown. Store it somewhere safe." : "Name it after where it'll be used."}
        className="sm:max-w-lg"
      >
        {key ? (
          <div className="space-y-4">
            <CopyField value={key} className="border-accent/30 bg-accent-soft" />
            <div className="space-y-1.5">
              <div className="text-xs text-fg-subtle">API docs: share this link with the key</div>
              <CopyField value={`${apiUrl}/docs`} mono={false} />
            </div>
            <div className="space-y-1.5">
              <div className="text-xs text-fg-subtle">Send an alert</div>
              <CodeBlock code={curl} />
            </div>
            <DialogFooter>
              <Button variant="primary" onClick={() => close(false)}>
                Done
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              create.mutate();
            }}
          >
            <Field label="Name" htmlFor="kname">
              <Input id="kname" value={name} onChange={(e) => setName(e.target.value)} autoFocus required maxLength={60} />
            </Field>
            <DialogFooter>
              <Button type="button" variant="ghost" onClick={() => close(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" loading={create.isPending}>
                Create key
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
