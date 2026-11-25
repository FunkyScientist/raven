import { useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog as D } from "radix-ui";
import {
  Activity,
  Bell,
  Boxes,
  ChevronsUpDown,
  Keyboard,
  LayoutGrid,
  LogOut,
  Menu,
  Palette,
  PanelLeftClose,
  PanelLeftOpen,
  Plug,
  Search,
  Settings,
  ShieldCheck,
  ScrollText,
  X,
} from "lucide-react";
import { Logo } from "@/components/logo";
import { Kbd } from "@/components/page";
import { Dropdown, DropdownContent, DropdownItem, DropdownSeparator, DropdownTrigger } from "@/components/ui/dropdown";
import { useIndicator } from "@/components/ui/tabs";
import { Tooltip } from "@/components/ui/tooltip";
import { meQuery } from "@/features/auth/queries";
import { connectionsQuery } from "@/features/connections/queries";
import { api } from "@/lib/api/client";
import { liveStatus } from "@/lib/sse";
import { modKey } from "@/lib/hooks";
import { sidebarCollapsed } from "@/lib/prefs";
import { cn } from "@/lib/utils";
import { openCommandMenu, openShortcuts } from "@/components/command-menu";

export const nav = [
  { to: "/", label: "Overview", icon: LayoutGrid, exact: true, hotkey: "O" },
  { to: "/projects", label: "Projects", icon: Boxes, hotkey: "P" },
  { to: "/connections", label: "Connections", icon: Plug, hotkey: "C" },
  { to: "/alerts", label: "Alerts", icon: Bell, hotkey: "A" },
] as const;

export const settingsNav = [
  { to: "/settings/system", label: "System", icon: Activity, hotkey: "S" },
  { to: "/settings/appearance", label: "Appearance", icon: Palette, hotkey: undefined },
  { to: "/settings/security", label: "Security", icon: ShieldCheck, hotkey: undefined },
  { to: "/settings/audit", label: "Audit log", icon: ScrollText, hotkey: undefined },
] as const;

const DOWN = ["needs_action", "disconnected", "degraded"];

function useActiveNav() {
  const path = useRouterState({ select: (s) => s.location.pathname });
  return [...nav, ...settingsNav].find((n) => ("exact" in n && n.exact ? path === n.to : path === n.to || path.startsWith(n.to + "/")))?.to;
}

/** Wraps a control in a right-side tooltip, only while the sidebar is collapsed. */
function Tip({ show, content, children }: { show: boolean; content: ReactNode; children: ReactNode }) {
  return show ? (
    <Tooltip content={content} side="right">
      {children}
    </Tooltip>
  ) : (
    <>{children}</>
  );
}

function NavItem({
  to,
  label,
  icon: Icon,
  active,
  badge,
  hotkey,
  register,
  collapsed = false,
}: {
  to: string;
  label: string;
  icon: typeof LayoutGrid;
  active: boolean;
  badge?: number;
  hotkey?: string;
  register: (el: HTMLElement | null) => void;
  collapsed?: boolean;
}) {
  return (
    <Tip show={collapsed} content={label}>
      <Link
        ref={register}
        to={to}
        aria-label={collapsed ? label : undefined}
        className={cn(
          "group relative z-10 flex h-8 items-center gap-2.5 rounded-md px-3 text-[13px] transition-colors duration-150",
          active ? "text-fg" : "text-fg-muted hover:bg-surface-2/60 hover:text-fg",
        )}
      >
        <Icon className={cn("size-4 shrink-0 transition-colors duration-150", active ? "text-accent" : "text-fg-subtle group-hover:text-fg-muted")} />
        <span className={cn("flex-1 truncate whitespace-nowrap transition-opacity duration-200", collapsed && "opacity-0")}>{label}</span>
        {badge ? (
          <span
            className={cn(
              "grid h-4 min-w-4 animate-pop place-items-center rounded-full bg-danger px-1 text-[10px] font-semibold text-white tabular shadow-[0_0_10px_-1px_oklch(0.68_0.2_25/0.7)]",
              collapsed && "absolute right-0.5 top-0 h-3.5 min-w-3.5 text-[9px]",
            )}
          >
            {badge}
          </span>
        ) : hotkey && !collapsed ? (
          <span className="hidden items-center gap-0.5 opacity-0 transition-opacity duration-150 group-hover:opacity-100 md:flex">
            <Kbd>G</Kbd>
            <Kbd>{hotkey}</Kbd>
          </span>
        ) : null}
      </Link>
    </Tip>
  );
}

