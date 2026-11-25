import { useEffect, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Send } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader, Section } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { DestinationsTab } from "@/features/destinations/destinations-tab";
import { Row } from "@/features/projects/settings";
import { projectQuery } from "@/features/projects/queries";
import { api, errorMessage, unwrap } from "@/lib/api/client";

export const Route = createFileRoute("/_app/settings/system")({
  component: System,
});

const settingsQuery = { queryKey: ["system", "settings"], queryFn: () => unwrap(api.GET("/system/settings")) };

function System() {
  const { data: settings } = useQuery(settingsQuery);
  const { data: project } = useQuery({ ...projectQuery(settings?.systemProject ?? ""), enabled: !!settings });
  const test = useMutation({
    mutationFn: () => unwrap(api.POST("/system/test")),
    onSuccess: (r) => toast.success(`Test sent to ${r.deliveries?.length ?? 0} destination${r.deliveries?.length === 1 ? "" : "s"}`),
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <Page>
      <PageHeader
        title="System"
        description="How Raven keeps an eye on itself."
        actions={
          <Button onClick={() => test.mutate()} loading={test.isPending}>
            <Send /> Send test alert
          </Button>
        }
      />
      <div className="space-y-12">
        {project ? <DestinationsTab project={project} /> : <Skeleton className="h-40" />}
        {settings && <SettingsForm initial={settings} />}
      </div>
    </Page>
  );
}

type Settings = { attachmentRetentionDays: number; heartbeatUrl: string; systemProject: string };

function SettingsForm({ initial }: { initial: Settings }) {
  const qc = useQueryClient();
  const [heartbeat, setHeartbeat] = useState(initial.heartbeatUrl);
  const [days, setDays] = useState(initial.attachmentRetentionDays);
  useEffect(() => {
    setHeartbeat(initial.heartbeatUrl);
    setDays(initial.attachmentRetentionDays);
  }, [initial]);
  const dirty = heartbeat !== initial.heartbeatUrl || days !== initial.attachmentRetentionDays;
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT("/system/settings", { body: { heartbeatUrl: heartbeat.trim(), attachmentRetentionDays: days, systemProject: initial.systemProject } })),
    onSuccess: (s) => {
      qc.setQueryData(settingsQuery.queryKey, s);
      toast.success("Saved");
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <Section
      title="Monitoring and storage"
      actions={
        dirty && (
          <Button variant="primary" size="sm" onClick={() => save.mutate()} loading={save.isPending}>
            Save
          </Button>
        )
      }
    >
      <div className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-surface">
        <Row
          title="Heartbeat URL"
          description="Raven pings this every minute. Point it at a dead-man switch (Healthchecks, Uptime Kuma push monitor…) so you hear about it if the whole server goes down."
        >
          <Input value={heartbeat} onChange={(e) => setHeartbeat(e.target.value)} placeholder="https://hc-ping.com/…" className="w-full font-mono text-[12.5px] sm:w-72" />
        </Row>
        <Row title="Keep attachments for" description="Files are deleted after this; the alert keeps a note that they were attached.">
          <div className="flex items-center gap-2">
            <Input type="number" className="w-20 text-right tabular" min={1} max={365} value={days} onChange={(e) => setDays(Number(e.target.value))} />
            <span className="text-[13px] text-fg-muted">days</span>
          </div>
        </Row>
      </div>
    </Section>
  );
}
