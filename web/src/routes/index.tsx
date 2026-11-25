import { createFileRoute } from "@tanstack/react-router";
import { Logo } from "@/components/logo";

export const Route = createFileRoute("/")({
  component: () => (
    <div className="grid min-h-dvh place-items-center">
      <div className="flex items-center gap-2.5 text-fg-muted">
        <Logo className="size-6" />
        <span className="text-sm">raven</span>
      </div>
    </div>
  ),
});
