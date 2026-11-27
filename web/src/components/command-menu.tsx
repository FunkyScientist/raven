import { useEffect, useState } from "react";
import { Command } from "cmdk";
import { Dialog as D } from "radix-ui";
import { useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Palette, ArrowDown, ArrowUp, Bell, Boxes, CornerDownLeft, Keyboard, LayoutGrid, LogOut, Plug, Plus, ScrollText, Search, ShieldCheck } from "lucide-react";
import { projectsQuery } from "@/features/projects/queries";
import { connectionsQuery } from "@/features/connections/queries";
import { KindIcon } from "@/features/connections/kinds";
import { LevelBar, StatusDot } from "@/components/status";
import { unwrap } from "@/lib/api/client";
import { Kbd } from "@/components/page";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { api } from "@/lib/api/client";
import { modKey } from "@/lib/hooks";
import { timeAgo } from "@/lib/format";

const listeners = new Set<() => void>();
export function openCommandMenu() {
  listeners.forEach((l) => l());
}
const shortcutListeners = new Set<() => void>();
export function openShortcuts() {
  shortcutListeners.forEach((l) => l());
}

const pages = [
  { to: "/", label: "Overview", icon: LayoutGrid, keys: ["G", "O"] },
  { to: "/projects", label: "Projects", icon: Boxes, keys: ["G", "P"] },
  { to: "/connections", label: "Connections", icon: Plug, keys: ["G", "C"] },
  { to: "/alerts", label: "Alerts", icon: Bell, keys: ["G", "A"] },
  { to: "/settings/system", label: "System settings", icon: Activity, keys: ["G", "S"] },
  { to: "/settings/appearance", label: "Appearance", icon: Palette },
  { to: "/settings/security", label: "Security", icon: ShieldCheck },
  { to: "/settings/audit", label: "Audit log", icon: ScrollText },
];

const goKeys: Record<string, string> = { o: "/", p: "/projects", c: "/connections", a: "/alerts", s: "/settings/system" };

const item =
  "group flex h-9 cursor-pointer select-none items-center gap-2.5 rounded-md px-2.5 text-[13px] text-fg-muted transition-colors duration-75 data-[selected=true]:bg-surface-3 data-[selected=true]:text-fg [&>svg]:size-4 [&>svg]:text-fg-subtle data-[selected=true]:[&>svg]:text-fg-muted";
const group =
  "px-1.5 [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-3 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-fg-subtle";

function typing(e: KeyboardEvent) {
  const t = e.target as HTMLElement | null;
  return !!t && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName));
}

