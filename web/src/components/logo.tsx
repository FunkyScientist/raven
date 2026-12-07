import { useId } from "react";
import { cn } from "@/lib/utils";

// The mark alone by default; `boxed` puts it on the dark tile, for larger spots like sign-in.
export function Logo({ className, boxed = false }: { className?: string; boxed?: boolean }) {
  const id = useId();
  return (
    <svg viewBox={boxed ? "0 0 32 32" : "4 4 24 24"} className={cn("size-5", className)} aria-hidden>
      <defs>
        <linearGradient id={`${id}-bg`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="oklch(0.29 0 0)" />
          <stop offset="1" stopColor="oklch(0.2 0 0)" />
        </linearGradient>
        <linearGradient id={`${id}-mark`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" style={{ stopColor: "color-mix(in oklab, var(--color-accent) 85%, white)" }} />
          <stop offset="1" style={{ stopColor: "var(--color-accent)" }} />
        </linearGradient>
      </defs>
      {boxed && (
        <>
          <rect width="32" height="32" rx="8" fill={`url(#${id}-bg)`} />
          <rect x="0.5" y="0.5" width="31" height="31" rx="7.5" fill="none" stroke="white" strokeOpacity="0.08" />
        </>
      )}
      <path d="M14.88,9.78v3c0,.14-.05,.28-.14,.38l-4.81,5.54c-.11,.13-.27,.2-.44,.2h-1.77c-.32,0-.59-.26-.59-.58v-2.07c0-.14,.05-.27,.14-.37l.57-.65c.11-.12,.26-.2,.43-.2h2.16c.32,0,.58-.26,.58-.58v-4.66c0-.31,.25-.57,.57-.57h2.74c.31,0,.57,.25,.57,.57ZM19.26,9.41l-7.44,8.56c-.32,.37-.06,.94,.43,.94h3.63c.16,0,.32-.07,.43-.2l7.44-8.56c.32-.37,.06-.94-.43-.94h-3.63c-.16,0-.32,.07-.43,.2ZM18.73,17.37l-1.8,2.07c-.21,.24-.18,.6,.06,.8l2.77,2.41c.1,.09,.24,.14,.37,.14h4.18c.53,0,.77-.65,.37-1l-5.15-4.48c-.24-.21-.6-.18-.8,.06Z" fill={`url(#${id}-mark)`} />
    </svg>
  );
}
