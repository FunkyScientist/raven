import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "@/lib/utils";

export function CopyButton({ value, className, label }: { value: string; className?: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      onClick={async () => {
        await navigator.clipboard.writeText(value);
        setDone(true);
        setTimeout(() => setDone(false), 1400);
      }}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md p-1.5 text-fg-subtle transition-colors hover:bg-surface-3 hover:text-fg",
        className,
      )}
      aria-label="Copy"
    >
      {done ? <Check className="size-3.5 text-accent" /> : <Copy className="size-3.5" />}
      {label && <span className="text-xs">{done ? "Copied" : label}</span>}
    </button>
  );
}

export function CopyField({ value, className, mono = true }: { value: string; className?: string; mono?: boolean }) {
  return (
    <div className={cn("flex items-center gap-2 rounded-md border border-border bg-bg py-1 pl-3 pr-1", className)}>
      <code className={cn("min-w-0 flex-1 truncate text-[13px] text-fg", mono && "font-mono text-[12.5px]")}>{value}</code>
      <CopyButton value={value} />
    </div>
  );
}

export function CodeBlock({ code, className }: { code: string; className?: string }) {
  return (
    <div className={cn("group relative rounded-md border border-border bg-bg", className)}>
      <pre className="overflow-x-auto p-3.5 pr-10 font-mono text-[12px] leading-relaxed text-fg-muted">{code}</pre>
      <CopyButton value={code} className="absolute right-1.5 top-1.5 opacity-0 transition-opacity group-hover:opacity-100" />
    </div>
  );
}
