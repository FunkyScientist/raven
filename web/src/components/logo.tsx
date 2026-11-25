import { cn } from "@/lib/utils";

export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={cn("size-5", className)} aria-hidden>
      <rect width="32" height="32" rx="8" className="fill-surface-3" />
      <path d="M9 22.5 16 8l7 14.5-7-3.6-7 3.6Z" className="fill-accent" />
    </svg>
  );
}
