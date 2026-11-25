import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useEventStream } from "@/lib/sse";
import { AppShell } from "@/components/app-shell";
import { CommandMenu } from "@/components/command-menu";
import { authStateQuery } from "@/features/auth/queries";

export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context, location }) => {
    const s = await context.queryClient.fetchQuery(authStateQuery);
    if (s.setupRequired) throw redirect({ to: "/setup" });
    if (!s.authenticated) throw redirect({ to: "/login", search: { next: location.href } });
  },
  component: Layout,
});

function Layout() {
  useEventStream(useQueryClient());
  return (
    <AppShell>
      <Outlet />
      <CommandMenu />
    </AppShell>
  );
}
