import { useEffect, type ReactNode } from "react";
import { Logo } from "@/components/logo";

export function AuthLayout({ title, subtitle, children, footer }: { title: string; subtitle?: ReactNode; children: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · Raven`;
  }, [title]);
  return (
    <div className="relative grid min-h-dvh place-items-center overflow-hidden px-4 py-10">
      {/* drifting aurora + fine grid, kept very faint */}
      <div aria-hidden className="pointer-events-none absolute inset-0">
        <div className="absolute left-1/2 top-[-18rem] h-[36rem] w-[60rem] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,oklch(0.9_0.2_124/0.12),transparent)] blur-2xl [animation:aurora_14s_ease-in-out_infinite_alternate]" />
        <div className="absolute bottom-[-20rem] right-[-10rem] h-[30rem] w-[40rem] rounded-full bg-[radial-gradient(closest-side,oklch(0.7_0.12_200/0.06),transparent)] blur-2xl [animation:aurora_18s_ease-in-out_infinite_alternate-reverse]" />
        <div className="absolute inset-0 bg-[linear-gradient(oklch(1_0_0/0.03)_1px,transparent_1px),linear-gradient(90deg,oklch(1_0_0/0.03)_1px,transparent_1px)] bg-[size:48px_48px] [mask-image:radial-gradient(ellipse_60%_50%_at_50%_35%,black,transparent)]" />
      </div>
      <div className="relative w-full max-w-[380px] animate-page-in">
        <div className="mb-7 flex flex-col items-center text-center">
          <div className="relative mb-6">
            <div aria-hidden className="absolute inset-0 scale-[2.2] rounded-full bg-accent/15 blur-2xl" />
            <Logo className="relative size-11 drop-shadow-[0_8px_24px_oklch(0_0_0/0.5)]" />
          </div>
          <h1 className="text-[22px] font-semibold tracking-[-0.02em]">{title}</h1>
          {subtitle && <p className="mt-1.5 text-[13px] text-fg-muted">{subtitle}</p>}
        </div>
        <div className="relative rounded-2xl border border-border-strong bg-surface/70 p-6 shadow-[var(--shadow-pop)] backdrop-blur-xl">
          <div aria-hidden className="pointer-events-none absolute inset-x-10 top-0 h-px bg-gradient-to-r from-transparent via-accent/40 to-transparent" />
          {children}
        </div>
        {footer && <div className="mt-6 text-center text-xs text-fg-subtle">{footer}</div>}
      </div>
    </div>
  );
}
