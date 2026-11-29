import type { ComplianceStatus, JobStatus, Severity, UserRole } from '../api/types';

export function ComplianceIndicator({ status }: { status: ComplianceStatus }) {
  const map: Record<ComplianceStatus, { label: string; dot: string; text: string }> = {
    compliant: {
      label: 'Compliant',
      dot: 'var(--ok)',
      text: 'var(--fg)',
    },
    non_compliant: {
      label: 'Non-compliant',
      dot: 'var(--err)',
      text: 'var(--err)',
    },
    unknown: {
      label: 'Unknown',
      dot: 'var(--fg-muted)',
      text: 'var(--fg-muted)',
    },
  };
  const cfg = map[status] ?? map.unknown;
  return (
    <span
      className="inline-flex items-center gap-1.5 text-[12px] font-medium whitespace-nowrap"
      style={{ color: cfg.text }}
    >
      <span className="h-1.5 w-1.5 rounded-full shrink-0" style={{ backgroundColor: cfg.dot }} />
      {cfg.label}
    </span>
  );
}

export function JobStatusIndicator({ status }: { status: JobStatus }) {
  const map: Record<JobStatus, { label: string; dot: string; text: string; pulse?: boolean }> = {
    succeeded: { label: 'Succeeded', dot: 'var(--ok)', text: 'var(--fg)' },
    failed: { label: 'Failed', dot: 'var(--err)', text: 'var(--err)' },
    running: { label: 'Running', dot: 'var(--accent)', text: 'var(--fg)', pulse: true },
    queued: { label: 'Queued', dot: 'var(--warn)', text: 'var(--fg-secondary)' },
    skipped_locked: { label: 'Skipped', dot: 'var(--fg-muted)', text: 'var(--fg-muted)' },
  };
  const cfg = map[status] ?? map.queued;
  return (
    <span
      className="inline-flex items-center gap-1.5 text-[12px] font-medium whitespace-nowrap"
      style={{ color: cfg.text }}
    >
      <span
        className={`h-1.5 w-1.5 rounded-full shrink-0 ${cfg.pulse ? 'animate-pulse' : ''}`}
        style={{ backgroundColor: cfg.dot }}
      />
      {cfg.label}
    </span>
  );
}

export function SeverityTag({ severity }: { severity: Severity }) {
  const map: Record<Severity, { fg: string; bg: string; border: string }> = {
    critical: { fg: 'var(--err)', bg: 'var(--err-tint)', border: 'var(--err)' },
    high: { fg: 'var(--err)', bg: 'var(--err-tint)', border: 'var(--err)' },
    medium: { fg: 'var(--warn)', bg: 'var(--warn-tint)', border: 'var(--warn)' },
    low: { fg: 'var(--fg-secondary)', bg: 'var(--bg-inset)', border: 'var(--border)' },
    info: { fg: 'var(--fg-muted)', bg: 'var(--bg-inset)', border: 'var(--border)' },
  };
  const cfg = map[severity] ?? map.info;
  return (
    <span
      className="inline-flex items-center rounded px-1.5 py-0.5 text-[11px] font-medium uppercase tracking-wide whitespace-nowrap"
      style={{
        color: cfg.fg,
        backgroundColor: cfg.bg,
        border: `1px solid color-mix(in srgb, ${cfg.border} 35%, transparent)`,
      }}
    >
      {severity}
    </span>
  );
}

export function RoleTag({ role }: { role: UserRole }) {
  const label = role === 'admin' ? 'Admin' : role === 'operator' ? 'Operator' : 'Auditor';
  return (
    <span className="inline-flex items-center rounded border border-[var(--border)] bg-[var(--bg-inset)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--fg-secondary)]">
      {label}
    </span>
  );
}
