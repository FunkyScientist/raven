import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Send } from "lucide-react";
import { toast } from "sonner";
import { Section } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Field, Input, Textarea } from "@/components/ui/input";
import { MarkdownEditor } from "@/components/markdown-editor";
import { Segmented } from "@/components/ui/tabs";
import { CodeBlock } from "@/components/copy";
import { DeliveryBadge } from "@/components/status";
import { KindIcon } from "@/features/connections/kinds";
import { destinationsQuery } from "@/features/destinations/queries";
import { alertQuery } from "@/features/alerts/queries";
import { useConfig } from "@/features/system/config";
import type { Project } from "./queries";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { cn } from "@/lib/utils";

type Level = "info" | "warning" | "critical";
type Format = "markdown" | "text" | "html";

export function SendTestTab({ project }: { project: Project }) {
  const { apiUrl } = useConfig();
  const { data: dests } = useQuery(destinationsQuery(project.slug));
  const [level, setLevel] = useState<Level>("warning");
  const [subject, setSubject] = useState("Test alert from Raven");
  const [format, setFormat] = useState<Format>("markdown");
  const [message, setMessage] = useState("If you can read this, **delivery works**.");
  const [selected, setSelected] = useState<string[]>([]);
  const [alertId, setAlertId] = useState<string | null>(null);

  const send = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/projects/{project}/test", {
          params: { path: { project: project.slug } },
          body: { level, subject, message, format, destinations: selected.length ? selected : undefined },
        }),
      ),
    onSuccess: (r) => setAlertId(r.alertId),
    onError: (e) => toast.error(errorMessage(e)),
  });

  const body: Record<string, unknown> = { level, subject, message, format };
  if (selected.length) body.destinations = selected;
  const curl = `curl -X POST ${apiUrl}/v1/alerts \\
  -H "Authorization: Bearer $RAVEN_KEY" \\
  -H "Content-Type: application/json" \\
  -d '${JSON.stringify(body)}'`;

  return (
    <div className="grid gap-8 lg:grid-cols-[1fr_minmax(0,420px)]">
      <Section title="Send a test" description="Goes through the real pipeline, marked as a test.">
        <form
          className="space-y-4 surface rounded-xl p-5"
          onSubmit={(e) => {
            e.preventDefault();
            send.mutate();
          }}
        >
          <Field label="Level">
            <Segmented<Level>
              value={level}
              onChange={setLevel}
              options={[
                { value: "info", label: "Info" },
                { value: "warning", label: "Warning" },
                { value: "critical", label: "Critical" },
              ]}
            />
          </Field>
          <Field label="Subject">
            <Input value={subject} onChange={(e) => setSubject(e.target.value)} maxLength={300} />
          </Field>
          <Field
            label={
              <span className="flex items-center justify-between">
                Message
                <Segmented<Format>
                  value={format}
                  onChange={setFormat}
                  options={[
                    { value: "markdown", label: "Markdown" },
                    { value: "text", label: "Plain" },
                    { value: "html", label: "HTML" },
                  ]}
                />
              </span>
            }
            hint={format === "markdown" ? "Bold, italics, code, quotes and lists show up in every channel." : format === "html" ? "Rendered in email; converted to Markdown for chat apps." : undefined}
          >
            {format === "markdown" ? (
              <MarkdownEditor value={message} onChange={setMessage} rows={5} required />
            ) : (
              <Textarea value={message} onChange={(e) => setMessage(e.target.value)} rows={5} required className="font-mono text-[12.5px]" />
            )}
          </Field>
          <Field label="Send to" hint={selected.length ? undefined : "Nothing selected: normal routing (rules, then defaults)."}>
            <div className="flex flex-wrap gap-1.5">
              {dests?.map((d) => {
                const on = selected.includes(d.slug);
                return (
                  <button
                    type="button"
                    key={d.id}
                    onClick={() => setSelected(on ? selected.filter((s) => s !== d.slug) : [...selected, d.slug])}
                    className={cn(
                      "inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-xs transition-colors",
                      on ? "border-accent/40 bg-accent-soft text-accent" : "border-border text-fg-muted hover:border-border-strong hover:text-fg",
                    )}
                  >
                    <KindIcon kind={d.connectionKind} className="size-3.5" />
                    {d.name}
                  </button>
                );
              })}
              {dests && !dests.length && (
                <Link to="/projects/$slug" params={{ slug: project.slug }} search={{ tab: "destinations" }} className="text-[13px] text-accent hover:underline">
                  Add a destination first
                </Link>
              )}
            </div>
          </Field>
          <div className="flex justify-end">
            <Button type="submit" variant="primary" loading={send.isPending}>
              <Send /> Send test
            </Button>
          </div>
        </form>
        {alertId && <LiveResult alertId={alertId} />}
      </Section>
      <Section title="As a request" description="The same alert from your app.">
        <CodeBlock code={curl} />
      </Section>
    </div>
  );
}

function LiveResult({ alertId }: { alertId: string }) {
  const { data } = useQuery({ ...alertQuery(alertId), refetchInterval: (q) => (q.state.data?.deliveries.some((d) => d.status === "pending" || d.status === "sending") ? 1500 : false) });
  return (
    <div className="animate-slide-up surface overflow-hidden rounded-xl">
      {data?.deliveries.map((d) => (
        <div key={d.id} className="flex items-center gap-3 border-b border-border bg-surface px-4 py-2.5 last:border-0 transition-colors hover:bg-surface-2/40">
          <KindIcon kind={d.connectionKind} className="text-fg-muted" />
          <div className="min-w-0 flex-1">
            <div className="truncate text-[13px]">{d.destinationName}</div>
            {d.lastError && <div className="truncate text-xs text-danger">{d.lastError}</div>}
          </div>
          <DeliveryBadge status={d.status} />
        </div>
      )) ?? <div className="h-12 bg-surface" />}
    </div>
  );
}