export function CommandMenu() {
  const [open, setOpen] = useState(false);
  const [help, setHelp] = useState(false);
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data: projects } = useQuery({ ...projectsQuery, enabled: open });
  const { data: connections } = useQuery({ ...connectionsQuery, enabled: open });
  const [search, setSearch] = useState("");
  const [term, setTerm] = useState("");
  useEffect(() => {
    const t = setTimeout(() => setTerm(search.trim()), 200);
    return () => clearTimeout(t);
  }, [search]);
  useEffect(() => {
    if (!open) setSearch("");
  }, [open]);
  const { data: alerts } = useQuery({
    queryKey: ["alerts", "command", term],
    queryFn: () => unwrap(api.GET("/alerts", { params: { query: { q: term, limit: 6 } } })),
    enabled: open && term.length >= 3,
    staleTime: 10_000,
    placeholderData: (prev) => prev,
  });
  const showAlerts = term.length >= 3 && !!alerts?.items.length;

  useEffect(() => {
    const l = () => setOpen(true);
    const h = () => setHelp(true);
    listeners.add(l);
    shortcutListeners.add(h);
    let leader = 0;
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((o) => !o);
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey || typing(e) || document.querySelector("[role=dialog]")) return;
      const k = e.key.toLowerCase();
      if (k === "?" || (e.shiftKey && k === "/")) {
        e.preventDefault();
        setHelp(true);
      } else if (k === "/") {
        e.preventDefault();
        setOpen(true);
      } else if (k === "g") {
        leader = Date.now();
      } else if (Date.now() - leader < 1200 && goKeys[k]) {
        leader = 0;
        e.preventDefault();
        navigate({ to: goKeys[k] });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      listeners.delete(l);
      shortcutListeners.delete(h);
      window.removeEventListener("keydown", onKey);
    };
  }, [navigate]);

  function go(to: string, params?: Record<string, string>, search?: Record<string, unknown>) {
    setOpen(false);
    navigate({ to, params, search } as never);
  }

  async function logout() {
    setOpen(false);
    await api.POST("/auth/logout");
    qc.clear();
    navigate({ to: "/login" });
  }

  return (
    <>
      <D.Root open={open} onOpenChange={setOpen}>
        <D.Portal>
          <D.Overlay className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[3px] data-[state=open]:animate-fade-in data-[state=closed]:animate-fade-out" />
          <D.Content className="fixed left-1/2 top-[16vh] z-50 w-[calc(100%-2rem)] max-w-xl -translate-x-1/2 overflow-hidden rounded-xl border border-border-strong bg-surface-2/90 shadow-[var(--shadow-pop)] backdrop-blur-2xl data-[state=open]:animate-slide-up data-[state=closed]:animate-slide-down-out">
            <D.Title className="sr-only">Command menu</D.Title>
            <D.Description className="sr-only">Jump to a page, project or connection, or run an action</D.Description>
            <div aria-hidden className="pointer-events-none absolute inset-x-10 top-0 h-px bg-gradient-to-r from-transparent via-accent/40 to-transparent" />
            <Command loop>
              <div className="flex items-center gap-2.5 border-b border-border px-4">
                <Search className="size-4 shrink-0 text-fg-subtle" />
                <Command.Input value={search} onValueChange={setSearch} placeholder="Search pages, projects, connections, alerts…" className="h-12 w-full bg-transparent text-sm text-fg outline-none placeholder:text-fg-subtle" />
                <Kbd>Esc</Kbd>
              </div>
              <Command.List className="max-h-[min(60vh,380px)] overflow-y-auto scroll-py-2 pb-2">
                {!showAlerts && <Command.Empty className="py-10 text-center text-[13px] text-fg-subtle">Nothing matches that.</Command.Empty>}
                <Command.Group heading="Pages" className={group}>
                  {pages.map((p) => (
                    <Command.Item key={p.to} value={p.label} onSelect={() => go(p.to)} className={item}>
                      <p.icon /> {p.label}
                      {p.keys && (
                        <span className="ml-auto flex gap-0.5">
                          {p.keys.map((k) => (
                            <Kbd key={k}>{k}</Kbd>
                          ))}
                        </span>
                      )}
                    </Command.Item>
                  ))}
                </Command.Group>
                <Command.Group heading="Actions" className={group}>
                  <Command.Item value="new project create" onSelect={() => go("/projects", undefined, { new: true })} className={item}>
                    <Plus /> New project
                  </Command.Item>
                  <Command.Item value="add connection new" onSelect={() => go("/connections/new")} className={item}>
                    <Plus /> Add connection
                  </Command.Item>
                  <Command.Item
                    value="keyboard shortcuts help"
                    onSelect={() => {
                      setOpen(false);
                      setHelp(true);
                    }}
                    className={item}
                  >
                    <Keyboard /> Keyboard shortcuts
                    <span className="ml-auto">
                      <Kbd>?</Kbd>
                    </span>
                  </Command.Item>
                  <Command.Item value="sign out log out" onSelect={logout} className={item}>
                    <LogOut /> Sign out
                  </Command.Item>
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
                {showAlerts && (
                  <Command.Group heading="Alerts" className={group} forceMount>
                    {alerts!.items.map((a) => (
                      <Command.Item
                        key={a.id}
                        value={`alert ${a.id}`}
                        keywords={[search]}
                        forceMount
                        onSelect={() => go("/alerts", undefined, { alert: a.id })}
                        className={item}
                      >
                        <LevelBar level={a.level} className="h-4" />
                        <span className="min-w-0 flex-1 truncate">{a.subject}</span>
                        <span className="shrink-0 font-mono text-[11px] text-fg-subtle">{a.id.slice(0, 8)}</span>
                        <span className="w-14 shrink-0 text-right text-[11px] text-fg-subtle">{timeAgo(a.createdAt)}</span>
                      </Command.Item>
                    ))}
                  </Command.Group>
                )}
                {!!connections?.length && (
                  <Command.Group heading="Connections" className={group}>
                    {connections.map((c) => (
                      <Command.Item key={c.id} value={`connection ${c.name} ${c.kind}`} onSelect={() => go("/connections/$id", { id: c.id })} className={item}>
                        <KindIcon kind={c.kind} /> {c.name}
                        <StatusDot status={c.status} className="ml-auto" />
                      </Command.Item>
                    ))}
                  </Command.Group>
                )}
              </Command.List>
              <div className="flex items-center gap-4 border-t border-border bg-bg/30 px-4 py-2 text-[11px] text-fg-subtle">
                <span className="flex items-center gap-1.5">
                  <Kbd>
                    <ArrowUp className="size-3" />
                  </Kbd>
                  <Kbd>
                    <ArrowDown className="size-3" />
                  </Kbd>
                  to move
                </span>
                <span className="flex items-center gap-1.5">
                  <Kbd>
                    <CornerDownLeft className="size-3" />
                  </Kbd>
                  to open
                </span>
              </div>
            </Command>
          </D.Content>
        </D.Portal>
      </D.Root>
      <ShortcutsDialog open={help} onOpenChange={setHelp} />
    </>
  );
}

function ShortcutsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const rows: [string, string[]][] = [
    ["Search and commands", [modKey, "K"]],
    ["Search (anywhere)", ["/"]],
    ["Go to Overview", ["G", "O"]],
    ["Go to Projects", ["G", "P"]],
    ["Go to Connections", ["G", "C"]],
    ["Go to Alerts", ["G", "A"]],
    ["Go to System", ["G", "S"]],
    ["Collapse or expand the sidebar", ["["]],
    ["Show this list", ["?"]],
  ];
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title="Keyboard shortcuts" description="Get around without reaching for the mouse.">
        <div className="-mx-1 divide-y divide-border">
          {rows.map(([label, keys]) => (
            <div key={label} className="flex items-center justify-between px-1 py-2 text-[13px]">
              <span className="text-fg-muted">{label}</span>
              <span className="flex items-center gap-1">
                {keys.map((k, i) => (
                  <span key={k} className="flex items-center gap-1">
                    {i > 0 && keys[0] === "G" && <span className="text-[11px] text-fg-subtle">then</span>}
                    <Kbd className="h-5 min-w-5 text-[11px]">{k}</Kbd>
                  </span>
                ))}
              </span>
            </div>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