function AccountMenu({ collapsed = false }: { collapsed?: boolean }) {
  const { data: me } = useQuery(meQuery);
  const qc = useQueryClient();
  const navigate = useNavigate();
  async function logout() {
    await api.POST("/auth/logout");
    qc.clear();
    navigate({ to: "/login" });
  }
  return (
    <Dropdown>
      <DropdownTrigger
        aria-label="Account"
        className={cn(
          "flex h-9 w-full items-center gap-2.5 overflow-hidden rounded-md px-2 text-left transition-colors hover:bg-surface-2 data-[state=open]:bg-surface-2",
          collapsed && "justify-center px-0",
        )}
      >
        <div className="grid size-6 shrink-0 place-items-center rounded-full bg-gradient-to-br from-accent/80 to-accent/30 text-[11px] font-semibold uppercase text-accent-fg shadow-[inset_0_1px_0_oklch(1_0_0/0.3)]">
          {me?.email?.[0] ?? "·"}
        </div>
        {!collapsed && (
          <>
            <span className="min-w-0 flex-1 animate-fade-in truncate text-[13px] text-fg-muted">{me?.email ?? " "}</span>
            <ChevronsUpDown className="size-3.5 shrink-0 text-fg-subtle" />
          </>
        )}
      </DropdownTrigger>
      <DropdownContent align={collapsed ? "end" : "start"} side={collapsed ? "right" : "top"} className={collapsed ? "w-60" : "w-[var(--radix-dropdown-menu-trigger-width)]"}>
        {collapsed && me?.email && <div className="truncate px-2 pb-1.5 pt-1 text-xs text-fg-subtle">{me.email}</div>}
        <DropdownItem onSelect={() => navigate({ to: "/settings/security" })}>
          <ShieldCheck /> Security
        </DropdownItem>
        <DropdownItem onSelect={() => navigate({ to: "/settings/system" })}>
          <Settings /> Settings
        </DropdownItem>
        <DropdownItem onSelect={() => navigate({ to: "/settings/appearance" })}>
          <Palette /> Appearance
        </DropdownItem>
        <DropdownItem onSelect={openShortcuts}>
          <Keyboard /> Keyboard shortcuts
          <Kbd className="ml-auto">?</Kbd>
        </DropdownItem>
        <DropdownSeparator />
        <DropdownItem onSelect={logout}>
          <LogOut /> Sign out
        </DropdownItem>
      </DropdownContent>
    </Dropdown>
  );
}

/** One-glance health: are connections fine and is the live feed connected. */
function HealthPill({ collapsed = false }: { collapsed?: boolean }) {
  const { data: conns } = useQuery(connectionsQuery);
  const live = liveStatus.use();
  const down = (conns ?? []).filter((c) => DOWN.includes(c.status));
  const tone = down.length ? "danger" : live === "offline" ? "warn" : "ok";
  const label = down.length
    ? `${down.length} connection${down.length > 1 ? "s" : ""} need${down.length > 1 ? "" : "s"} attention`
    : live === "offline"
      ? "Reconnecting live feed…"
      : !conns
        ? "Checking…"
        : conns.length
          ? "All systems normal"
          : "No connections yet";
  const dot = { ok: "bg-ok", warn: "bg-warn", danger: "bg-danger" }[tone];
  const body = (
    <>
      <span className="relative flex size-2 shrink-0">
        <span className={cn("absolute inset-0 animate-ping rounded-full opacity-50 [animation-duration:2.2s]", dot)} />
        <span className={cn("relative size-2 rounded-full", dot)} />
      </span>
      {!collapsed && <span className="min-w-0 flex-1 animate-fade-in truncate whitespace-nowrap">{label}</span>}
      {live === "live" && !collapsed && <span className="font-mono text-[10px] uppercase tracking-wider text-fg-subtle">Live</span>}
    </>
  );
  const cls = cn(
    "flex h-8 items-center gap-2.5 overflow-hidden rounded-md border text-xs transition-colors",
    collapsed
      ? // collapsed: just the dot, centred like the icons above, no box
        cn("justify-center border-transparent px-0 hover:bg-surface-2/60", tone === "danger" && "bg-danger/10 hover:bg-danger/15")
      : cn("px-[11px]", tone === "danger" ? "border-danger/25 bg-danger/[0.06] text-fg hover:bg-danger/10" : "border-border bg-surface/60 text-fg-muted"),
  );
  return (
    <Tip show={collapsed} content={live === "live" ? `${label} · live` : label}>
      {down.length ? (
        <Link to="/connections/$id" params={{ id: down[0].id }} className={cls}>
          {body}
        </Link>
      ) : (
        <div className={cls} tabIndex={collapsed ? 0 : undefined}>
          {body}
        </div>
      )}
    </Tip>
  );
}

