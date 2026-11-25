import { useEffect, useState } from "react";
import { Command } from "cmdk";
import { Dialog as D } from "radix-ui";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { Activity, Bell, Boxes, CornerDownLeft, LayoutGrid, Plug, ScrollText, ShieldCheck } from "lucide-react";
import { projectsQuery } from "@/features/projects/queries";
import { connectionsQuery } from "@/features/connections/queries";
import { KindIcon } from "@/features/connections/kinds";

const listeners = new Set<() => void>();
export function openCommandMenu() {
  listeners.forEach((l) => l());
}

const pages = [
  { to: "/", label: "Overview", icon: LayoutGrid },
  { to: "/projects", label: "Projects", icon: Boxes },
  { to: "/connections", label: "Connections", icon: Plug },
  { to: "/alerts", label: "Alerts", icon: Bell },
  { to: "/settings/system", label: "System settings", icon: Activity },
  { to: "/settings/security", label: "Security", icon: ShieldCheck },
  { to: "/settings/audit", label: "Audit log", icon: ScrollText },
];

const item =
  "flex h-9 cursor-default select-none items-center gap-2.5 rounded-md px-2.5 text-[13px] text-fg-muted data-[selected=true]:bg-surface-3 data-[selected=true]:text-fg [&_svg]:size-4 [&_svg]:text-fg-subtle";
const group = "px-1.5 [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-3 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-fg-subtle";

export function CommandMenu() {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  const { data: projects } = useQuery({ ...projectsQuery, enabled: open });
  const { data: connections } = useQuery({ ...connectionsQuery, enabled: open });

  useEffect(() => {
    const l = () => setOpen(true);
    listeners.add(l);
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      listeners.delete(l);
      window.removeEventListener("keydown", onKey);
    };
  }, []);

  function go(to: string, params?: Record<string, string>) {
    setOpen(false);
    navigate({ to, params } as never);
  }

  return (
    <D.Root open={open} onOpenChange={setOpen}>
      <D.Portal>
        <D.Overlay className="fixed inset-0 z-50 bg-black/60 data-[state=open]:animate-fade-in" />
        <D.Content className="fixed left-1/2 top-[18vh] z-50 w-[calc(100%-2rem)] max-w-lg -translate-x-1/2 overflow-hidden rounded-lg border border-border-strong bg-surface-2 shadow-2xl shadow-black/60 data-[state=open]:animate-slide-up">
          <D.Title className="sr-only">Command menu</D.Title>
          <D.Description className="sr-only">Jump to a page, project or connection</D.Description>
          <Command loop>
            <Command.Input
              placeholder="Jump to…"
              className="h-12 w-full border-b border-border bg-transparent px-4 text-sm text-fg outline-none placeholder:text-fg-subtle"
            />
            <Command.List className="max-h-80 overflow-y-auto pb-2">
              <Command.Empty className="py-8 text-center text-[13px] text-fg-subtle">No results</Command.Empty>
              <Command.Group heading="Pages" className={group}>
                {pages.map((p) => (
                  <Command.Item key={p.to} value={p.label} onSelect={() => go(p.to)} className={item}>
                    <p.icon /> {p.label}
                  </Command.Item>
                ))}
              </Command.Group>
              {!!projects?.length && (
                <Command.Group heading="Projects" className={group}>
                  {projects.map((p) => (
                    <Command.Item key={p.id} value={`project ${p.name} ${p.slug}`} onSelect={() => go("/projects/$slug", { slug: p.slug })} className={item}>
                      <Boxes /> {p.name}
                      <span className="ml-auto font-mono text-[11px] text-fg-subtle">{p.slug}</span>
                    </Command.Item>
                  ))}
                </Command.Group>
              )}
              {!!connections?.length && (
                <Command.Group heading="Connections" className={group}>
                  {connections.map((c) => (
                    <Command.Item key={c.id} value={`connection ${c.name} ${c.kind}`} onSelect={() => go("/connections/$id", { id: c.id })} className={item}>
                      <KindIcon kind={c.kind} /> {c.name}
                    </Command.Item>
                  ))}
                </Command.Group>
              )}
            </Command.List>
            <div className="flex items-center justify-end gap-1.5 border-t border-border px-3 py-2 text-[11px] text-fg-subtle">
              <CornerDownLeft className="size-3" /> to open
            </div>
          </Command>
        </D.Content>
      </D.Portal>
    </D.Root>
  );
}
