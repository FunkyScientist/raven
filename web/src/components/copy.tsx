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
        "inline-flex items-center gap-1.5 rounded-md p-1.5 text-fg-subtle transition-[background-color,color,transform] hover:bg-surface-3 hover:text-fg active:scale-90",
        className,
      )}
      aria-label={done ? "Copied" : "Copy"}
    >
      {done ? <Check key="done" className="size-3.5 animate-pop text-accent" /> : <Copy key="copy" className="size-3.5" />}
      {label && <span className="text-xs">{done ? "Copied" : label}</span>}
    </button>
  );
}

export function CopyField({ value, className, mono = true }: { value: string; className?: string; mono?: boolean }) {
  return (
    <div className={cn("flex items-center gap-2 rounded-md border border-border bg-bg/70 py-1 pl-3 pr-1 shadow-[inset_0_1px_2px_oklch(0_0_0/0.25)]", className)}>
      <code className={cn("min-w-0 flex-1 truncate text-[13px] text-fg", mono && "font-mono text-[12.5px]")}>{value}</code>
      <CopyButton value={value} />
    </div>
  );
}

export function CodeBlock({ code, className }: { code: string; className?: string }) {
  return (
    <div className={cn("group relative rounded-lg border border-border bg-bg/70 shadow-[inset_0_1px_2px_oklch(0_0_0/0.25)]", className)}>
      <pre className="overflow-x-auto p-3.5 pr-10 font-mono text-[12px] leading-relaxed text-fg-muted">{code}</pre>
      <CopyButton value={code} className="absolute right-1.5 top-1.5 opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100" />
    </div>
  );
}
