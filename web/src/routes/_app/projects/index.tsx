import { useEffect, useState } from "react";
import { Link, createFileRoute, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Boxes, Plus } from "lucide-react";
import { toast } from "sonner";
import { Page, PageHeader, EmptyState } from "@/components/page";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Dialog, DialogContent, DialogFooter } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { projectsQuery, type Project } from "@/features/projects/queries";
import { api, errorMessage, unwrap } from "@/lib/api/client";
import { Monogram } from "@/components/monogram";
import { timeAgo } from "@/lib/format";
import { spotlight } from "@/lib/hooks";
import { cn } from "@/lib/utils";

type Search = { new?: boolean };

export const Route = createFileRoute("/_app/projects/")({
  validateSearch: (s: Record<string, unknown>): Search => ({ new: s.new === true || s.new === "true" ? true : undefined }),
  component: Projects,
});

function Projects() {
  const { data, isLoading } = useQuery(projectsQuery);
  const { new: wantNew } = Route.useSearch();
  const navigate = useNavigate({ from: "/projects/" });
  const [open, setOpen] = useState(!!wantNew);
  // opened from the command menu: clear the flag so a refresh doesn't reopen it
  useEffect(() => {
    if (wantNew) navigate({ search: {}, replace: true });
  }, [wantNew, navigate]);
  const projects = data?.filter((p) => !p.isSystem) ?? [];

  return (
    <Page wide>
      <PageHeader
        title="Projects"
        description="One project per app. Each has its own API keys, destinations and defaults."
        actions={
          <Button variant="primary" onClick={() => setOpen(true)}>
            <Plus /> New project
          </Button>
        }
      />
      {isLoading ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-[138px] rounded-xl" />
          ))}
        </div>
      ) : projects.length === 0 ? (
        <EmptyState
          icon={Boxes}
          title="No projects yet"
          description="Create a project for each app that sends alerts. You'll get an API key and can pick where alerts go."
          action={
            <Button variant="primary" onClick={() => setOpen(true)}>
              <Plus /> New project
            </Button>
          }
        />
      ) : (
        <div className="stagger grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {projects.map((p) => (
            <ProjectCard key={p.id} project={p} />
          ))}
        </div>
      )}
      <NewProjectDialog open={open} onOpenChange={setOpen} />
    </Page>
  );
}

function ProjectCard({ project: p }: { project: Project }) {
  const qc = useQueryClient();
  const toggle = useMutation({
    mutationFn: (enabled: boolean) => unwrap(api.PATCH("/projects/{project}", { params: { path: { project: p.id } }, body: { enabled } })),
    onMutate: async (enabled) => {
      await qc.cancelQueries({ queryKey: projectsQuery.queryKey });
      const prev = qc.getQueryData(projectsQuery.queryKey);
      qc.setQueryData(projectsQuery.queryKey, (old) => old?.map((x) => (x.id === p.id ? { ...x, enabled } : x)));
      return { prev };
    },
    onError: (e, _v, ctx) => {
      qc.setQueryData(projectsQuery.queryKey, ctx?.prev);
      toast.error(errorMessage(e));
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["projects"] }),
  });

  return (
    <Link
      to="/projects/$slug"
      params={{ slug: p.slug }}
      onPointerMove={spotlight}
      className={cn(
        "surface spotlight group flex flex-col rounded-xl p-4 transition-[border-color,transform,box-shadow] duration-200 hover:-translate-y-0.5 hover:border-border-strong hover:shadow-[var(--shadow-pop)]",
        !p.enabled && "opacity-70 hover:opacity-100",
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <Monogram name={p.name} />
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h3 className="truncate text-sm font-medium">{p.name}</h3>
              {!p.enabled && <Badge>Paused</Badge>}
            </div>
            <p className="truncate font-mono text-xs text-fg-subtle">{p.slug}</p>
          </div>
        </div>
        <div onClick={(e) => e.preventDefault()}>
          <Switch checked={p.enabled} onCheckedChange={(v) => toggle.mutate(v)} aria-label="Enabled" />
        </div>
      </div>
      <div className="mt-5 grid grid-cols-3 gap-3 border-t border-border pt-3.5 text-xs">
        <Stat label="Alerts · 24h" value={p.alerts24h.toLocaleString()} />
        <Stat label="Destinations" value={String(p.destinationCount)} />
        <Stat label="Last alert" value={timeAgo(p.lastAlertAt)} />
      </div>
      <ArrowUpRight className="absolute right-3 bottom-3 size-3.5 -translate-x-1 translate-y-1 text-fg-subtle opacity-0 transition-all duration-200 group-hover:translate-x-0 group-hover:translate-y-0 group-hover:opacity-100" />
    </Link>
  );
}


function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="text-fg-subtle">{label}</div>
      <div className="mt-0.5 truncate text-[13px] tabular text-fg">{value}</div>
    </div>
  );
}

function NewProjectDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const auto = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 48);
  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/projects", { body: { name, slug: slugTouched ? slug : auto } })),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["projects"] });
      onOpenChange(false);
      setName("");
      setSlug("");
      setSlugTouched(false);
      toast.success(`Created ${p.name}`);
      navigate({ to: "/projects/$slug", params: { slug: p.slug }, search: { tab: "keys" } });
    },
    onError: (e) => toast.error(errorMessage(e)),
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title="New project" description="Usually named after the app that will send alerts.">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
          className="space-y-4"
        >
          <Field label="Name" htmlFor="pname">
            <Input id="pname" value={name} onChange={(e) => setName(e.target.value)} placeholder="Shop Portal" autoFocus required maxLength={80} />
          </Field>
          <Field label="Slug" htmlFor="pslug" hint="Used in URLs and logs.">
            <Input
              id="pslug"
              className="font-mono"
              value={slugTouched ? slug : auto}
              onChange={(e) => {
                setSlugTouched(true);
                setSlug(e.target.value.toLowerCase());
              }}
              placeholder="shop-portal"
              pattern="[a-z0-9][a-z0-9-]*"
              maxLength={48}
            />
          </Field>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={create.isPending} disabled={!name.trim()}>
              Create project
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

