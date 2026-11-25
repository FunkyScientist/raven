import { useEffect, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { cn } from "@/lib/utils";

export function Page({ children, className, wide }: { children: ReactNode; className?: string; wide?: boolean }) {
  return <div className={cn("mx-auto w-full px-5 py-8 md:px-10 md:py-10", wide ? "max-w-7xl" : "max-w-5xl", className)}>{children}</div>;
}

/** Sets the browser tab title while mounted. */
export function useDocTitle(title?: string) {
  useEffect(() => {
    if (!title) return;
    const prev = document.title;
    document.title = `${title} · Raven`;
    return () => {
      document.title = prev;
    };
  }, [title]);
}

export function PageHeader({
  title,
  description,
  actions,
  crumbs,
  docTitle,
}: {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  crumbs?: { label: string; to: string }[];
  /** Browser tab title. Defaults to `title` when it is a string. */
  docTitle?: string;
}) {
  useDocTitle(docTitle ?? (typeof title === "string" ? title : undefined));
  return (
    <div className="mb-8">
      {crumbs && (
        <div className="mb-3 flex items-center gap-1 text-[13px] text-fg-subtle">
          {crumbs.map((c) => (
            <span key={c.to} className="flex items-center gap-1">
              <Link to={c.to} className="rounded transition-colors hover:text-fg">
                {c.label}
              </Link>
              <ChevronRight className="size-3.5 opacity-60" />
            </span>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="min-w-0 space-y-1.5">
          <h1 className="text-2xl font-semibold leading-tight tracking-[-0.02em]">{title}</h1>
          {description && <p className="max-w-2xl text-[13px] text-fg-muted">{description}</p>}
        </div>
        {actions && <div className="flex items-center gap-2">{actions}</div>}
      </div>
    </div>
  );
}

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
  className,
}: {
  icon?: React.ComponentType<{ className?: string }>;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "relative flex animate-fade-in flex-col items-center justify-center overflow-hidden rounded-xl border border-dashed border-border-strong px-6 py-14 text-center",
        className,
      )}
    >
      {/* faint grid that fades out from the centre */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-[linear-gradient(oklch(1_0_0/0.035)_1px,transparent_1px),linear-gradient(90deg,oklch(1_0_0/0.035)_1px,transparent_1px)] bg-[size:24px_24px] [mask-image:radial-gradient(ellipse_at_center,black,transparent_70%)]"
      />
      {Icon && (
        <div className="relative mb-5">
          <div aria-hidden className="absolute inset-0 -z-10 scale-150 rounded-full bg-accent/10 blur-xl" />
          <div className="grid size-11 place-items-center rounded-xl border border-border-strong bg-gradient-to-b from-surface-3 to-surface-2 shadow-[inset_0_1px_0_oklch(1_0_0/0.08),0_4px_12px_-4px_oklch(0_0_0/0.5)]">
            <Icon className="size-5 text-fg-muted" />
          </div>
        </div>
      )}
      <h3 className="relative text-sm font-medium">{title}</h3>
      {description && <p className="relative mt-1.5 max-w-sm text-[13px] leading-relaxed text-fg-muted">{description}</p>}
      {action && <div className="relative mt-6">{action}</div>}
    </div>
  );
}

export function Section({ title, description, actions, children, className }: { title: ReactNode; description?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cn("min-w-0 space-y-4", className)}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="space-y-0.5">
          <h2 className="text-[15px] font-medium tracking-tight">{title}</h2>
          {description && <p className="max-w-2xl text-[13px] text-fg-muted">{description}</p>}
        </div>
        {actions && <div className="flex items-center gap-2">{actions}</div>}
      </div>
      {children}
    </section>
  );
}

/** Small key cap for shortcut hints. */
export function Kbd({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <kbd
      className={cn(
        "inline-flex h-[18px] min-w-[18px] items-center justify-center rounded border border-border-strong bg-surface-2 px-1 font-sans text-[10.5px] font-medium text-fg-subtle shadow-[inset_0_-1px_0_oklch(0_0_0/0.3)]",
        className,
      )}
    >
      {children}
    </kbd>
  );
}
