import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronDown, ChevronRight, RefreshCw } from 'lucide-react';
import { api } from '../api/client';
import type { BackupJobDTO, DashboardSummaryDTO, DeviceViolationDTO } from '../api/types';
import { JobStatusIndicator, SeverityTag } from '../components/Status';
import {
  formatDuration,
  formatRelativeTime,
  formatTimestamp,
  vendorLabel,
} from '../lib/format';
import {
  Button,
  EmptyState,
  ErrorBanner,
  MetricStrip,
  PageHeader,
} from '../components/ui';
import { useAuth } from '../auth/AuthContext';

export function DashboardPage() {
  const { hasRole } = useAuth();
  const [summary, setSummary] = useState<DashboardSummaryDTO | null>(null);
  const [violations, setViolations] = useState<DeviceViolationDTO[]>([]);
  const [expandedJobId, setExpandedJobId] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [backingUpAll, setBackingUpAll] = useState(false);
  const [bannerMsg, setBannerMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [sumData, violData] = await Promise.all([
        api.dashboardSummary(),
        api.listViolations(),
      ]);
      setSummary(sumData);
      setViolations(violData.items);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load overview');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), 10_000);
    return () => window.clearInterval(timer);
  }, [load]);

  async function handleBackupAll() {
    setBackingUpAll(true);
    setBannerMsg(null);
    try {
      const res = await api.backupAll();
      setBannerMsg(`Queued ${res.queued} backups (${res.skipped} skipped)`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Backup all failed');
    } finally {
      setBackingUpAll(false);
    }
  }

  function renderOutcome(job: BackupJobDTO) {
    if (job.status === 'failed') {
      const errText = job.error_code
        ? `${job.error_code}${job.error_message ? `: ${job.error_message}` : ''}`
        : job.error_message || 'Backup error';
      return (
        <span className="inline-flex items-center gap-1 text-[12px] text-[var(--err)] truncate max-w-[340px]">
          {errText}
        </span>
      );
    }
    if (job.status === 'succeeded') {
      if (job.changed === true) {
        return (
          <Link
            to={`/devices/${job.device_id}`}
            className="text-[12px] font-medium text-[var(--fg)] underline decoration-[var(--border)] underline-offset-2 hover:decoration-[var(--fg)]"
          >
            New snapshot saved
          </Link>
        );
      }
      return <span className="text-[12px] text-[var(--fg-muted)]">No config change</span>;
    }
    if (job.status === 'running') {
      return <span className="text-[12px] text-[var(--fg-secondary)]">Collecting config...</span>;
    }
    if (job.status === 'queued') {
      return <span className="text-[12px] text-[var(--fg-muted)]">Waiting for worker</span>;
    }
    return <span className="text-[12px] text-[var(--fg-muted)]">Existing lease active</span>;
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Overview"
        meta={summary ? <span>{summary.enabled_devices} enabled of {summary.total_devices} devices</span> : null}
        actions={
          <>
            <Button variant="ghost" size="sm" onClick={() => void load()} title="Refresh">
              <RefreshCw size={14} strokeWidth={1.6} />
              <span>Refresh</span>
            </Button>
            {hasRole('admin', 'operator') && (
              <Button variant="primary" size="sm" onClick={handleBackupAll} disabled={backingUpAll}>
                {backingUpAll ? 'Queueing...' : 'Backup All'}
              </Button>
            )}
          </>
        }
      />

      {summary && (
        <MetricStrip
          items={[
            {
              label: 'Total Devices',
              value: summary.total_devices,
              sub: `${summary.enabled_devices} enabled`,
            },
            {
              label: 'Compliant',
              value: summary.compliant_devices,
              tone: summary.compliant_devices > 0 ? 'ok' : 'default',
            },
            {
              label: 'Non-compliant',
              value: summary.non_compliant_devices,
              tone: summary.non_compliant_devices > 0 ? 'err' : 'default',
            },
            {
              label: 'Failed (24h)',
              value: summary.failed_jobs_24h,
              tone: summary.failed_jobs_24h > 0 ? 'err' : 'default',
            },
            {
              label: 'Queue',
              value: summary.running_jobs + summary.queued_jobs,
              sub: `${summary.running_jobs} running / ${summary.queued_jobs} queued`,
              tone: summary.running_jobs > 0 ? 'warn' : 'default',
            },
          ]}
        />
      )}

      <div className="flex-1 space-y-5 p-5">
        {error && <ErrorBanner message={error} />}
        {bannerMsg && (
          <div className="rounded border border-[var(--border)] bg-[var(--bg-rail)] px-3 py-2 text-[12px] text-[var(--fg-secondary)]">
            {bannerMsg}
          </div>
        )}

        <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
          <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--bg-rail)] px-3.5 py-2">
            <h2 className="text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
              Recent Jobs
            </h2>
            <Link
              to="/jobs"
              className="text-[12px] text-[var(--fg-muted)] hover:text-[var(--fg)]"
            >
              All jobs
            </Link>
          </div>

          {loading ? (
            <div className="px-4 py-6 text-[13px] text-[var(--fg-muted)]">Loading...</div>
          ) : !summary || summary.recent_jobs.length === 0 ? (
            <EmptyState
              message="No backup jobs recorded yet."
              action={
                <Link to="/devices" className="text-[12px] font-medium text-[var(--fg)] underline">
                  Add a device
                </Link>
              }
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Device</th>
                    <th>Status</th>
                    <th>Trigger</th>
                    <th>Outcome</th>
                    <th>Started</th>
                    <th className="text-right">Duration</th>
                  </tr>
                </thead>
                <tbody>
                  {summary.recent_jobs.map((job) => {
                    const hasDetail = Boolean(job.error_message || job.error_code);
                    const expanded = expandedJobId === job.id;
                    return (
                      <React.Fragment key={job.id}>
                        <tr>
                          <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                            #{job.id}
                          </td>
                          <td>
                            <Link
                              to={`/devices/${job.device_id}`}
                              className="font-medium text-[var(--fg)] hover:underline"
                            >
                              {job.device_name || job.device_id}
                            </Link>
                          </td>
                          <td>
                            <JobStatusIndicator status={job.status} />
                          </td>
                          <td className="text-[12px] capitalize text-[var(--fg-secondary)]">
                            {job.trigger_type}
                          </td>
                          <td>
                            <div className="flex items-center gap-1.5">
                              {renderOutcome(job)}
                              {hasDetail && (
                                <button
                                  type="button"
                                  onClick={() => setExpandedJobId(expanded ? null : job.id)}
                                  className="rounded p-0.5 text-[var(--fg-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]"
                                  aria-label="Toggle error details"
                                >
                                  {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                                </button>
                              )}
                            </div>
                          </td>
                          <td
                            className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums whitespace-nowrap"
                            title={formatTimestamp(job.started_at || job.created_at)}
                          >
                            {formatRelativeTime(job.started_at || job.created_at)}
                          </td>
                          <td className="text-right font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                            {formatDuration(job.started_at, job.finished_at)}
                          </td>
                        </tr>
                        {expanded && hasDetail && (
                          <tr>
                            <td colSpan={7} className="bg-[var(--bg-inset)] px-4 py-2.5">
                              <pre className="whitespace-pre-wrap font-mono text-[12px] text-[var(--err)]">
                                {job.error_code ? `[${job.error_code}] ` : ''}
                                {job.error_message}
                              </pre>
                            </td>
                          </tr>
                        )}
                      </React.Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {violations.length > 0 && (
          <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
            <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--bg-rail)] px-3.5 py-2">
              <h2 className="text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
                Open Compliance Violations ({violations.length})
              </h2>
              <Link
                to="/compliance"
                className="text-[12px] text-[var(--fg-muted)] hover:text-[var(--fg)]"
              >
                Open compliance center
              </Link>
            </div>
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Device</th>
                    <th>Vendor</th>
                    <th>Rule</th>
                    <th>Severity</th>
                    <th>Citation</th>
                  </tr>
                </thead>
                <tbody>
                  {violations.slice(0, 8).map((v) => {
                    const first = v.result.details[0];
                    return (
                      <tr key={v.result.id}>
                        <td>
                          <Link
                            to={`/devices/${v.device_id}`}
                            className="font-medium text-[var(--fg)] hover:underline"
                          >
                            {v.device_name}
                          </Link>
                        </td>
                        <td className="text-[12px] text-[var(--fg-secondary)]">
                          {vendorLabel(v.vendor)}
                        </td>
                        <td className="text-[13px]">{v.result.rule_name}</td>
                        <td>
                          <SeverityTag severity={v.result.severity} />
                        </td>
                        <td className="font-mono text-[12px] text-[var(--fg-secondary)]">
                          {first
                            ? `${first.section ? `[${first.section}] ` : ''}${first.line ? `L${first.line}: ` : ''}${first.message}`
                            : 'Rule failed'}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
