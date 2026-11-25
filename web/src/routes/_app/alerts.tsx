import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Page, PageHeader } from "@/components/page";
import { AlertFiltersBar, AlertList } from "@/features/alerts/alert-list";
import { AlertDrawer } from "@/features/alerts/alert-drawer";
import type { AlertFilters } from "@/features/alerts/queries";

type Search = AlertFilters & { alert?: string };

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

export const Route = createFileRoute("/_app/alerts")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    project: str(s.project),
    level: str(s.level) as Search["level"],
    status: str(s.status) as Search["status"],
    q: str(s.q),
    alert: str(s.alert),
  }),
  component: Alerts,
});

function Alerts() {
  const { alert, ...filters } = Route.useSearch();
  const navigate = useNavigate({ from: "/alerts" });
  return (
    <Page wide>
      <PageHeader title="Alerts" description="Everything Raven received, and where each one went." />
      <AlertFiltersBar value={filters} onChange={(f) => navigate({ search: f, replace: true })} />
      <AlertList filters={filters} selected={alert} onOpen={(id) => navigate({ search: (s) => ({ ...s, alert: id }) })} />
      <AlertDrawer id={alert} onClose={() => navigate({ search: (s) => ({ ...s, alert: undefined }) })} />
    </Page>
  );
}
