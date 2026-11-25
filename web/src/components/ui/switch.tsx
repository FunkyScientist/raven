import { Switch as SwitchPrimitive } from "radix-ui";
import { cn } from "@/lib/utils";

export function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "peer group inline-flex h-[18px] w-8 shrink-0 cursor-pointer items-center rounded-full border border-border-strong bg-surface-3 shadow-[inset_0_1px_2px_oklch(0_0_0/0.35)] transition-[background-color,border-color,box-shadow] duration-200 hover:border-fg-subtle/50 data-[state=checked]:border-accent data-[state=checked]:bg-accent data-[state=checked]:shadow-[0_0_12px_-2px_oklch(0.9_0.2_124/0.6)] disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      {...props}
    >
      {/* the thumb stretches while pressed, like a native switch */}
      <SwitchPrimitive.Thumb className="pointer-events-none block h-3.5 w-3.5 translate-x-[1px] rounded-full bg-fg shadow-[0_1px_3px_oklch(0_0_0/0.4)] transition-[transform,width] duration-300 ease-[var(--ease-spring)] group-active:w-[18px] data-[state=checked]:translate-x-[15px] data-[state=checked]:bg-accent-fg group-active:data-[state=checked]:translate-x-[11px]" />
    </SwitchPrimitive.Root>
  );
}
