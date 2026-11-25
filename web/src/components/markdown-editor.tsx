import { useRef } from "react";
import { Bold, Code, Italic, Link2, List, ListOrdered, Quote, SquareCode, Strikethrough } from "lucide-react";
import { Tooltip } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

type Action =
  | { kind: "wrap"; before: string; after?: string; placeholder: string }
  | { kind: "line"; prefix: string | ((i: number) => string); placeholder: string }
  | { kind: "block"; placeholder: string };

const tools: { label: string; keys?: string; icon: typeof Bold; action: Action }[] = [
  { label: "Bold", keys: "Ctrl+B", icon: Bold, action: { kind: "wrap", before: "**", placeholder: "bold text" } },
  { label: "Italic", keys: "Ctrl+I", icon: Italic, action: { kind: "wrap", before: "*", placeholder: "italic text" } },
  { label: "Strikethrough", icon: Strikethrough, action: { kind: "wrap", before: "~~", placeholder: "struck text" } },
  { label: "Inline code", keys: "Ctrl+E", icon: Code, action: { kind: "wrap", before: "`", placeholder: "code" } },
  { label: "Code block", icon: SquareCode, action: { kind: "block", placeholder: "code" } },
  { label: "Quote", icon: Quote, action: { kind: "line", prefix: "> ", placeholder: "quote" } },
  { label: "Bulleted list", icon: List, action: { kind: "line", prefix: "- ", placeholder: "item" } },
  { label: "Numbered list", icon: ListOrdered, action: { kind: "line", prefix: (i) => `${i + 1}. `, placeholder: "item" } },
  { label: "Link", keys: "Ctrl+K", icon: Link2, action: { kind: "wrap", before: "[", after: "](https://)", placeholder: "link text" } },
];

/** Textarea with a small Markdown toolbar. Works on the current selection. */
export function MarkdownEditor({
  value,
  onChange,
  rows = 5,
  placeholder,
  required,
}: {
  value: string;
  onChange: (v: string) => void;
  rows?: number;
  placeholder?: string;
  required?: boolean;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);

  function apply(a: Action) {
    const el = ref.current;
    if (!el) return;
    const { selectionStart: s, selectionEnd: e } = el;
    const sel = value.slice(s, e);
    let next = value;
    let selStart = s;
    let selEnd = e;

    if (a.kind === "wrap") {
      const after = a.after ?? a.before;
      const text = sel || a.placeholder;
      // toggle off if already wrapped
      if (sel && value.slice(s - a.before.length, s) === a.before && value.slice(e, e + after.length) === after) {
        next = value.slice(0, s - a.before.length) + sel + value.slice(e + after.length);
        selStart = s - a.before.length;
        selEnd = selStart + sel.length;
      } else {
        next = value.slice(0, s) + a.before + text + after + value.slice(e);
        selStart = s + a.before.length;
        selEnd = selStart + text.length;
      }
    } else if (a.kind === "line") {
      const lineStart = value.lastIndexOf("\n", s - 1) + 1;
      const block = value.slice(lineStart, e) || a.placeholder;
      const lines = block.split("\n");
      const prefixed = lines.map((l, i) => (typeof a.prefix === "string" ? a.prefix : a.prefix(i)) + l).join("\n");
      next = value.slice(0, lineStart) + prefixed + value.slice(Math.max(e, lineStart));
      selStart = lineStart;
      selEnd = lineStart + prefixed.length;
    } else {
      const text = sel || a.placeholder;
      const lead = s > 0 && value[s - 1] !== "\n" ? "\n" : "";
      const insert = `${lead}\`\`\`\n${text}\n\`\`\`\n`;
      next = value.slice(0, s) + insert + value.slice(e);
      selStart = s + lead.length + 4;
      selEnd = selStart + text.length;
    }

    onChange(next);
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(selStart, selEnd);
    });
  }

  function onKeyDown(e: React.KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey)) return;
    const k = e.key.toLowerCase();
    const t = k === "b" ? tools[0] : k === "i" ? tools[1] : k === "e" ? tools[3] : k === "k" ? tools[8] : null;
    if (t) {
      e.preventDefault();
      apply(t.action);
    }
  }

  return (
    <div className="overflow-hidden rounded-md border border-border bg-surface transition-colors focus-within:border-accent/60 focus-within:ring-2 focus-within:ring-accent/15 hover:border-border-strong">
      <div className="flex flex-wrap items-center gap-0.5 border-b border-border px-1.5 py-1">
        {tools.map((t, i) => (
          <span key={t.label} className="contents">
            {(i === 4 || i === 5) && <span className="mx-1 h-4 w-px bg-border" />}
            <Tooltip content={t.keys ? `${t.label} · ${t.keys}` : t.label}>
              <button
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => apply(t.action)}
                className="grid size-7 place-items-center rounded text-fg-subtle transition-colors hover:bg-surface-3 hover:text-fg"
                aria-label={t.label}
              >
                <t.icon className="size-3.5" />
              </button>
            </Tooltip>
          </span>
        ))}
      </div>
      <textarea
        ref={ref}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={onKeyDown}
        rows={rows}
        placeholder={placeholder}
        required={required}
        className={cn("block w-full resize-y bg-transparent px-3 py-2 font-mono text-[12.5px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle")}
      />
    </div>
  );
}
