import * as React from "react";
import { cn } from "@/lib/utils";

/** Measures the selected child so an indicator can glide to it. */
export function useIndicator<K extends string>(active: K | undefined, deps: unknown[] = []) {
  const refs = React.useRef<Record<string, HTMLElement | null>>({});
  const [box, setBox] = React.useState<{ left: number; width: number; top: number; height: number } | null>(null);
  const [animate, setAnimate] = React.useState(false);

  const measure = React.useCallback(() => {
    const el = active ? refs.current[active] : null;
    setBox(el ? { left: el.offsetLeft, width: el.offsetWidth, top: el.offsetTop, height: el.offsetHeight } : null);
  }, [active]);

  React.useLayoutEffect(measure, [measure, ...deps]); // eslint-disable-line react-hooks/exhaustive-deps
  React.useEffect(() => {
    // first placement is instant; after that it slides
    const t = requestAnimationFrame(() => setAnimate(true));
    window.addEventListener("resize", measure);
    document.fonts?.ready.then(measure);
    return () => {
      cancelAnimationFrame(t);
      window.removeEventListener("resize", measure);
    };
  }, [measure]);

  const register = (key: string) => (el: HTMLElement | null) => {
    refs.current[key] = el;
  };
  return { box, animate, register };
}

/** Segmented control with a pill that glides to the selected option. */
export function Segmented<T extends string>({
  value,
  onChange,
  options,
  className,
}: {
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: React.ReactNode }[];
  className?: string;
}) {
  const { box, animate, register } = useIndicator(value, [options.length]);

  return (
    <div role="radiogroup" className={cn("relative inline-flex rounded-md border border-border bg-bg/60 p-0.5", className)}>
      {box && (
        <span
          aria-hidden
          className={cn(
            "absolute inset-y-0.5 rounded-[5px] border border-border-strong bg-surface-3 shadow-[inset_0_1px_0_oklch(1_0_0/0.06),0_1px_3px_oklch(0_0_0/0.4)]",
            animate && "transition-[left,width] duration-300 ease-[var(--ease-out-expo)]",
          )}
          style={{ left: box.left, width: box.width }}
        />
      )}
      {options.map((o) => (
        <button
          key={o.value}
          ref={register(o.value)}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={cn(
            "relative h-7 rounded-[5px] px-2.5 text-xs font-medium transition-colors duration-200",
            value === o.value ? "text-fg" : "text-fg-muted hover:text-fg",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
