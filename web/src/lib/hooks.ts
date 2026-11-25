import { useEffect, useRef, useState, useSyncExternalStore } from "react";

/** Pointer position as CSS vars (--mx, --my) for the `spotlight` utility. */
export function spotlight(e: React.PointerEvent<HTMLElement>) {
  const el = e.currentTarget;
  const r = el.getBoundingClientRect();
  el.style.setProperty("--mx", `${e.clientX - r.left}px`);
  el.style.setProperty("--my", `${e.clientY - r.top}px`);
}

export const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
export const modKey = isMac ? "⌘" : "Ctrl";

const reduced = () => typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Eases a number toward its target so counters feel alive instead of snapping. */
export function useCountUp(target: number | undefined, ms = 700) {
  const [v, setV] = useState(target ?? 0);
  const from = useRef(target ?? 0);
  const first = useRef(true);
  useEffect(() => {
    if (target === undefined) return;
    // first value counts up from zero; later changes ease from the previous value
    const start = first.current ? 0 : from.current;
    first.current = false;
    if (reduced() || start === target) {
      from.current = target;
      setV(target);
      return;
    }
    let raf = 0;
    const t0 = performance.now();
    const tick = (t: number) => {
      const p = Math.min(1, (t - t0) / ms);
      const e = 1 - Math.pow(1 - p, 4);
      const n = start + (target - start) * e;
      from.current = n;
      setV(n);
      if (p < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [target, ms]);
  return v;
}

/**
 * Ids that appeared after the first render. Used to highlight rows that arrive live.
 * Returns a stable Set; ids stay "new" until the component unmounts.
 */
export function useArrivals(ids: string[] | undefined, resetKey?: string) {
  const seen = useRef<Set<string> | null>(null);
  const fresh = useRef(new Set<string>());
  const key = useRef(resetKey);
  if (key.current !== resetKey) {
    // a different list (e.g. new filters): nothing in it counts as "arrived"
    key.current = resetKey;
    seen.current = null;
    fresh.current = new Set();
  }
  if (ids) {
    if (!seen.current) seen.current = new Set(ids);
    else
      for (const id of ids)
        if (!seen.current.has(id)) {
          seen.current.add(id);
          fresh.current.add(id);
        }
  }
  return fresh.current;
}

/** Re-render every `ms` so relative times ("2 min ago") stay current. */
export function useNow(ms = 30_000) {
  const [, set] = useState(0);
  useEffect(() => {
    const t = setInterval(() => set((n) => n + 1), ms);
    return () => clearInterval(t);
  }, [ms]);
}

/** Tiny external store helper. */
export function createStore<T>(initial: T) {
  let value = initial;
  const subs = new Set<() => void>();
  return {
    get: () => value,
    set(v: T) {
      if (v === value) return;
      value = v;
      subs.forEach((s) => s());
    },
    use(): T {
      return useSyncExternalStore(
        (cb) => {
          subs.add(cb);
          return () => subs.delete(cb);
        },
        () => value,
      );
    },
  };
}
