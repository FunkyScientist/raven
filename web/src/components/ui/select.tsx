import * as React from "react";
import { Select as S } from "radix-ui";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "@/lib/utils";

export type Option = { value: string; label: React.ReactNode };

export function Select({
  value,
  onValueChange,
  options,
  placeholder,
  className,
  disabled,
}: {
  value?: string;
  onValueChange: (v: string) => void;
  options: Option[];
  placeholder?: string;
  className?: string;
  disabled?: boolean;
}) {
  return (
    <S.Root value={value} onValueChange={onValueChange} disabled={disabled}>
      <S.Trigger
        className={cn(
          "group inline-flex h-9 w-full items-center justify-between gap-2 rounded-md border border-border bg-surface px-3 text-[13px] text-fg shadow-[inset_0_1px_0_oklch(1_0_0/0.03)] outline-none transition-[border-color,box-shadow,background-color] hover:border-border-strong focus-visible:border-accent/60 focus-visible:ring-[3px] focus-visible:ring-accent/15 data-[state=open]:border-border-strong data-[state=open]:bg-surface-2 data-[placeholder]:text-fg-subtle disabled:opacity-50",
          className,
        )}
      >
        <span className="truncate">
          <S.Value placeholder={placeholder} />
        </span>
        <S.Icon>
          <ChevronDown className="size-3.5 text-fg-subtle transition-transform duration-200 group-data-[state=open]:rotate-180" />
        </S.Icon>
      </S.Trigger>
      <S.Portal>
        <S.Content
          position="popper"
          sideOffset={4}
          className="z-50 max-h-72 min-w-[var(--radix-select-trigger-width)] origin-[var(--radix-select-content-transform-origin)] overflow-hidden rounded-lg border border-border-strong bg-surface-2/90 shadow-[var(--shadow-pop)] backdrop-blur-xl data-[state=open]:animate-slide-up data-[state=closed]:animate-fade-out"
        >
          <S.Viewport className="p-1">
            {options.map((o) => (
              <S.Item
                key={o.value}
                value={o.value}
                className="relative flex cursor-pointer select-none items-center rounded-[6px] py-1.5 pl-2 pr-7 text-[13px] outline-none transition-colors duration-100 data-[highlighted]:bg-surface-3"
              >
                <S.ItemText>{o.label}</S.ItemText>
                <S.ItemIndicator className="absolute right-2 animate-pop">
                  <Check className="size-3.5 text-accent" />
                </S.ItemIndicator>
              </S.Item>
            ))}
          </S.Viewport>
        </S.Content>
      </S.Portal>
    </S.Root>
  );
}
