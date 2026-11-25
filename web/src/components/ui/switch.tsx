import { Switch as SwitchPrimitive } from "radix-ui";
import { cn } from "@/lib/utils";

export function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "peer inline-flex h-[18px] w-8 shrink-0 cursor-pointer items-center rounded-full border border-border-strong bg-surface-3 shadow-[inset_0_1px_2px_oklch(0_0_0/0.3)] transition-[background-color,border-color] duration-200 ease-out hover:border-fg-subtle/40 data-[state=checked]:border-accent data-[state=checked]:bg-accent disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb className="pointer-events-none block size-3.5 translate-x-[1px] rounded-full bg-fg shadow-[0_1px_2px_oklch(0_0_0/0.35)] transition-[transform,background-color] duration-200 ease-[cubic-bezier(0.4,0,0.2,1)] data-[state=checked]:translate-x-[15px] data-[state=checked]:bg-accent-fg" />
    </SwitchPrimitive.Root>
  );
}
