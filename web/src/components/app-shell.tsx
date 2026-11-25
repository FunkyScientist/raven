import { useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog as D } from "radix-ui";
import { Activity, Bell, Boxes, ChevronsUpDown, Keyboard, LayoutGrid, LogOut, Menu, Plug, Search, Settings, ShieldCheck, ScrollText, X } from "lucide-react";
import { Logo } from "@/components/logo";
import { Kbd } from "@/components/page";
import { Dropdown, DropdownContent, DropdownItem, DropdownSeparator, DropdownTrigger } from "@/components/ui/dropdown";
import { useIndicator } from "@/components/ui/tabs";
import { meQuery } from "@/features/auth/queries";
import { connectionsQuery } from "@/features/connections/queries";
import { api } from "@/lib/api/client";
import { liveStatus } from "@/lib/sse";
import { modKey } from "@/lib/hooks";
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
  { to: "/settings/security", label: "Security", icon: ShieldCheck, hotkey: undefined },
  { to: "/settings/audit", label: "Audit log", icon: ScrollText, hotkey: undefined },
] as const;

const DOWN = ["needs_action", "disconnected", "degraded"];

function useActiveNav() {
  const path = useRouterState({ select: (s) => s.location.pathname });
  return [...nav, ...settingsNav].find((n) => ("exact" in n && n.exact ? path === n.to : path === n.to || path.startsWith(n.to + "/")))?.to;
}

function NavItem({ to, label, icon: Icon, active, badge, hotkey, register }: { to: string; label: string; icon: typeof LayoutGrid; active: boolean; badge?: number; hotkey?: string; register: (el: HTMLElement | null) => void }) {
  return (
    <Link
      ref={register}
      to={to}
      className={cn(
        "group relative z-10 flex h-8 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors duration-150",
        active ? "text-fg" : "text-fg-muted hover:bg-surface-2/50 hover:text-fg",
      )}
    >
      <Icon className={cn("size-4 transition-colors duration-150", active ? "text-accent" : "text-fg-subtle group-hover:text-fg-muted")} />
      <span className="flex-1">{label}</span>
      {badge ? (
        <span className="grid h-4 min-w-4 animate-pop place-items-center rounded-full bg-danger px-1 text-[10px] font-semibold text-white tabular shadow-[0_0_10px_-1px_oklch(0.68_0.2_25/0.7)]">
          {badge}
        </span>
      ) : hotkey ? (
        <span className="hidden items-center gap-0.5 opacity-0 transition-opacity duration-150 group-hover:opacity-100 md:flex">
          <Kbd>G</Kbd>
          <Kbd>{hotkey}</Kbd>
        </span>
      ) : null}
    </Link>
  );
}

function AccountMenu() {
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
      <DropdownTrigger className="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-surface-2 data-[state=open]:bg-surface-2">
        <div className="grid size-6 shrink-0 place-items-center rounded-full bg-gradient-to-br from-accent/80 to-accent/30 text-[11px] font-semibold uppercase text-accent-fg shadow-[inset_0_1px_0_oklch(1_0_0/0.3)]">
          {me?.email?.[0] ?? "·"}
        </div>
        <span className="min-w-0 flex-1 truncate text-[13px] text-fg-muted">{me?.email ?? " "}</span>
        <ChevronsUpDown className="size-3.5 text-fg-subtle" />
      </DropdownTrigger>
      <DropdownContent align="start" side="top" className="w-[var(--radix-dropdown-menu-trigger-width)]">
        <DropdownItem onSelect={() => navigate({ to: "/settings/security" })}>
          <ShieldCheck /> Security
        </DropdownItem>
        <DropdownItem onSelect={() => navigate({ to: "/settings/system" })}>
          <Settings /> Settings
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
function HealthPill() {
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
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {live === "live" && <span className="font-mono text-[10px] uppercase tracking-wider text-fg-subtle">Live</span>}
    </>
  );
  const cls = cn(
    "flex items-center gap-2.5 rounded-md border px-2.5 py-2 text-xs transition-colors",
    tone === "danger" ? "border-danger/25 bg-danger/[0.06] text-fg hover:bg-danger/10" : "border-border bg-surface/60 text-fg-muted",
  );
  return down.length ? (
    <Link to="/connections/$id" params={{ id: down[0].id }} className={cls}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  );
}

