import { Check, Monitor } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { RoleTag } from '../components/Status';
import { PageHeader } from '../components/ui';
import { useTheme } from '../theme/ThemeContext';
import { THEMES, type ThemeDefinition, type ThemePreference } from '../theme/themes';

function ThemeCard({
  theme,
  active,
  onSelect,
}: {
  theme: ThemeDefinition;
  active: boolean;
  onSelect: () => void;
}) {
  const p = theme.palette;
  return (
    <button
      type="button"
      data-theme-option={theme.id}
      onClick={onSelect}
      className="group flex flex-col overflow-hidden rounded border text-left transition-colors"
      style={{
        borderColor: active ? 'var(--accent)' : 'var(--border)',
        backgroundColor: 'var(--bg-surface)',
      }}
    >
      {/* Authentic miniature workbench preview rendered in the theme's exact hex palette */}
      <div
        className="flex h-20 w-full border-b"
        style={{ backgroundColor: p.canvas, borderColor: p.border }}
      >
        <div
          className="w-10 shrink-0 border-r p-1.5 flex flex-col gap-1"
          style={{ backgroundColor: p.rail, borderColor: p.border }}
        >
          <div className="h-1.5 w-4 rounded-sm" style={{ backgroundColor: p.fg, opacity: 0.7 }} />
          <div className="h-1.5 w-6 rounded-sm" style={{ backgroundColor: p.accent }} />
          <div className="h-1.5 w-5 rounded-sm" style={{ backgroundColor: p.fgMuted, opacity: 0.4 }} />
        </div>
        <div className="flex-1 p-2 flex flex-col justify-between">
          <div className="flex items-center justify-between">
            <div className="h-1.5 w-10 rounded-sm" style={{ backgroundColor: p.fg, opacity: 0.85 }} />
            <div className="flex items-center gap-1">
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: p.ok }} />
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: p.err }} />
            </div>
          </div>
          <div
            className="rounded-sm border p-1.5 space-y-1"
            style={{ backgroundColor: p.surface, borderColor: p.border }}
          >
            <div className="h-1 w-full rounded-sm" style={{ backgroundColor: p.fgMuted, opacity: 0.35 }} />
            <div className="h-1 w-3/4 rounded-sm" style={{ backgroundColor: p.fgMuted, opacity: 0.25 }} />
          </div>
        </div>
      </div>

      <div className="flex items-center justify-between gap-2 px-3 py-2">
        <div className="min-w-0">
          <div className="truncate text-[12px] font-medium text-[var(--fg)]">{theme.name}</div>
          <div className="truncate text-[11px] text-[var(--fg-muted)]">{theme.family}</div>
        </div>
        {active && (
          <Check size={14} strokeWidth={2} style={{ color: 'var(--accent)' }} className="shrink-0" />
        )}
      </div>
    </button>
  );
}

export function SettingsPage() {
  const { user } = useAuth();
  const { preference, resolvedTheme, density, setPreference, setDensity } = useTheme();

  const lightThemes = THEMES.filter((t) => !t.isDark);
  const darkThemes = THEMES.filter((t) => t.isDark);

  function choose(pref: ThemePreference) {
    setPreference(pref);
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Settings"
        meta={<span>Active theme: {resolvedTheme.name}</span>}
      />

      <div className="flex-1 space-y-6 p-5 max-w-4xl">
        <section className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-[13px] font-semibold text-[var(--fg)]">Appearance</h2>
              <p className="text-[12px] text-[var(--fg-muted)]">
                Match operating system mode automatically or select a fixed theme.
              </p>
            </div>
            <button
              type="button"
              data-theme-option="system"
              onClick={() => choose('system')}
              className="inline-flex h-[30px] items-center gap-2 rounded border px-3 text-[12px] font-medium transition-colors"
              style={{
                borderColor: preference === 'system' ? 'var(--accent)' : 'var(--border)',
                backgroundColor:
                  preference === 'system' ? 'var(--accent-tint)' : 'var(--bg-surface)',
                color: 'var(--fg)',
              }}
            >
              <Monitor size={14} strokeWidth={1.6} />
              <span>System (Auto)</span>
              {preference === 'system' && <Check size={13} strokeWidth={2} />}
            </button>
          </div>

          <div className="space-y-3 pt-1">
            <div className="text-[11px] font-medium uppercase tracking-[0.04em] text-[var(--fg-muted)]">
              Light
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {lightThemes.map((t) => (
                <ThemeCard
                  key={t.id}
                  theme={t}
                  active={preference === t.id}
                  onSelect={() => choose(t.id)}
                />
              ))}
            </div>
          </div>

          <div className="space-y-3 pt-2">
            <div className="text-[11px] font-medium uppercase tracking-[0.04em] text-[var(--fg-muted)]">
              Dark
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {darkThemes.map((t) => (
                <ThemeCard
                  key={t.id}
                  theme={t}
                  active={preference === t.id}
                  onSelect={() => choose(t.id)}
                />
              ))}
            </div>
          </div>
        </section>

        <section className="space-y-2 border-t border-[var(--border)] pt-5">
          <h2 className="text-[13px] font-semibold text-[var(--fg)]">Table Density</h2>
          <div className="inline-flex overflow-hidden rounded border border-[var(--border)]">
            {(['standard', 'compact'] as const).map((mode) => {
              const active = density === mode;
              return (
                <button
                  key={mode}
                  type="button"
                  onClick={() => setDensity(mode)}
                  className="px-3 py-1.5 text-[12px] font-medium capitalize transition-colors"
                  style={{
                    backgroundColor: active ? 'var(--accent)' : 'var(--bg-surface)',
                    color: active ? 'var(--accent-fg)' : 'var(--fg-secondary)',
                  }}
                >
                  {mode}
                </button>
              );
            })}
          </div>
        </section>

        {user && (
          <section className="space-y-2 border-t border-[var(--border)] pt-5">
            <h2 className="text-[13px] font-semibold text-[var(--fg)]">Session</h2>
            <div className="grid max-w-md grid-cols-2 gap-y-2 rounded border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2.5 text-[12px]">
              <span className="text-[var(--fg-muted)]">Account</span>
              <span className="font-mono font-medium">{user.username}</span>
              <span className="text-[var(--fg-muted)]">Role</span>
              <div>
                <RoleTag role={user.role} />
              </div>
              <span className="text-[var(--fg-muted)]">Collection Mode</span>
              <span className="font-mono text-[var(--fg-secondary)]">Read-only SSH</span>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
