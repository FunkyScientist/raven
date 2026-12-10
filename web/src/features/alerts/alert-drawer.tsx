import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Download, ExternalLink, Paperclip, RotateCw, X } from "lucide-react";
import { toast } from "sonner";
import { Dialog, SheetContent } from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { CopyButton } from "@/components/copy";
import { DeliveryBadge, LevelBadge } from "@/components/status";
import { KindIcon } from "@/features/connections/kinds";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { bytes, dateTime, shortId, timeAgo } from "@/lib/format";
import { alertQuery } from "./queries";

export function AlertDrawer({ id, onClose }: { id?: string; onClose: () => void }) {
  return (
    <Dialog open={!!id} onOpenChange={(o) => !o && onClose()}>
      {id && <DrawerBody id={id} />}
    </Dialog>
  );
}

function DrawerBody({ id }: { id: string }) {
  const qc = useQueryClient();
  const { data: a } = useQuery(alertQuery(id));
  const act = useMutation({
    mutationFn: ({ kind, did }: { kind: "retry" | "cancel"; did: string }) =>
      kind === "retry"
        ? unwrap(api.POST("/deliveries/{id}/retry", { params: { path: { id: did } } }))
        : unwrap(api.POST("/deliveries/{id}/cancel", { params: { path: { id: did } } })),
    onSuccess: (_d, v) => {
      qc.invalidateQueries({ queryKey: ["alert", id] });
      qc.invalidateQueries({ queryKey: ["alerts"] });
      toast.success(v.kind === "retry" ? "Queued for retry" : "Cancelled");
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <SheetContent
      title={a ? a.subject || "Alert" : "Loading…"}
      description={
        a ? (
          <span className="flex flex-wrap items-center gap-2">
            <LevelBadge level={a.level} />
            {a.isTest && <Badge>Test</Badge>}
            {a.isSystem && <Badge tone="accent">System</Badge>}
            <Link to="/projects/$slug" params={{ slug: a.projectSlug }} className="hover:text-fg">
              {a.projectName}
            </Link>
            <span>·</span>
            <span title={dateTime(a.createdAt)}>{timeAgo(a.createdAt)}</span>
          </span>
        ) : undefined
      }
    >
      {!a ? (
        <div className="space-y-3">
          <Skeleton className="h-24" />
          <Skeleton className="h-40" />
        </div>
      ) : (
        <div className="space-y-7">
          <pre className="whitespace-pre-wrap break-words rounded-lg border border-border bg-bg p-4 font-sans text-[13px] leading-relaxed text-fg">{a.message}</pre>

          {a.repeatCount > 1 && (
            <p className="text-[13px] text-fg-muted">
              Repeated <span className="text-fg">{a.repeatCount}×</span> within the dedupe window (key <span className="font-mono text-xs">{a.dedupeKey}</span>). Repeats aren't sent.
            </p>
          )}

          <Block title="Deliveries">
            <div className="surface overflow-hidden rounded-xl">
              {a.deliveries.length === 0 && <div className="bg-surface px-4 py-3 text-[13px] text-fg-subtle">No deliveries</div>}
              {a.deliveries.map((d) => (
                <div key={d.id} className="border-b border-border bg-surface px-4 py-3 last:border-0 transition-colors hover:bg-surface-2/40">
                  <div className="flex items-center gap-3">
                    <KindIcon kind={d.connectionKind} className="text-fg-muted" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[13px]">
                        {d.destinationName || "Deleted destination"}
                        {d.isDigest && <span className="ml-2 text-xs text-fg-subtle">digest</span>}
                      </div>
                      <div className="truncate text-xs text-fg-subtle">
                        {d.connectionName}
                        {d.attempts > 0 && ` · ${d.attempts} attempt${d.attempts > 1 ? "s" : ""}`}
                        {d.sentAt && ` · sent ${timeAgo(d.sentAt)}`}
                      </div>
                    </div>
                    <DeliveryBadge status={d.status} />
                    {["failed", "expired", "cancelled", "held"].includes(d.status) && (
                      <Button variant="ghost" size="icon-sm" onClick={() => act.mutate({ kind: "retry", did: d.id })} aria-label="Retry">
                        <RotateCw />
                      </Button>
                    )}
                    {["pending", "held"].includes(d.status) && (
                      <Button variant="ghost" size="icon-sm" onClick={() => act.mutate({ kind: "cancel", did: d.id })} aria-label="Cancel">
                        <X />
                      </Button>
                    )}
                  </div>
                  {d.lastError && d.status !== "sent" && (
                    <p className="mt-2 break-words rounded-md bg-danger/5 px-2.5 py-1.5 font-mono text-[11.5px] text-danger/90">{d.lastError}</p>
                  )}
                </div>
              ))}
            </div>
          </Block>

          {Object.keys(a.metadata).length > 0 && (
            <Block title="Metadata">
              <dl className="divide-y divide-border overflow-hidden surface rounded-xl text-[13px]">
                {Object.entries(a.metadata).map(([k, v]) => (
                  <div key={k} className="flex gap-4 px-4 py-2">
                    <dt className="w-32 shrink-0 truncate font-mono text-xs text-fg-subtle">{k}</dt>
                    <dd className="min-w-0 break-words">{typeof v === "object" ? JSON.stringify(v) : String(v)}</dd>
                  </div>
                ))}
              </dl>
            </Block>
          )}

          {a.attachments.length > 0 && (
            <Block title="Attachments">
              <div className="space-y-1.5">
                {a.attachments.map((f) => (
                  <AttachmentRow key={f.id} file={f} />
                ))}
              </div>
            </Block>
          )}

          <Block title="Details">
            <dl className="grid grid-cols-[120px_1fr] gap-y-1.5 text-[13px]">
              <dt className="text-fg-subtle">ID</dt>
              <dd className="flex items-center gap-1 font-mono text-xs">
                #{shortId(a.id)} <CopyButton value={a.id} className="p-1" />
              </dd>
              {a.tags.length > 0 && (
                <>
                  <dt className="text-fg-subtle">Tags</dt>
                  <dd className="flex flex-wrap gap-1">
                    {a.tags.map((t) => (
                      <Badge key={t}>{t}</Badge>
                    ))}
                  </dd>
                </>
              )}
              <dt className="text-fg-subtle">Format</dt>
              <dd>{a.format}</dd>
              <dt className="text-fg-subtle">Received</dt>
              <dd>{dateTime(a.createdAt)}</dd>
              {a.expiresAt && (
                <>
                  <dt className="text-fg-subtle">Expires</dt>
                  <dd>{dateTime(a.expiresAt)}</dd>
                </>
              )}
              {a.sourceIp && (
                <>
                  <dt className="text-fg-subtle">Source IP</dt>
                  <dd className="font-mono text-xs">{a.sourceIp}</dd>
                </>
              )}
            </dl>
          </Block>
        </div>
      )}
    </SheetContent>
  );
}

function Block({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="space-y-2">
      <h4 className="text-xs font-medium uppercase tracking-wider text-fg-subtle">{title}</h4>
      {children}
    </section>
  );
}

type Attachment = { id: string; filename: string; contentType: string; size: number; purged: boolean };

const previewable = (ct: string) => ct.startsWith("image/") && !ct.startsWith("image/svg");

function AttachmentRow({ file: f }: { file: Attachment }) {
  const url = `/admin/api/attachments/${f.id}`;
  const link = "grid size-6 place-items-center rounded text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg";
  return (
    <div className="overflow-hidden rounded-md border border-border bg-surface text-[13px]">
      {!f.purged && previewable(f.contentType) && (
        <a href={url} target="_blank" rel="noreferrer" className="block border-b border-border bg-bg">
          <img src={url} alt={f.filename} loading="lazy" className="mx-auto max-h-56 object-contain" />
        </a>
      )}
      <div className="flex items-center gap-2.5 px-3 py-2">
        <Paperclip className="size-3.5 shrink-0 text-fg-subtle" />
        {f.purged ? (
          <span className="min-w-0 flex-1 truncate text-fg-muted">{f.filename}</span>
        ) : (
          <a href={url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate hover:underline">
            {f.filename}
          </a>
        )}
        <span className="text-xs text-fg-subtle">{f.purged ? "purged" : bytes(f.size)}</span>
        {!f.purged && (
          <span className="-mr-1 flex items-center">
            <a href={url} target="_blank" rel="noreferrer" className={link} title="Open" aria-label={`Open ${f.filename}`}>
              <ExternalLink className="size-3.5" />
            </a>
            <a href={`${url}?download=1`} download={f.filename} className={link} title="Download" aria-label={`Download ${f.filename}`}>
              <Download className="size-3.5" />
            </a>
          </span>
        )}
      </div>
    </div>
  );
}
