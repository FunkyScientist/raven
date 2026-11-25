import * as React from "react";
import { DropdownMenu as M } from "radix-ui";
import { cn } from "@/lib/utils";

export const Dropdown = M.Root;
export const DropdownTrigger = M.Trigger;

export function DropdownContent({ className, align = "end", ...props }: React.ComponentProps<typeof M.Content>) {
  return (
    <M.Portal>
      <M.Content
        align={align}
        sideOffset={6}
        className={cn(
          "z-50 min-w-44 origin-[var(--radix-dropdown-menu-content-transform-origin)] rounded-lg border border-border-strong bg-surface-2/90 p-1 shadow-[var(--shadow-pop)] backdrop-blur-xl data-[state=open]:animate-slide-up data-[state=closed]:animate-fade-out",
          className,
        )}
        {...props}
      />
    </M.Portal>
  );
}

export function DropdownItem({
  className,
  destructive,
  ...props
}: React.ComponentProps<typeof M.Item> & { destructive?: boolean }) {
  return (
    <M.Item
      className={cn(
        "flex cursor-pointer select-none items-center gap-2 rounded-[6px] px-2 py-1.5 text-[13px] outline-none transition-colors duration-100 data-[highlighted]:bg-surface-3 data-[disabled]:opacity-50 [&_svg]:size-3.5",
        destructive ? "text-danger data-[highlighted]:bg-danger/10" : "text-fg [&_svg]:text-fg-subtle data-[highlighted]:[&_svg]:text-fg-muted",
        className,
      )}
      {...props}
    />
  );
}

export function DropdownSeparator() {
  return <M.Separator className="-mx-1 my-1 h-px bg-border" />;
}
