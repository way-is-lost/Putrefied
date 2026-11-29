import type { ComplianceStatus, JobStatus, Severity, Vendor } from '../api/types';

export function ComplianceBadge({ status }: { status: ComplianceStatus }) {
  const styles: Record<ComplianceStatus, string> = {
    compliant: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
    non_compliant: 'bg-rose-500/15 text-rose-300 border-rose-500/30',
    unknown: 'bg-slate-700/40 text-slate-300 border-slate-600/40',
  };
  const labels: Record<ComplianceStatus, string> = {
    compliant: 'Compliant',
    non_compliant: 'Non-Compliant',
    unknown: 'Unknown',
  };
  return (
    <span className={`inline-flex items-center px-2 py-0.5 text-xs font-medium rounded-full border ${styles[status]}`}>
      {labels[status]}
    </span>
  );
}

export function SeverityBadge({ severity }: { severity: Severity }) {
  const styles: Record<Severity, string> = {
    critical: 'bg-rose-500/20 text-rose-300 border-rose-500/40',
    high: 'bg-orange-500/20 text-orange-300 border-orange-500/40',
    medium: 'bg-amber-500/20 text-amber-300 border-amber-500/40',
    low: 'bg-sky-500/20 text-sky-300 border-sky-500/40',
    info: 'bg-slate-700/40 text-slate-300 border-slate-600/40',
  };
  return (
    <span className={`inline-flex items-center px-2 py-0.5 text-xs font-semibold uppercase rounded border ${styles[severity]}`}>
      {severity}
    </span>
  );
}

export function JobStatusBadge({ status }: { status: JobStatus }) {
  const styles: Record<JobStatus, string> = {
    succeeded: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
    running: 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30',
    queued: 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30',
    failed: 'bg-rose-500/15 text-rose-300 border-rose-500/30',
    skipped_locked: 'bg-amber-500/15 text-amber-300 border-amber-500/30',
  };
  return (
    <span className={`inline-flex items-center px-2 py-0.5 text-xs font-medium rounded-full border ${styles[status]}`}>
      {status}
    </span>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function vendorLabel(v: Vendor): string {
  const map: Record<Vendor, string> = {
    cisco_ios: 'Cisco IOS',
    arista_eos: 'Arista EOS',
    juniper_junos: 'Juniper Junos',
    nokia_srlinux: 'Nokia SR Linux',
    frr: 'FRRouting',
  };
  return map[v] ?? v;
}
