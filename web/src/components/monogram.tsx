import { cn } from "@/lib/utils";

/** Colourful initials so projects are easy to tell apart at a glance. */
export function Monogram({ name, className }: { name: string; className?: string }) {
  let h = 0;
  for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) % 360;
  const initials = name
    .split(/[\s_-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0])
    .join("")
    .toUpperCase();
  return (
    <div
      className={cn("grid size-9 shrink-0 place-items-center rounded-lg text-[12px] font-semibold tracking-tight shadow-[inset_0_1px_0_oklch(1_0_0/0.12)]", className)}
      style={{
        background: `linear-gradient(to bottom, oklch(0.42 0.11 ${h}), oklch(0.32 0.09 ${h}))`,
        color: `oklch(0.93 0.06 ${h})`,
        border: `1px solid oklch(0.55 0.12 ${h} / 0.35)`,
      }}
    >
      {initials || "·"}
    </div>
  );
}
