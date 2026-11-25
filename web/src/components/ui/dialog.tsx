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
};

const overlay = "fixed inset-0 z-50 bg-black/60 backdrop-blur-[3px] data-[state=open]:animate-fade-in";

const close =
  "grid size-7 place-items-center rounded-md text-fg-subtle transition-[background-color,color,transform] hover:bg-surface-2 hover:text-fg active:scale-90";

export function DialogContent({ className, children, title, description, ...props }: ContentProps) {
  return (
    <D.Portal>
      <D.Overlay className={overlay} />
      <D.Content
        className={cn(
          "fixed left-1/2 top-[12vh] z-50 max-h-[80vh] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 overflow-y-auto rounded-xl border border-border-strong bg-surface shadow-[var(--shadow-pop)] outline-none data-[state=open]:animate-slide-up",
          className,
        )}
        {...props}
      >
        {/* hairline of light along the top edge */}
        <div aria-hidden className="pointer-events-none absolute inset-x-8 top-0 h-px bg-gradient-to-r from-transparent via-white/15 to-transparent" />
        <div className="flex items-start justify-between gap-4 px-5 pt-5">
          <div className="space-y-1">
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
        <div className="px-5 pb-5 pt-4">{children}</div>
      </D.Content>
    </D.Portal>
  );
}

export function DialogFooter({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn("mt-5 flex justify-end gap-2", className)} {...props} />;
}

/** Right-side drawer built on Dialog. */
export function SheetContent({ className, children, title, description, ...props }: ContentProps) {
  return (
    <D.Portal>
      <D.Overlay className={overlay} />
      <D.Content
        className={cn(
          "fixed inset-y-0 right-0 z-50 flex w-full max-w-xl flex-col border-l border-border-strong bg-surface shadow-[-24px_0_64px_-16px_oklch(0_0_0/0.6)] outline-none data-[state=open]:animate-slide-in sm:inset-y-2 sm:right-2 sm:rounded-xl sm:border",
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
