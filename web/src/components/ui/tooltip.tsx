import * as React from "react";
import { Tooltip as T } from "radix-ui";

export const TooltipProvider = T.Provider;

export function Tooltip({
  content,
  children,
  side = "top",
}: {
  content: React.ReactNode;
  children: React.ReactNode;
  side?: "top" | "bottom" | "left" | "right";
}) {
  return (
    <T.Root delayDuration={250}>
      <T.Trigger asChild>{children}</T.Trigger>
      <T.Portal>
        <T.Content
          side={side}
          sideOffset={6}
          className="z-50 max-w-xs rounded-md border border-border-strong bg-surface-3/95 px-2 py-1 text-xs text-fg shadow-[var(--shadow-pop)] backdrop-blur-md data-[state=delayed-open]:animate-slide-up data-[state=instant-open]:animate-fade-in data-[state=closed]:animate-fade-out"
        >
          {content}
        </T.Content>
      </T.Portal>
    </T.Root>
  );
}
