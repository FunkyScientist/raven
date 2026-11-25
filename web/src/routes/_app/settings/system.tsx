import { createFileRoute } from "@tanstack/react-router";
import { Page, PageHeader } from "@/components/page";

export const Route = createFileRoute("/_app/settings/system")({
  component: () => (
    <Page>
      <PageHeader title="System" description="Where Raven sends alerts about itself." />
    </Page>
  ),
});
