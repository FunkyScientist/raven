import { useEffect, useRef, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Pipette, RotateCcw, TriangleAlert } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader, Section } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Badge } from "@/components/ui/badge";
import { Row } from "@/features/projects/settings";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { DEFAULT_ACCENT, appearanceQuery, applyAccent, isHex, presets, tooDark } from "@/lib/theme";
import { reduceMotion, sidebarCollapsed } from "@/lib/prefs";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/_app/settings/appearance")({
  component: Appearance,
});

function Appearance() {
  return (
    <Page>
      <PageHeader title="Appearance" description="Make Raven yours. The accent colour applies everywhere: the dashboard, the sign-in page and the public API docs." />
      <div className="space-y-12">
        <AccentSection />
        <LayoutSection />
      </div>
    </Page>
  );
}

function AccentSection() {
  const qc = useQueryClient();
  const { data } = useQuery(appearanceQuery);
  const saved = (data?.accentColor || DEFAULT_ACCENT).toLowerCase();
  const [current, setCurrent] = useState(saved);
  const [hex, setHex] = useState(saved);
  useEffect(() => {
    setCurrent(saved);
    setHex(saved);
  }, [saved]);

  const save = useMutation({
    mutationFn: (c: string) => unwrap(api.PUT("/appearance", { body: { accentColor: c === DEFAULT_ACCENT ? "" : c } })),
    onSuccess: (r) => qc.setQueryData(appearanceQuery.queryKey, r),
    onError: (e) => {
      toast.error(errorMessage(e));
      applyAccent(saved);
      setCurrent(saved);
      setHex(saved);
    },
  });

  // Custom colours save shortly after you stop dragging the picker.
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  function choose(c: string, now = true) {
    const v = c.toLowerCase();
    setCurrent(v);
    setHex(v);
    applyAccent(v); // preview immediately
    clearTimeout(timer.current);
    timer.current = setTimeout(() => v !== saved && save.mutate(v), now ? 0 : 500);
  }
  useEffect(() => () => clearTimeout(timer.current), []);

  const isPreset = presets.some((p) => p.hex === current);
  const dark = tooDark(current);

  return (
    <Section
      title="Accent colour"
      description="Used for buttons, highlights, links and focus rings."
      actions={
        current !== DEFAULT_ACCENT && (
          <Button variant="ghost" size="sm" onClick={() => choose(DEFAULT_ACCENT)}>
            <RotateCcw /> Reset to lime
          </Button>
        )
      }
    >
      <div className="surface rounded-xl p-5">
        <div role="radiogroup" aria-label="Accent colour" className="grid grid-cols-4 gap-3 sm:grid-cols-6">
          {presets.map((p) => {
            const on = p.hex === current;
            return (
              <button
                key={p.hex}
                role="radio"
                aria-checked={on}
                onClick={() => choose(p.hex)}
                className={cn(
                  "group flex flex-col items-center gap-2 rounded-lg border p-2.5 transition-colors",
                  on ? "border-border-strong bg-surface-2" : "border-transparent hover:bg-surface-2/60",
                )}
              >
                <span
                  className={cn(
                    "relative grid size-9 place-items-center rounded-full shadow-[inset_0_1px_0_oklch(1_0_0/0.35),inset_0_-2px_4px_oklch(0_0_0/0.15)] transition-transform duration-200 group-hover:scale-105",
                    on && "ring-2 ring-fg/80 ring-offset-2 ring-offset-surface-2",
                  )}
                  style={{ background: p.hex }}
                >
                  {on && <Check className="size-4 animate-pop" style={{ color: tooDark(p.hex) ? "white" : "oklch(0.2 0 0)" }} strokeWidth={2.5} />}
                </span>
                <span className={cn("text-xs transition-colors", on ? "text-fg" : "text-fg-muted group-hover:text-fg")}>{p.name}</span>
              </button>
            );
          })}
        </div>

        <div className="mt-5 flex flex-col gap-4 border-t border-border pt-5 sm:flex-row sm:items-center">
          <div className="flex items-center gap-3">
            <label
              className={cn(
                "relative grid size-9 shrink-0 cursor-pointer place-items-center overflow-hidden rounded-full border border-border-strong transition-transform hover:scale-105",
                !isPreset && "ring-2 ring-fg/80 ring-offset-2 ring-offset-surface",
              )}
              style={{ background: isPreset ? "conic-gradient(from 0deg, #f87171, #fbbf24, #a3e635, #34d399, #22d3ee, #818cf8, #e879f9, #f87171)" : current }}
              title="Pick any colour"
            >
              <Pipette className="size-4 text-white drop-shadow" />
              <input type="color" value={current} onChange={(e) => choose(e.target.value, false)} className="absolute inset-0 cursor-pointer opacity-0" aria-label="Custom colour" />
            </label>
            <div>
              <div className="flex items-center gap-2 text-[13px] font-medium">
                Custom {!isPreset && <Badge tone="accent">In use</Badge>}
              </div>
              <div className="text-xs text-fg-subtle">Pick any colour or paste a hex code.</div>
            </div>
          </div>
          <form
            className="flex items-center gap-2 sm:ml-auto"
            onSubmit={(e) => {
              e.preventDefault();
              const v = hex.startsWith("#") ? hex : `#${hex}`;
              if (isHex(v)) choose(v);
              else toast.error("Use a 6-digit hex code like #a3e635");
            }}
          >
            <Input value={hex} onChange={(e) => setHex(e.target.value.trim())} className="w-32 font-mono" maxLength={7} spellCheck={false} aria-label="Hex colour" placeholder="#a3e635" />
            <Button type="submit" disabled={hex === current}>
              Apply
            </Button>
          </form>
        </div>

        {dark && (
          <p className="mt-4 flex animate-slide-up items-start gap-2 rounded-md border border-warn/20 bg-warn/5 px-3 py-2 text-xs text-warn">
            <TriangleAlert className="mt-px size-3.5 shrink-0" />
            This colour is quite dark, so highlights and links may be hard to see on the dark background. A lighter shade usually works better.
          </p>
        )}

        <Preview />
      </div>
    </Section>
  );
}

