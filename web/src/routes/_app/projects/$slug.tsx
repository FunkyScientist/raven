import { useEffect } from "react";
import { Link, createFileRoute } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { Page, PageHeader } from "@/components/page";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { projectQuery } from "@/features/projects/queries";
import { ApiKeysTab } from "@/features/projects/api-keys";
import { SettingsTab } from "@/features/projects/settings";
import { DestinationsTab } from "@/features/destinations/destinations-tab";
import { SendTestTab } from "@/features/projects/send-test";
import { ProjectAlertsTab } from "@/features/projects/alerts-tab";
import { RoutingTab } from "@/features/destinations/routing-tab";
import { cn } from "@/lib/utils";
import { useIndicator } from "@/components/ui/tabs";
import { Monogram } from "@/components/monogram";

const tabs = [
  { id: "destinations", label: "Destinations" },
  { id: "routing", label: "Routing" },
  { id: "alerts", label: "Alerts" },
  { id: "test", label: "Send test" },
  { id: "keys", label: "API keys" },
  { id: "settings", label: "Settings" },
] as const;

type TabID = (typeof tabs)[number]["id"];
type Search = { tab?: TabID };

export const Route = createFileRoute("/_app/projects/$slug")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    tab: tabs.some((t) => t.id === s.tab) ? (s.tab as TabID) : undefined,
  }),
  loader: ({ context, params }) => context.queryClient.ensureQueryData(projectQuery(params.slug)),
  component: ProjectPage,
});

function ProjectPage() {
  const { slug } = Route.useParams();
  const { tab = "destinations" } = Route.useSearch();
  const { data: p } = useQuery(projectQuery(slug));
  const { box, animate, register } = useIndicator(tab, [!!p]);
  // on narrow screens the tab bar scrolls; keep the active tab in view
  useEffect(() => {
    document.querySelector(`[data-tab="${tab}"]`)?.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "smooth" });
  }, [tab]);

  if (!p) {
    return (
      <Page wide>
        <Skeleton className="mb-3 h-4 w-20" />
        <div className="mb-8 flex items-center gap-3">
          <Skeleton className="size-10 rounded-lg" />
          <Skeleton className="h-7 w-56" />
        </div>
        <Skeleton className="h-9 w-full" />
      </Page>
    );
  }

  return (
    <Page wide>
      <PageHeader
        crumbs={[{ label: "Projects", to: "/projects" }]}
        title={
          <span className="flex items-center gap-3">
            <Monogram name={p.name} className="size-10 text-[13px]" />
            {p.name}
            {!p.enabled && <Badge>Paused</Badge>}
            {p.isSystem && <Badge tone="accent">System</Badge>}
          </span>
        }
        description={p.description || <span className="font-mono text-xs">{p.slug}</span>}
        docTitle={p.name}
      />
      <nav className="relative -mx-5 -mt-2 mb-8 flex gap-1 overflow-x-auto border-b border-border px-5 [scrollbar-width:none] md:mx-0 md:px-0 [&::-webkit-scrollbar]:hidden">
        {box && (
          <span
            aria-hidden
            className={cn("absolute bottom-0 h-0.5 rounded-full bg-accent shadow-[0_0_10px_color-mix(in_oklab,var(--color-accent)_70%,transparent)]", animate && "transition-[left,width] duration-300 ease-[var(--ease-out-expo)]")}
            style={{ left: box.left + 8, width: box.width - 16 }}
          />
        )}
        {tabs.map((t) => (
          <Link
            ref={register(t.id)}
            data-tab={t.id}
            key={t.id}
            to="/projects/$slug"
            params={{ slug }}
            search={{ tab: t.id }}
            replace
            className={cn(
              "relative whitespace-nowrap rounded-t-md px-3 pb-2.5 pt-1 text-[13px] transition-colors",
              tab === t.id ? "text-fg" : "text-fg-muted hover:text-fg",
            )}
          >
            {t.label}
          </Link>
        ))}
      </nav>
      <div className="animate-page-in" key={tab}>
        {tab === "destinations" && <DestinationsTab project={p} />}
        {tab === "routing" && <RoutingTab project={p} />}
        {tab === "alerts" && <ProjectAlertsTab project={p} />}
        {tab === "test" && <SendTestTab project={p} />}
        {tab === "keys" && <ApiKeysTab project={p} />}
        {tab === "settings" && <SettingsTab project={p} />}
      </div>
    </Page>
  );
}
