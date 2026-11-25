import { createFileRoute } from "@tanstack/react-router";
import { Page, PageHeader } from "@/components/page";

export const Route = createFileRoute("/_app/")({
  component: Overview,
});

function Overview() {
  return (
    <Page wide>
      <PageHeader title="Overview" description="Health of your connections and recent alert activity." />
    </Page>
  );
}
