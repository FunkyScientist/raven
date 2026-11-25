import * as React from "react";
import { Slot } from "radix-ui";
import { cva, type VariantProps } from "class-variance-authority";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
  "relative inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-[13px] font-medium transition-[background-color,color,border-color,box-shadow,transform,opacity] duration-150 ease-out disabled:pointer-events-none disabled:opacity-50 active:scale-[0.97] [&_svg]:size-4 [&_svg]:shrink-0 select-none",
  {
    variants: {
      variant: {
        primary:
          "bg-accent text-accent-fg bg-[linear-gradient(to_bottom,oklch(1_0_0/0.16),transparent)] shadow-[inset_0_1px_0_oklch(1_0_0/0.35),inset_0_-1px_0_oklch(0_0_0/0.12),0_0_0_1px_color-mix(in_oklab,var(--color-accent-ring)_50%,transparent),0_2px_14px_-3px_color-mix(in_oklab,var(--color-accent)_45%,transparent)] hover:bg-accent-hover hover:shadow-[inset_0_1px_0_oklch(1_0_0/0.4),inset_0_-1px_0_oklch(0_0_0/0.12),0_0_0_1px_color-mix(in_oklab,var(--color-accent-ring)_55%,transparent),0_4px_22px_-4px_color-mix(in_oklab,var(--color-accent)_60%,transparent)]",
        secondary:
          "bg-surface-2 text-fg border border-border-strong shadow-[inset_0_1px_0_oklch(1_0_0/0.05),0_1px_2px_oklch(0_0_0/0.3)] hover:bg-surface-3",
        ghost: "text-fg-muted hover:text-fg hover:bg-surface-2",
        outline: "border border-border-strong text-fg hover:bg-surface-2",
        danger: "bg-danger/10 text-danger border border-danger/25 hover:bg-danger/20 hover:border-danger/40",
      },
      size: {
        sm: "h-7 px-2.5 text-xs [&_svg]:size-3.5",
        md: "h-8 px-3",
        lg: "h-10 px-4 text-sm",
        icon: "size-8",
        "icon-sm": "size-7",
      },
    },
    defaultVariants: { variant: "secondary", size: "md" },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
  loading?: boolean;
}

export function Button({ className, variant, size, asChild, loading, children, disabled, ...props }: ButtonProps) {
  const Comp = asChild ? Slot.Root : "button";
  return (
    <Comp className={cn(buttonVariants({ variant, size }), className)} disabled={disabled || loading} aria-busy={loading || undefined} {...props}>
      {asChild ? (
        children
      ) : (
        <>
          {loading && (
            <span className="absolute inset-0 grid place-items-center">
              <Loader2 className="animate-spin" />
            </span>
          )}
          {/* keep the label in place while loading so the button never changes width */}
          <span className={cn("inline-flex items-center justify-center gap-[inherit]", loading && "invisible")}>{children}</span>
        </>
      )}
    </Comp>
  );
}

export { buttonVariants };