function CollapseToggle({ collapsed }: { collapsed: boolean }) {
  const Icon = collapsed ? PanelLeftOpen : PanelLeftClose;
  return (
    <Tip
      show={collapsed}
      content={
        <span className="flex items-center gap-1.5">
          Expand sidebar <Kbd>[</Kbd>
        </span>
      }
    >
      <button
        onClick={() => sidebarCollapsed.set(!collapsed)}
        aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
        aria-expanded={!collapsed}
        className="group flex h-8 w-full items-center gap-2.5 overflow-hidden rounded-md px-3 text-[13px] text-fg-subtle transition-colors hover:bg-surface-2/60 hover:text-fg"
      >
        <Icon className="size-4 shrink-0" />
        <span className={cn("flex-1 truncate whitespace-nowrap text-left transition-opacity duration-200", collapsed && "opacity-0")}>Collapse</span>
        {!collapsed && (
          <span className="opacity-0 transition-opacity group-hover:opacity-100">
            <Kbd>[</Kbd>
          </span>
        )}
      </button>
    </Tip>
  );
}

function SidebarContent({ collapsed = false, mobile = false }: { collapsed?: boolean; mobile?: boolean }) {
  const active = useActiveNav();
  const { data: conns } = useQuery(connectionsQuery);
  const down = (conns ?? []).filter((c) => DOWN.includes(c.status)).length;
  const { box, animate, register } = useIndicator(active);

  return (
    <>
      <div className="flex h-14 shrink-0 items-center px-[21px]">
        <Link to="/" className="flex items-center gap-2.5 rounded-md" aria-label="Raven home">
          <Logo className="size-[22px] shrink-0 drop-shadow-[0_0_10px_color-mix(in_oklab,var(--color-accent)_25%,transparent)]" />
          <span className={cn("text-[15px] font-semibold tracking-tight transition-opacity duration-200", collapsed && "opacity-0")}>raven</span>
        </Link>
      </div>
      <div className="px-3 pb-2">
        <Tip
          show={collapsed}
          content={
            <span className="flex items-center gap-1.5">
              Search <Kbd>{modKey}</Kbd>
              <Kbd>K</Kbd>
            </span>
          }
        >
          <button
            onClick={openCommandMenu}
            aria-label="Search"
            className="group flex h-8 w-full items-center gap-2 overflow-hidden rounded-md border border-border bg-surface/70 px-[11px] text-[13px] text-fg-subtle shadow-[inset_0_1px_0_oklch(1_0_0/0.03)] transition-colors hover:border-border-strong hover:bg-surface-2/60 hover:text-fg-muted"
          >
            <Search className="size-3.5 shrink-0" />
            <span className={cn("flex-1 whitespace-nowrap text-left transition-opacity duration-200", collapsed && "opacity-0")}>Search</span>
            {!collapsed && (
              <span className="flex gap-0.5 pointer-coarse:hidden">
                <Kbd>{modKey}</Kbd>
                <Kbd>K</Kbd>
              </span>
            )}
          </button>
        </Tip>
      </div>
      <div className="relative px-3 py-2">
        {box && (
          <span
            aria-hidden
            className={cn(
              "absolute left-3 right-3 rounded-md border border-border bg-surface-2 shadow-[inset_0_1px_0_oklch(1_0_0/0.05)]",
              animate && "transition-[top,height] duration-300 ease-[var(--ease-out-expo)]",
            )}
            style={{ top: box.top, height: box.height }}
          >
            <span className="absolute -left-3 top-1.5 bottom-1.5 w-[2px] rounded-r-full bg-accent shadow-[0_0_8px_color-mix(in_oklab,var(--color-accent)_80%,transparent)]" />
          </span>
        )}
        <nav className="flex flex-col gap-0.5">
          {nav.map((n) => (
            <NavItem key={n.to} {...n} collapsed={collapsed} active={active === n.to} register={register(n.to)} badge={n.to === "/connections" ? down : undefined} />
          ))}
        </nav>
        <div className="relative h-[42px] px-3 pb-1.5 pt-6 text-[11px] font-medium uppercase tracking-wider text-fg-subtle">
          <span className={cn("whitespace-nowrap transition-opacity duration-200", collapsed && "opacity-0")}>Settings</span>
          <span aria-hidden className={cn("absolute inset-x-3 top-[31px] h-px bg-border transition-opacity duration-200", !collapsed && "opacity-0")} />
        </div>
        <nav className="flex flex-col gap-0.5">
          {settingsNav.map((n) => (
            <NavItem key={n.to} {...n} collapsed={collapsed} active={active === n.to} register={register(n.to)} />
          ))}
        </nav>
      </div>
      <div className={cn("mt-auto p-3", collapsed ? "space-y-1" : "space-y-2")}>
        {!mobile && <CollapseToggle collapsed={collapsed} />}
        <HealthPill collapsed={collapsed} />
        <div className={cn("border-t border-border", collapsed ? "mt-2 pt-2" : "pt-2")}>
          <AccountMenu collapsed={collapsed} />
        </div>
      </div>
    </>
  );
}

function MobileNav() {
  const [open, setOpen] = useState(false);
  const path = useRouterState({ select: (s) => s.location.pathname });
  useEffect(() => setOpen(false), [path]);
  return (
    <D.Root open={open} onOpenChange={setOpen}>
      <D.Trigger className="grid size-9 place-items-center rounded-md text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg" aria-label="Open menu">
        <Menu className="size-5" />
      </D.Trigger>
      <D.Portal>
        <D.Overlay className="fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px] data-[state=open]:animate-fade-in data-[state=closed]:animate-fade-out" />
        <D.Content className="fixed inset-y-0 left-0 z-50 flex w-[min(280px,85vw)] flex-col overflow-y-auto border-r border-border-strong bg-bg pb-[env(safe-area-inset-bottom)] shadow-2xl outline-none data-[state=open]:animate-slide-in-left data-[state=closed]:animate-slide-out-left">
          <D.Title className="sr-only">Navigation</D.Title>
          <D.Description className="sr-only">Pages in Raven</D.Description>
          <D.Close className="absolute right-3 top-2.5 grid size-9 place-items-center rounded-md text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg" aria-label="Close menu">
            <X className="size-4" />
          </D.Close>
          <SidebarContent mobile />
        </D.Content>
      </D.Portal>
    </D.Root>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const path = useRouterState({ select: (s) => s.location.pathname });
  const collapsed = sidebarCollapsed.use();

  // "[" toggles the sidebar
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "[" || e.metaKey || e.ctrlKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName))) return;
      if (document.querySelector("[role=dialog]")) return;
      e.preventDefault();
      sidebarCollapsed.set(!sidebarCollapsed.get());
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <div className="flex min-h-dvh">
      <aside
        className={cn(
          "sticky top-0 hidden h-dvh shrink-0 flex-col overflow-y-auto overflow-x-hidden border-r border-border bg-bg/40 backdrop-blur-xl transition-[width] duration-300 ease-[var(--ease-out-expo)] [scrollbar-width:none] md:flex",
          collapsed ? "w-16" : "w-[240px]",
        )}
      >
        <SidebarContent collapsed={collapsed} />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-12 items-center justify-between border-b border-border bg-bg/80 pl-4 pr-2 backdrop-blur-xl md:hidden">
          <Link to="/" className="flex items-center gap-2">
            <Logo />
            <span className="font-semibold tracking-tight">raven</span>
          </Link>
          <div className="flex items-center">
            <button onClick={openCommandMenu} className="grid size-9 place-items-center rounded-md text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg" aria-label="Search">
              <Search className="size-[18px]" />
            </button>
            <MobileNav />
          </div>
        </header>
        <main key={path} className="flex-1 animate-page-in">
          {children}
        </main>
      </div>
    </div>
  );
}
