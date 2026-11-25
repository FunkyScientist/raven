import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider, createRouter } from "@tanstack/react-router";
import { Toaster } from "sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { routeTree } from "./routeTree.gen";
import "./index.css";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { staleTime: 30_000, retry: 1, refetchOnWindowFocus: false },
  },
});

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: "intent",
  defaultPreloadStaleTime: 0,
  scrollRestoration: true,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <RouterProvider router={router} />
        <Toaster
          theme="dark"
          position="bottom-right"
          gap={8}
          toastOptions={{
            classNames: {
              toast:
                "!bg-surface-2/90 !backdrop-blur-xl !border-border-strong !text-fg !rounded-xl !font-sans !text-[13px] !shadow-[var(--shadow-pop)] !gap-2.5",
              description: "!text-fg-muted",
              success: "[&_[data-icon]]:!text-ok",
              error: "[&_[data-icon]]:!text-danger",
              warning: "[&_[data-icon]]:!text-warn",
              info: "[&_[data-icon]]:!text-info",
            },
          }}
        />
      </TooltipProvider>
    </QueryClientProvider>
  </StrictMode>,
);
