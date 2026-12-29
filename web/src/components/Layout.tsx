import { useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import {
  Activity,
  GitCompareArrows,
  KeyRound,
  LayoutGrid,
  LogOut,
  Menu,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Server,
  Settings,
  ShieldCheck,
  Users,
  X,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { APP_NAME } from '../config/branding';

function BrandMark() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <rect
        x="1.5"
        y="1.5"
        width="13"
        height="13"
        rx="2"
        stroke="currentColor"
        strokeWidth="1.5"
      />
      <path d="M5 5.5H11M5 8H9M5 10.5H11" stroke="currentColor" strokeWidth="1.4" strokeLinecap="square" />
    </svg>
  );
}

export function Layout() {
  const { user, logout, hasRole } = useAuth();
  const navigate = useNavigate();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('rail-collapsed') === '1');

  function toggleCollapsed() {
    setCollapsed((v) => {
      localStorage.setItem('rail-collapsed', v ? '0' : '1');
      return !v;
    });
  }

  const navItems = [
    { to: '/', label: 'Overview', icon: LayoutGrid, show: true },
    { to: '/devices', label: 'Devices', icon: Server, show: true },
    { to: '/network', label: 'Network Map', icon: Network, show: true },
    { to: '/jobs', label: 'Jobs', icon: Activity, show: true },
    { to: '/diff', label: 'Diff Viewer', icon: GitCompareArrows, show: true },
    { to: '/compliance', label: 'Compliance', icon: ShieldCheck, show: true },
    { to: '/credentials', label: 'Credentials', icon: KeyRound, show: hasRole('admin') },
    { to: '/admin', label: 'Admin', icon: Users, show: hasRole('admin') },
  ];

  async function handleLogout() {
    await logout();
    navigate('/login');
  }

  const renderRail = (compact: boolean) => (
    <div className="flex h-full flex-col">
      <div className="flex h-12 shrink-0 items-center justify-between border-b border-[var(--border)] pl-[18px] pr-3.5">
        <NavLink
          to="/"
          onClick={() => setMobileOpen(false)}
          className={`items-center gap-2 text-[14px] font-semibold tracking-[-0.01em] text-[var(--fg)] ${compact ? 'hidden' : 'flex'}`}
        >
          <BrandMark />
          <span>{APP_NAME}</span>
        </NavLink>
        <button
          type="button"
          onClick={toggleCollapsed}
          title={compact ? 'Expand sidebar' : 'Collapse sidebar'}
          aria-label={compact ? 'Expand sidebar' : 'Collapse sidebar'}
          className={`hidden rounded p-1 text-[var(--fg-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--fg)] md:block ${compact ? '-ml-1' : ''}`}
        >
          {compact ? (
            <PanelLeftOpen size={15} strokeWidth={1.6} />
          ) : (
            <PanelLeftClose size={15} strokeWidth={1.6} />
          )}
        </button>
        <button
          type="button"
          onClick={() => setMobileOpen(false)}
          className="rounded p-1 text-[var(--fg-muted)] hover:bg-[var(--bg-hover)] md:hidden"
          aria-label="Close navigation"
        >
          <X size={15} strokeWidth={1.6} />
        </button>
      </div>

      <nav className="flex-1 space-y-0.5 overflow-y-auto px-2 py-2.5" aria-label="Primary">
        {navItems
          .filter((item) => item.show)
          .map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                title={compact ? item.label : undefined}
                aria-label={item.label}
                to={item.to}
                end={item.to === '/'}
                onClick={() => setMobileOpen(false)}
                className={({ isActive }) =>
                  `flex h-8 items-center gap-2.5 rounded px-2.5 text-[13px] transition-colors ${
                    isActive
                      ? 'bg-[color-mix(in_srgb,var(--fg)_14%,transparent)] font-medium text-[var(--fg)] brightness-125'
                      : 'text-[var(--fg-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]'
                  }`
                }
              >
                <Icon size={15} strokeWidth={1.6} className="shrink-0" />
                {!compact && <span className="truncate">{item.label}</span>}
              </NavLink>
            );
          })}
      </nav>

      <div className="border-t border-[var(--border)] p-2 space-y-1">
        <NavLink
          to="/settings"
          title={compact ? 'Settings' : undefined}
          aria-label="Settings"
          onClick={() => setMobileOpen(false)}
          className={({ isActive }) =>
            `flex h-8 items-center gap-2.5 rounded px-2.5 text-[13px] transition-colors ${
              isActive
                ? 'bg-[color-mix(in_srgb,var(--fg)_14%,transparent)] font-medium text-[var(--fg)] brightness-125'
                : 'text-[var(--fg-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]'
            }`
          }
        >
          <Settings size={15} strokeWidth={1.6} className="shrink-0" />
          {!compact && <span>Settings</span>}
        </NavLink>

        {user && (
          <div className="flex items-center justify-between gap-2 rounded px-2.5 py-1.5 text-[12px]">
            {!compact && (
              <div className="min-w-0">
                <div className="truncate font-medium text-[var(--fg)]">{user.username}</div>
                <div className="text-[11px] capitalize text-[var(--fg-muted)]">{user.role}</div>
              </div>
            )}
            <button
              type="button"
              onClick={handleLogout}
              title="Sign out"
              aria-label="Sign out"
              className="rounded p-1.5 text-[var(--fg-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--err)] max-md:-ml-1.5"
            >
              <LogOut size={14} strokeWidth={1.6} />
            </button>
          </div>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen bg-[var(--bg-canvas)] text-[var(--fg)]">
      {/* Desktop Left Rail */}
      <aside className={`hidden shrink-0 overflow-hidden border-r border-[var(--border)] bg-[var(--bg-rail)] transition-[width] duration-150 md:block ${collapsed ? 'w-[52px]' : 'w-[212px]'}`}>
        <div className="sticky top-0 h-screen">{renderRail(collapsed)}</div>
      </aside>

      {/* Mobile Drawer */}
      {mobileOpen && (
        <div
          className="fixed inset-0 z-40 flex bg-black/50 md:hidden"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setMobileOpen(false);
          }}
        >
          <aside className="h-full w-[228px] border-r border-[var(--border)] bg-[var(--bg-rail)]">
            {renderRail(false)}
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Mobile Top Bar */}
        <div className="flex h-11 items-center justify-between border-b border-[var(--border)] bg-[var(--bg-rail)] px-3 md:hidden">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            aria-label="Open navigation"
            className="rounded p-1.5 text-[var(--fg-secondary)] hover:bg-[var(--bg-hover)]"
          >
            <Menu size={16} strokeWidth={1.6} />
          </button>
          <span className="text-[13px] font-semibold">{APP_NAME}</span>
          <div className="w-7" />
        </div>

        <main className="flex min-w-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
