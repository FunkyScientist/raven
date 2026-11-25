import { useMemo, useState } from "react";
import type { Schemas } from "@/lib/api/client";

type Point = Schemas["SeriesPoint"];

// Validated (dark surface #171717): lightness band, CVD and normal-vision separation all pass.
const series = [
  { key: "critical", label: "Critical", color: "#e2456b" },
  { key: "warning", label: "Warning", color: "#c4870e" },
  { key: "info", label: "Info", color: "#4f8ff7" },
] as const;

const H = 160;
const GAP = 2;

function niceMax(v: number) {
  if (v <= 4) return 4;
  const p = 10 ** Math.floor(Math.log10(v));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
  return v;
}

export function VolumeChart({ points, unit }: { points: Point[]; unit: "hour" | "day" }) {
  const [hover, setHover] = useState<number | null>(null);
  const totals = points.map((p) => p.info + p.warning + p.critical);
  const max = niceMax(Math.max(0, ...totals));
  const ticks = [0, max / 2, max];
  const fmt = useMemo(
    () =>
      unit === "hour"
        ? (d: Date) => d.toLocaleTimeString(undefined, { hour: "numeric" })
        : (d: Date) => d.toLocaleDateString(undefined, { weekday: "short" }),
    [unit],
  );
  const h = hover !== null ? points[hover] : null;

  return (
    <div>
      <div className="mb-3 flex items-center gap-4 text-xs text-fg-muted">
        {[...series].reverse().map((s) => (
          <span key={s.key} className="flex items-center gap-1.5">
            <span className="size-2 rounded-[2px]" style={{ background: s.color }} />
            {s.label}
          </span>
        ))}
      </div>
      <div className="relative flex gap-3">
        <div className="flex h-[160px] flex-col justify-between py-0 text-right text-[10px] text-fg-subtle tabular">
          {[...ticks].reverse().map((t) => (
            <span key={t} className="-translate-y-1/2 first:translate-y-0 last:translate-y-0">
              {Math.round(t)}
            </span>
          ))}
        </div>
        <div className="relative flex-1">
          <div className="pointer-events-none absolute inset-x-0 top-0 h-[160px]">
            {ticks.map((t) => (
              <div key={t} className="absolute inset-x-0 border-t border-dashed border-border" style={{ bottom: (t / max) * H }} />
            ))}
          </div>
          <div className="relative flex h-[160px] items-end gap-[3px]" onMouseLeave={() => setHover(null)} role="img" aria-label={`Alerts per ${unit}`}>
            {points.map((p, i) => {
              const total = totals[i];
              const segs = series.filter((s) => p[s.key] > 0);
              return (
                <div key={p.at} className="group relative flex h-full flex-1 items-end" onMouseEnter={() => setHover(i)}>
                  <div className={`absolute inset-x-[-1.5px] inset-y-0 rounded-sm transition-colors ${hover === i ? "bg-fg/[0.05]" : ""}`} />
                  <div
                    className="relative flex w-full origin-bottom animate-grow-up flex-col-reverse transition-[height,opacity] duration-500 ease-[var(--ease-out-expo)]"
                    style={{ height: total ? Math.max((total / max) * H, 3) : 0, animationDelay: `${i * 18}ms`, opacity: hover !== null && hover !== i ? 0.55 : 1 }}
                  >
                    {[...segs].reverse().map((s, si) => {
                      const isTop = si === segs.length - 1;
                      return (
                        <div
                          key={s.key}
                          style={{
                            flexGrow: p[s.key],
                            background: s.color,
                            marginTop: isTop ? 0 : GAP,
                            borderRadius: isTop ? "3px 3px 0 0" : 0,
                            minHeight: 2,
                          }}
                        />
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
          <div className="mt-2 flex justify-between text-[10px] text-fg-subtle">
            {points.map((p, i) =>
              i % (unit === "hour" ? 6 : 1) === 0 || i === points.length - 1 ? (
                <span key={p.at}>{fmt(new Date(p.at))}</span>
              ) : null,
            )}
          </div>
          {h && hover !== null && (
            <div
              className="pointer-events-none absolute top-0 z-10 w-40 animate-fade-in rounded-lg border border-border-strong bg-surface-3/90 px-2.5 py-2 text-xs shadow-[var(--shadow-pop)] backdrop-blur-md transition-[left] duration-150 ease-out"
              style={{ left: `clamp(0px, calc(${((hover + 0.5) / points.length) * 100}% - 80px), calc(100% - 160px))` }}
            >
              <div className="mb-1.5 text-fg-muted">
                {unit === "hour"
                  ? new Date(h.at).toLocaleString(undefined, { weekday: "short", hour: "numeric", minute: "2-digit" })
                  : new Date(h.at).toLocaleDateString(undefined, { weekday: "long", month: "short", day: "numeric" })}
              </div>
              {series.map((s) => (
                <div key={s.key} className="flex items-center justify-between gap-3">
                  <span className="flex items-center gap-1.5 text-fg-muted">
                    <span className="size-2 rounded-[2px]" style={{ background: s.color }} />
                    {s.label}
                  </span>
                  <span className="text-fg tabular">{h[s.key]}</span>
                </div>
              ))}
              <div className="mt-1.5 flex justify-between border-t border-border pt-1.5">
                <span className="text-fg-muted">Total</span>
                <span className="font-medium text-fg tabular">{h.info + h.warning + h.critical}</span>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
