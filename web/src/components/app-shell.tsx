import type { ReactNode } from "react";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Bell, Boxes, ChevronsUpDown, LayoutGrid, LogOut, Menu, Plug, Search, Settings, ShieldCheck, ScrollText } from "lucide-react";
import { Logo } from "@/components/logo";
import { Dropdown, DropdownContent, DropdownItem, DropdownSeparator, DropdownTrigger } from "@/components/ui/dropdown";
import { meQuery } from "@/features/auth/queries";
import { api } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { openCommandMenu } from "@/components/command-menu";

const nav = [
  { to: "/", label: "Overview", icon: LayoutGrid, exact: true },
  { to: "/projects", label: "Projects", icon: Boxes },
  { to: "/connections", label: "Connections", icon: Plug },
  { to: "/alerts", label: "Alerts", icon: Bell },
] as const;

const settingsNav = [
  { to: "/settings/system", label: "System", icon: Activity },
  { to: "/settings/security", label: "Security", icon: ShieldCheck },
  { to: "/settings/audit", label: "Audit log", icon: ScrollText },
] as const;

function NavItem({ to, label, icon: Icon, exact }: { to: string; label: string; icon: typeof LayoutGrid; exact?: boolean }) {
  const path = useRouterState({ select: (s) => s.location.pathname });
  const active = exact ? path === to : path === to || path.startsWith(to + "/");
  return (
    <Link
      to={to}
      className={cn(
        "group relative flex h-8 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors",
        active ? "bg-surface-2 text-fg" : "text-fg-muted hover:bg-surface-2/60 hover:text-fg",
      )}
    >
      {active && <span className="absolute -left-3 top-1.5 bottom-1.5 w-[2px] rounded-full bg-accent" />}
      <Icon className={cn("size-4 transition-colors", active ? "text-accent" : "text-fg-subtle group-hover:text-fg-muted")} />
      {label}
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
        <div className="grid size-6 shrink-0 place-items-center rounded-full bg-surface-3 text-[11px] font-medium uppercase text-fg">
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
        <DropdownSeparator />
        <DropdownItem onSelect={logout}>
          <LogOut /> Sign out
        </DropdownItem>
      </DropdownContent>
    </Dropdown>
  );
}

function SidebarContent() {
  return (
    <>
      <div className="flex h-14 items-center gap-2.5 px-5">
        <Logo />
        <span className="text-[15px] font-semibold tracking-tight">raven</span>
      </div>
      <div className="px-3 pb-2">
        <button
          onClick={openCommandMenu}
          className="flex h-8 w-full items-center gap-2 rounded-md border border-border bg-surface px-2.5 text-[13px] text-fg-subtle transition-colors hover:border-border-strong hover:text-fg-muted"
        >
          <Search className="size-3.5" />
          <span className="flex-1 text-left">Search</span>
          <kbd className="rounded border border-border bg-surface-2 px-1 font-mono text-[10px]">⌘K</kbd>
        </button>
      </div>
      <nav className="flex flex-col gap-0.5 px-3 py-2">
        {nav.map((n) => (
          <NavItem key={n.to} {...n} />
        ))}
      </nav>
      <div className="px-5 pb-1 pt-5 text-[11px] font-medium uppercase tracking-wider text-fg-subtle">Settings</div>
      <nav className="flex flex-col gap-0.5 px-3 py-1">
        {settingsNav.map((n) => (
          <NavItem key={n.to} {...n} />
        ))}
      </nav>
      <div className="mt-auto border-t border-border p-3">
        <AccountMenu />
      </div>
    </>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  return (
    <div className="flex min-h-dvh">
      <aside className="sticky top-0 hidden h-dvh w-[232px] shrink-0 flex-col border-r border-border bg-bg md:flex">
        <SidebarContent />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-12 items-center justify-between border-b border-border bg-bg/90 px-4 backdrop-blur md:hidden">
          <Link to="/" className="flex items-center gap-2">
            <Logo />
            <span className="font-semibold tracking-tight">raven</span>
          </Link>
          <Dropdown>
            <DropdownTrigger className="rounded-md p-1.5 text-fg-muted hover:bg-surface-2">
              <Menu className="size-5" />
            </DropdownTrigger>
            <DropdownContent className="w-52">
              {[...nav, ...settingsNav].map((n) => (
                <DropdownItem key={n.to} onSelect={() => navigate({ to: n.to })}>
                  <n.icon /> {n.label}
                </DropdownItem>
              ))}
            </DropdownContent>
          </Dropdown>
        </header>
        <main className="flex-1">{children}</main>
      </div>
    </div>
  );
}
