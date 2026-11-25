import { Badge, type BadgeTone } from "@/components/ui/badge";
import { Tooltip } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

export type ConnStatus = "unknown" | "pending_link" | "healthy" | "degraded" | "disconnected" | "needs_action" | "disabled";

const connMeta: Record<ConnStatus, { label: string; dot: string; tone: BadgeTone; pulse?: boolean }> = {
  healthy: { label: "Healthy", dot: "bg-ok shadow-[0_0_6px_oklch(0.82_0.19_135/0.7)]", tone: "ok" },
  degraded: { label: "Degraded", dot: "bg-warn", tone: "warn", pulse: true },
  disconnected: { label: "Disconnected", dot: "bg-orange", tone: "orange", pulse: true },
  needs_action: { label: "Needs action", dot: "bg-danger shadow-[0_0_6px_oklch(0.68_0.2_25/0.8)]", tone: "danger", pulse: true },
  pending_link: { label: "Not linked", dot: "bg-fg-subtle", tone: "neutral", pulse: true },
  unknown: { label: "Checking", dot: "bg-fg-subtle", tone: "neutral", pulse: true },
  disabled: { label: "Off", dot: "bg-surface-3 ring-1 ring-fg-subtle", tone: "neutral" },
};

export function StatusDot({ status, className }: { status: string; className?: string }) {
  const m = connMeta[status as ConnStatus] ?? connMeta.unknown;
  return (
    <span className={cn("relative inline-flex size-2 shrink-0", className)}>
      {m.pulse && <span className={cn("absolute inset-0 animate-ping rounded-full opacity-40 [animation-duration:1.8s]", m.dot)} />}
      <span className={cn("relative inline-flex size-2 rounded-full", m.dot)} />
    </span>
  );
}

export function StatusBadge({ status, reason }: { status: string; reason?: string }) {
  const m = connMeta[status as ConnStatus] ?? connMeta.unknown;
  const b = (
    <Badge tone={m.tone}>
      <StatusDot status={status} className="size-1.5 [&>span]:size-1.5" />
      {m.label}
    </Badge>
  );
  return reason ? <Tooltip content={reason}>{b}</Tooltip> : b;
}

export function statusLabel(s: string) {
  return (connMeta[s as ConnStatus] ?? connMeta.unknown).label;
}

const levelMeta: Record<string, { label: string; tone: BadgeTone; bar: string }> = {
  info: { label: "Info", tone: "info", bar: "bg-info" },
  warning: { label: "Warning", tone: "warn", bar: "bg-warn" },
  critical: { label: "Critical", tone: "danger", bar: "bg-danger" },
};

export function LevelBadge({ level }: { level: string }) {
  const m = levelMeta[level] ?? levelMeta.info;
  return <Badge tone={m.tone}>{m.label}</Badge>;
}

export function LevelBar({ level, className }: { level: string; className?: string }) {
  return <span className={cn("block w-[3px] shrink-0 rounded-full", (levelMeta[level] ?? levelMeta.info).bar, className)} />;
}

const deliveryMeta: Record<string, { label: string; tone: BadgeTone }> = {
  pending: { label: "Queued", tone: "neutral" },
  sending: { label: "Sending", tone: "info" },
  held: { label: "Held", tone: "orange" },
  sent: { label: "Sent", tone: "ok" },
  failed: { label: "Failed", tone: "danger" },
  expired: { label: "Expired", tone: "neutral" },
  suppressed: { label: "In digest", tone: "neutral" },
  cancelled: { label: "Cancelled", tone: "neutral" },
};

export function DeliveryBadge({ status }: { status: string }) {
  const m = deliveryMeta[status] ?? { label: status, tone: "neutral" as BadgeTone };
  return <Badge tone={m.tone}>{m.label}</Badge>;
}
