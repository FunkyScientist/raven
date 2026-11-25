import { Switch as SwitchPrimitive } from "radix-ui";
import { cn } from "@/lib/utils";

/**
 * Long pill switch with a stretched pill knob (the newer iOS look). The knob grows
 * a little while pressed and settles with a soft spring.
 *
 * Off: a light knob on a dark track. On: the knob takes the accent's text colour
 * (dark on light accents, white on dark ones) so it stays clearly visible.
 */
export function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "peer group/switch relative inline-flex h-[22px] w-12 shrink-0 cursor-pointer items-center rounded-full p-[3px] outline-offset-2",
        "bg-[oklch(0.3_0_0)] shadow-[inset_0_0_0_1px_oklch(1_0_0/0.06)] transition-[background-color,box-shadow] duration-300 ease-out",
        "hover:bg-[oklch(0.34_0_0)] data-[state=checked]:bg-accent data-[state=checked]:shadow-none data-[state=checked]:hover:bg-accent-hover",
        "disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          "pointer-events-none block h-4 w-[26px] rounded-full bg-[oklch(0.93_0_0)]",
          "shadow-[0_1px_3px_oklch(0_0_0/0.35)] data-[state=checked]:bg-accent-fg data-[state=checked]:shadow-[0_1px_2px_oklch(0_0_0/0.2)]",
          // soft spring for the slide; quicker ease for colour and the press
          "transition-[transform,width,scale,background-color] duration-[360ms,200ms,200ms,250ms] ease-[cubic-bezier(0.3,1.3,0.6,1),ease-out,ease-out,ease-out]",
          "translate-x-0 data-[state=checked]:translate-x-4",
          // pressed: the knob stretches toward the middle and swells slightly
          "group-active/switch:w-[30px] group-active/switch:scale-y-110 group-active/switch:data-[state=checked]:translate-x-3",
          "group-disabled/switch:group-active/switch:w-[26px] group-disabled/switch:group-active/switch:scale-y-100",
        )}
      />
    </SwitchPrimitive.Root>
  );
}
