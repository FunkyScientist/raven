import { Mail } from "lucide-react";
import { cn } from "@/lib/utils";

export type Kind = "smtp" | "graph" | "discord" | "whatsapp";

export const kinds: { kind: Kind; label: string; description: string }[] = [
  { kind: "whatsapp", label: "WhatsApp", description: "Link a number and post to groups or chats" },
  { kind: "discord", label: "Discord", description: "Post to a channel with a webhook" },
  { kind: "graph", label: "Microsoft 365", description: "Send email through Microsoft Graph" },
  { kind: "smtp", label: "SMTP", description: "Send email through Gmail or any SMTP server" },
];

export function kindLabel(k: string) {
  return kinds.find((x) => x.kind === k)?.label ?? k;
}

export function KindIcon({ kind, className }: { kind: string; className?: string }) {
  const c = cn("size-4 shrink-0", className);
  switch (kind) {
    case "discord":
      return (
        <svg viewBox="0 0 24 24" className={c} fill="currentColor" aria-hidden>
          <path d="M19.6 5.3A16.6 16.6 0 0 0 15.5 4l-.5 1a15.4 15.4 0 0 0-6 0L8.5 4a16.5 16.5 0 0 0-4.1 1.3C1.8 9.2 1.1 13 1.5 16.7a16.7 16.7 0 0 0 5 2.5l1.1-1.7c-.6-.2-1.2-.5-1.7-.9l.4-.3a11.9 11.9 0 0 0 11.4 0l.4.3c-.5.4-1.1.7-1.7.9l1.1 1.7a16.6 16.6 0 0 0 5-2.5c.5-4.3-.8-8.1-3-11.4ZM8.7 14.4c-1 0-1.8-.9-1.8-2s.8-2 1.8-2 1.8.9 1.8 2-.8 2-1.8 2Zm6.6 0c-1 0-1.8-.9-1.8-2s.8-2 1.8-2 1.8.9 1.8 2-.8 2-1.8 2Z" />
        </svg>
      );
    case "whatsapp":
      return (
        <svg viewBox="0 0 24 24" className={c} fill="currentColor" aria-hidden>
          <path d="M12 2a10 10 0 0 0-8.6 15.1L2 22l5-1.3A10 10 0 1 0 12 2Zm0 18.2a8.2 8.2 0 0 1-4.2-1.2l-.3-.2-3 .8.8-2.9-.2-.3A8.2 8.2 0 1 1 12 20.2Zm4.5-6.1c-.2-.1-1.5-.7-1.7-.8-.2-.1-.4-.1-.6.1l-.8 1c-.1.2-.3.2-.5.1a6.7 6.7 0 0 1-3.3-2.9c-.3-.4.2-.4.7-1.3.1-.2 0-.3 0-.4l-.8-1.8c-.2-.5-.4-.4-.6-.4h-.5a1 1 0 0 0-.7.3 3 3 0 0 0-.9 2.2 5.2 5.2 0 0 0 1.1 2.7 11.8 11.8 0 0 0 4.5 4c1.7.7 2.3.8 3.2.6.5-.1 1.5-.6 1.7-1.2.2-.6.2-1.1.2-1.2-.1-.1-.3-.2-.5-.3Z" />
        </svg>
      );
    case "graph":
      return (
        <svg viewBox="0 0 24 24" className={c} aria-hidden>
          <rect x="3" y="3" width="8.5" height="8.5" fill="currentColor" opacity="0.95" />
          <rect x="12.5" y="3" width="8.5" height="8.5" fill="currentColor" opacity="0.7" />
          <rect x="3" y="12.5" width="8.5" height="8.5" fill="currentColor" opacity="0.7" />
          <rect x="12.5" y="12.5" width="8.5" height="8.5" fill="currentColor" opacity="0.45" />
        </svg>
      );
    default:
      return <Mail className={c} />;
  }
}

const tint: Record<string, string> = {
  whatsapp: "text-whatsapp border-whatsapp/25 from-whatsapp/15 to-whatsapp/[0.03]",
  discord: "text-discord border-discord/25 from-discord/15 to-discord/[0.03]",
  graph: "text-graph border-graph/25 from-graph/15 to-graph/[0.03]",
  smtp: "text-fg-muted border-border-strong from-surface-3 to-surface-2",
};

/** Icon in a softly tinted tile using the platform's colour. */
export function KindTile({ kind, className }: { kind: string; className?: string }) {
  return (
    <div
      className={cn(
        "grid size-9 shrink-0 place-items-center rounded-lg border bg-gradient-to-b shadow-[inset_0_1px_0_oklch(1_0_0/0.06)]",
        tint[kind] ?? tint.smtp,
        className,
      )}
    >
      <KindIcon kind={kind} />
    </div>
  );
}
