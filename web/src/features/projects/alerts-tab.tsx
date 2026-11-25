import { useState } from "react";
import { AlertFiltersBar, AlertList } from "@/features/alerts/alert-list";
import { AlertDrawer } from "@/features/alerts/alert-drawer";
import type { AlertFilters } from "@/features/alerts/queries";
import type { Project } from "./queries";

export function ProjectAlertsTab({ project }: { project: Project }) {
  const [filters, setFilters] = useState<AlertFilters>({ project: project.slug });
  const [open, setOpen] = useState<string>();
  return (
    <>
      <AlertFiltersBar value={filters} onChange={(f) => setFilters({ ...f, project: project.slug })} hideProject />
      <AlertList filters={filters} onOpen={setOpen} selected={open} />
      <AlertDrawer id={open} onClose={() => setOpen(undefined)} />
    </>
  );
}
