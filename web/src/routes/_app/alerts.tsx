import { createFileRoute } from "@tanstack/react-router";
import { Page, PageHeader } from "@/components/page";

export const Route = createFileRoute("/_app/alerts")({
  component: () => (
    <Page wide>
      <PageHeader title="Alerts" />
    </Page>
  ),
});
