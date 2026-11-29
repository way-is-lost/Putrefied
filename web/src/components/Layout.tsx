import { NavLink, Outlet } from 'react-router-dom';
import {
  Activity,
  GitCompare,
  KeyRound,
  LayoutDashboard,
  LogOut,
  Router,
  ShieldAlert,
  ShieldCheck,
  Users,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { BRANDING } from '../config/branding';

export function Layout() {
  const { user, logout, hasRole } = useAuth();

  const navItems = [
    { to: '/', label: 'Dashboard', icon: LayoutDashboard, show: true },
    { to: '/devices', label: 'Devices', icon: Router, show: true },
    { to: '/diff', label: 'Diff Viewer', icon: GitCompare, show: true },
    { to: '/compliance', label: 'Compliance', icon: ShieldAlert, show: true },
    { to: '/jobs', label: 'Job History', icon: Activity, show: true },
    { to: '/credentials', label: 'Credentials', icon: KeyRound, show: hasRole('admin') },
    { to: '/admin', label: 'Admin & Audit', icon: Users, show: hasRole('admin') },
  ];

  return (
    <div className="min-h-screen flex bg-slate-950 text-slate-100">
      <aside className="w-64 shrink-0 border-r border-slate-800 bg-slate-900/70 flex flex-col">
        <div className="px-5 py-4 border-b border-slate-800 flex items-center gap-2.5">
          <ShieldCheck className="w-6 h-6 text-cyan-400 shrink-0" />
          <div>
            <div className="font-bold tracking-tight text-slate-100">{BRANDING.appName}</div>
            <div className="text-[11px] text-slate-400">Read-Only Config Vault</div>
          </div>
        </div>

        <nav className="flex-1 p-3 space-y-1">
          {navItems
            .filter((item) => item.show)
            .map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.to === '/'}
                  className={({ isActive }) =>
                    `flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors ${
                      isActive
                        ? 'bg-cyan-500/15 text-cyan-300 border border-cyan-500/30'
                        : 'text-slate-300 hover:bg-slate-800/70 hover:text-white border border-transparent'
                    }`
                  }
                >
                  <Icon className="w-4 h-4 shrink-0" />
                  <span>{item.label}</span>
                </NavLink>
              );
            })}
        </nav>

        {user && (
          <div className="p-4 border-t border-slate-800 space-y-3">
            <div className="flex items-center justify-between text-xs">
              <div>
                <div className="font-medium text-slate-200">{user.username}</div>
                <div className="text-slate-400 uppercase tracking-wider text-[10px]">{user.role}</div>
              </div>
              <button
                type="button"
                onClick={() => void logout()}
                title="Sign out"
                className="p-1.5 rounded-md text-slate-400 hover:text-rose-300 hover:bg-slate-800 transition-colors"
              >
                <LogOut className="w-4 h-4" />
              </button>
            </div>
          </div>
        )}
      </aside>

      <main className="flex-1 min-w-0 overflow-auto">
        <div className="max-w-7xl mx-auto p-6">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
