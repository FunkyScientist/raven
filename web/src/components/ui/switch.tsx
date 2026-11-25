import { useState } from "react";
import { Switch as SwitchPrimitive } from "radix-ui";
import { cn } from "@/lib/utils";

/**
 * Long pill switch with a stretched pill knob (the newer iOS look).
 *
 * Toggling plays a short keyframe: the knob stretches as it travels and settles back
 * into shape at the far end, while the track colour fades in step. The animation only
 * runs after the user flips it, never on first render.
 *
 * Off: a light knob on a dark track. On: the knob takes the accent's text colour
 * (dark on light accents, white on dark ones) so it stays clearly visible.
 */
export function Switch({ className, onCheckedChange, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  const [moved, setMoved] = useState(false);
  return (
    <SwitchPrimitive.Root
      onCheckedChange={(v) => {
        setMoved(true);
        onCheckedChange?.(v);
      }}
      className={cn(
        "peer group/switch relative inline-flex h-[22px] w-12 shrink-0 cursor-pointer items-center rounded-full p-[3px] outline-offset-2",
        "bg-[oklch(0.3_0_0)] shadow-[inset_0_0_0_1px_oklch(1_0_0/0.06)] transition-[background-color,box-shadow] duration-[400ms] ease-[cubic-bezier(0.4,0,0.2,1)]",
        "hover:bg-[oklch(0.34_0_0)] data-[state=checked]:bg-accent data-[state=checked]:shadow-none data-[state=checked]:hover:bg-accent-hover",
        "disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          "pointer-events-none block h-4 w-[26px] rounded-full bg-[oklch(0.93_0_0)] will-change-[translate,width]",
          "shadow-[0_1px_3px_oklch(0_0_0/0.35)] data-[state=checked]:bg-accent-fg data-[state=checked]:shadow-[0_1px_2px_oklch(0_0_0/0.2)]",
          // Tailwind v4 moves things with the `translate` property, so that's what we transition
          "transition-[translate,width,scale,background-color] duration-[420ms,240ms,240ms,400ms] ease-[cubic-bezier(0.22,1,0.36,1),cubic-bezier(0.22,1,0.36,1),ease-out,cubic-bezier(0.4,0,0.2,1)]",
          "translate-x-0 data-[state=checked]:translate-x-4",
          // flip: stretch through the middle of the slide
          moved && "data-[state=checked]:animate-[knob-on_460ms_linear] data-[state=unchecked]:animate-[knob-off_460ms_linear]",
          // pressed: the knob stretches toward the middle and swells slightly
          "group-active/switch:w-[30px] group-active/switch:scale-y-110 group-active/switch:data-[state=checked]:translate-x-3",
          "group-disabled/switch:group-active/switch:w-[26px] group-disabled/switch:group-active/switch:scale-y-100",
        )}
      />
    </SwitchPrimitive.Root>
  );
}
