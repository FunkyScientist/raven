import * as React from "react";
import { Dialog as D } from "radix-ui";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";

export const Dialog = D.Root;
export const DialogTrigger = D.Trigger;
export const DialogClose = D.Close;

type ContentProps = Omit<React.ComponentProps<typeof D.Content>, "title"> & {
  title: React.ReactNode;
  description?: React.ReactNode;
  /** Small icon shown beside the title, e.g. a warning for destructive actions. */
  icon?: React.ReactNode;
};

export const overlayClass =
  "fixed inset-0 z-50 bg-black/55 backdrop-blur-[4px] data-[state=open]:animate-fade-in data-[state=closed]:animate-fade-out";

const close =
  "grid size-7 shrink-0 place-items-center rounded-md text-fg-subtle transition-[background-color,color,transform] hover:bg-surface-2 hover:text-fg active:scale-90";

/**
 * Centered dialog on larger screens; a bottom sheet on phones, where it's easier to reach.
 */
export function DialogContent({ className, children, title, description, icon, ...props }: ContentProps) {
  return (
    <D.Portal>
      <D.Overlay className={overlayClass} />
      <D.Content
        className={cn(
          "fixed z-50 flex flex-col overflow-hidden border border-border-strong bg-surface shadow-[var(--shadow-pop)] outline-none",
          // phone: bottom sheet
          "inset-x-0 bottom-0 max-h-[90dvh] rounded-t-2xl pb-[env(safe-area-inset-bottom)] data-[state=open]:animate-sheet-up data-[state=closed]:animate-sheet-down",
          // tablet and up: centered card
          "sm:inset-x-auto sm:bottom-auto sm:left-1/2 sm:top-[12vh] sm:max-h-[80vh] sm:w-[calc(100%-2rem)] sm:max-w-md sm:-translate-x-1/2 sm:rounded-xl sm:pb-0 sm:data-[state=open]:animate-slide-up sm:data-[state=closed]:animate-slide-down-out",
          className,
        )}
        {...props}
      >
        {/* grab handle on phones */}
        <div aria-hidden className="mx-auto mt-2 h-1 w-9 shrink-0 rounded-full bg-border-strong sm:hidden" />
        {/* hairline of light along the top edge */}
        <div aria-hidden className="pointer-events-none absolute inset-x-8 top-0 h-px bg-gradient-to-r from-transparent via-white/15 to-transparent" />
        <div className="flex shrink-0 items-start gap-3 px-5 pt-4 sm:pt-5">
          {icon && <div className="mt-0.5 shrink-0">{icon}</div>}
          <div className="min-w-0 flex-1 space-y-1">
            <D.Title className="text-[15px] font-semibold tracking-tight">{title}</D.Title>
            {description ? (
              <D.Description className="text-[13px] leading-relaxed text-fg-muted">{description}</D.Description>
            ) : (
              <D.Description className="sr-only">Dialog</D.Description>
            )}
          </div>
          <D.Close className={cn(close, "-mr-1.5 -mt-1")} aria-label="Close">
            <X className="size-4" />
          </D.Close>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 pb-5 pt-4">{children}</div>
      </D.Content>
    </D.Portal>
  );
}

/** Action row. Sits on a slightly darker band and stacks full-width on phones. */
export function DialogFooter({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        "-mx-5 -mb-5 mt-5 flex flex-col-reverse gap-2 border-t border-border bg-bg/40 px-5 py-3.5 sm:flex-row sm:justify-end [&>button]:w-full sm:[&>button]:w-auto",
        className,
      )}
      {...props}
    />
  );
}

/** Right-side drawer built on Dialog (full screen on phones). */
export function SheetContent({ className, children, title, description, ...props }: ContentProps) {
  return (
    <D.Portal>
      <D.Overlay className={overlayClass} />
      <D.Content
        className={cn(
          "fixed inset-y-0 right-0 z-50 flex w-full max-w-xl flex-col border-l border-border-strong bg-surface shadow-[-24px_0_64px_-16px_oklch(0_0_0/0.6)] outline-none data-[state=open]:animate-slide-in data-[state=closed]:animate-slide-out sm:inset-y-2 sm:right-2 sm:rounded-xl sm:border",
          className,
        )}
        {...props}
      >
        <div className="flex items-start justify-between gap-4 border-b border-border px-5 py-4">
          <div className="min-w-0 space-y-1">
            <D.Title className="truncate text-[15px] font-semibold tracking-tight">{title}</D.Title>
            {description ? (
              <D.Description className="text-[13px] text-fg-muted">{description}</D.Description>
            ) : (
              <D.Description className="sr-only">Details</D.Description>
            )}
          </div>
          <D.Close className={close} aria-label="Close">
            <X className="size-4" />
          </D.Close>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-5">{children}</div>
      </D.Content>
    </D.Portal>
  );
}