/** A small sample of accented UI so changes are easy to judge. */
function Preview() {
  const [on, setOn] = useState(true);
  return (
    <div className="mt-5 rounded-lg border border-border bg-bg/50 p-4">
      <div className="mb-3 text-[11px] font-medium uppercase tracking-wider text-fg-subtle">Preview</div>
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="primary" size="sm" type="button">
          Primary action
        </Button>
        <Button size="sm" type="button">
          Secondary
        </Button>
        <Switch checked={on} onCheckedChange={setOn} aria-label="Sample toggle" />
        <Badge tone="accent">Default</Badge>
        <a className="text-[13px] text-accent hover:underline" href="#" onClick={(e) => e.preventDefault()}>
          A link
        </a>
        <span className="h-1.5 w-24 overflow-hidden rounded-full bg-surface-3">
          <span className="block h-full w-2/3 rounded-full bg-accent" />
        </span>
      </div>
    </div>
  );
}

function LayoutSection() {
  const collapsed = sidebarCollapsed.use();
  const reduced = reduceMotion.use();
  return (
    <Section title="Layout and motion" description="These are saved in this browser only.">
      <div className="surface divide-y divide-border overflow-hidden rounded-xl">
        <Row
          title="Compact sidebar"
          description={
            <>
              Show only icons in the sidebar. You can also press <kbd className="rounded border border-border-strong bg-surface-2 px-1 font-sans text-[11px]">[</kbd> anywhere.
            </>
          }
        >
          <Switch checked={collapsed} onCheckedChange={(v) => sidebarCollapsed.set(v)} aria-label="Compact sidebar" />
        </Row>
        <Row title="Reduce motion" description="Turn off page transitions and other animations. Raven also follows your system setting.">
          <Switch checked={reduced} onCheckedChange={(v) => reduceMotion.set(v)} aria-label="Reduce motion" />
        </Row>
      </div>
    </Section>
  );
}
