import { cn } from "@/lib/utils";

export function Skeleton({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        "animate-shimmer rounded-md bg-surface-2 bg-[linear-gradient(90deg,transparent_25%,oklch(1_0_0/0.05)_50%,transparent_75%)] bg-[length:200%_100%]",
        className,
      )}
      {...props}
    />
  );
}
