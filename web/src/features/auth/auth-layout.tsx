import type { ReactNode } from "react";
import { Logo } from "@/components/logo";

export function AuthLayout({ title, subtitle, children, footer }: { title: string; subtitle?: ReactNode; children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="relative grid min-h-dvh place-items-center overflow-hidden px-4">
      <div
        aria-hidden
        className="pointer-events-none absolute -top-48 left-1/2 h-96 w-[48rem] -translate-x-1/2 rounded-full bg-accent/[0.07] blur-3xl"
      />
      <div className="relative w-full max-w-[360px] animate-slide-up">
        <div className="mb-8 flex flex-col items-center text-center">
          <Logo className="mb-5 size-9" />
          <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
          {subtitle && <p className="mt-1.5 text-[13px] text-fg-muted">{subtitle}</p>}
        </div>
        {children}
        {footer && <div className="mt-6 text-center text-xs text-fg-subtle">{footer}</div>}
      </div>
    </div>
  );
}
