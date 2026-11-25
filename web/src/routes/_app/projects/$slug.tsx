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

  if (!p) {
    return (
      <Page wide>
        <Skeleton className="h-8 w-56" />
      </Page>
    );
  }

  return (
    <Page wide>
      <PageHeader
        crumbs={[{ label: "Projects", to: "/projects" }]}
        title={
          <span className="flex items-center gap-3">
            {p.name}
            {!p.enabled && <Badge>Paused</Badge>}
            {p.isSystem && <Badge tone="accent">System</Badge>}
          </span>
        }
        description={p.description || <span className="font-mono text-xs">{p.slug}</span>}
      />
      <nav className="-mt-2 mb-8 flex gap-1 overflow-x-auto border-b border-border [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {tabs.map((t) => (
          <Link
            key={t.id}
            to="/projects/$slug"
            params={{ slug }}
            search={{ tab: t.id }}
            replace
            className={cn(
              "relative -mb-px whitespace-nowrap px-3 pb-2.5 pt-1 text-[13px] transition-colors",
              tab === t.id ? "text-fg" : "text-fg-muted hover:text-fg",
            )}
          >
            {t.label}
            {tab === t.id && <span className="absolute inset-x-2 bottom-0 h-px bg-accent" />}
          </Link>
        ))}
      </nav>
      <div className="animate-fade-in" key={tab}>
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
