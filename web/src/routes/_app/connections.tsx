import { createFileRoute } from "@tanstack/react-router";
import { Page, PageHeader } from "@/components/page";

export const Route = createFileRoute("/_app/connections")({
  component: () => (
    <Page wide>
      <PageHeader title="Connections" />
    </Page>
  ),
});