function SidebarContent() {
  const active = useActiveNav();
  const { data: conns } = useQuery(connectionsQuery);
  const down = (conns ?? []).filter((c) => DOWN.includes(c.status)).length;
  const { box, animate, register } = useIndicator(active);

  return (
    <>
      <div className="flex h-14 items-center gap-2.5 px-5">
        <Link to="/" className="flex items-center gap-2.5 rounded-md">
          <Logo className="size-[22px] drop-shadow-[0_0_10px_oklch(0.9_0.2_124/0.25)]" />
          <span className="text-[15px] font-semibold tracking-tight">raven</span>
        </Link>
      </div>
      <div className="px-3 pb-2">
        <button
          onClick={openCommandMenu}
          className="group flex h-8 w-full items-center gap-2 rounded-md border border-border bg-surface/70 px-2.5 text-[13px] text-fg-subtle shadow-[inset_0_1px_0_oklch(1_0_0/0.03)] transition-colors hover:border-border-strong hover:text-fg-muted"
        >
          <Search className="size-3.5" />
          <span className="flex-1 text-left">Search</span>
          <span className="flex gap-0.5 pointer-coarse:hidden">
            <Kbd>{modKey}</Kbd>
            <Kbd>K</Kbd>
          </span>
        </button>
      </div>
      <div className="relative px-3 py-2">
        {box && (
          <span
            aria-hidden
            className={cn(
              "absolute left-3 right-3 rounded-md border border-border bg-surface-2 shadow-[inset_0_1px_0_oklch(1_0_0/0.05)]",
              animate && "transition-[top,height,opacity] duration-300 ease-[var(--ease-out-expo)]",
            )}
            style={{ top: box.top, height: box.height }}
          >
            <span className="absolute -left-3 top-1.5 bottom-1.5 w-[2px] rounded-r-full bg-accent shadow-[0_0_8px_oklch(0.9_0.2_124/0.8)]" />
          </span>
        )}
        <nav className="flex flex-col gap-0.5">
          {nav.map((n) => (
            <NavItem key={n.to} {...n} active={active === n.to} register={register(n.to)} badge={n.to === "/connections" ? down : undefined} />
          ))}
        </nav>
        <div className="px-2 pb-1.5 pt-6 text-[11px] font-medium uppercase tracking-wider text-fg-subtle">Settings</div>
        <nav className="flex flex-col gap-0.5">
          {settingsNav.map((n) => (
            <NavItem key={n.to} {...n} active={active === n.to} register={register(n.to)} />
          ))}
        </nav>
      </div>
      <div className="mt-auto space-y-2 p-3">
        <HealthPill />
        <div className="border-t border-border pt-2">
          <AccountMenu />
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
      <D.Trigger className="rounded-md p-1.5 text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg" aria-label="Open menu">
        <Menu className="size-5" />
      </D.Trigger>
      <D.Portal>
        <D.Overlay className="fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px] data-[state=open]:animate-fade-in" />
        <D.Content className="fixed inset-y-0 left-0 z-50 flex w-[260px] flex-col border-r border-border-strong bg-bg shadow-2xl outline-none data-[state=open]:animate-slide-in-left">
          <D.Title className="sr-only">Navigation</D.Title>
          <D.Description className="sr-only">Pages in Raven</D.Description>
          <D.Close className="absolute right-3 top-3.5 rounded-md p-1.5 text-fg-subtle hover:bg-surface-2 hover:text-fg" aria-label="Close menu">
            <X className="size-4" />
          </D.Close>
          <SidebarContent />
        </D.Content>
      </D.Portal>
    </D.Root>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const path = useRouterState({ select: (s) => s.location.pathname });
  return (
    <div className="flex min-h-dvh">
      <aside className="sticky top-0 hidden h-dvh w-[240px] shrink-0 flex-col border-r border-border bg-bg/40 backdrop-blur-xl md:flex">
        <SidebarContent />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-12 items-center justify-between border-b border-border bg-bg/80 px-4 backdrop-blur-xl md:hidden">
          <Link to="/" className="flex items-center gap-2">
            <Logo />
            <span className="font-semibold tracking-tight">raven</span>
          </Link>
          <div className="flex items-center gap-1">
            <button onClick={openCommandMenu} className="rounded-md p-1.5 text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg" aria-label="Search">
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
