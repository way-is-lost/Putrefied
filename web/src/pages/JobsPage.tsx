import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronDown, ChevronRight, RefreshCw } from 'lucide-react';
import { api } from '../api/client';
import type { BackupJobDTO } from '../api/types';
import { JobStatusIndicator } from '../components/Status';
import { formatDuration, formatRelativeTime, formatTimestamp } from '../lib/format';
import { Button, EmptyState, ErrorBanner, PageHeader, Select } from '../components/ui';

export function JobsPage() {
  const [jobs, setJobs] = useState<BackupJobDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [statusFilter, setStatusFilter] = useState('');
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await api.listJobs({ status: statusFilter || undefined, limit: 100 });
      setJobs(res.items);
      setTotal(res.total);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load jobs');
    }
  }, [statusFilter]);

  useEffect(() => {
    void load();
    if (!autoRefresh) return;
    const t = window.setInterval(() => void load(), 5000);
    return () => window.clearInterval(t);
  }, [load, autoRefresh]);

  function renderOutcome(job: BackupJobDTO) {
    if (job.status === 'failed') {
      const text = job.error_code
        ? `${job.error_code}${job.error_message ? `: ${job.error_message}` : ''}`
        : job.error_message || 'Failed';
      return <span className="text-[12px] text-[var(--err)] truncate max-w-[360px]">{text}</span>;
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
    return <span className="text-[12px] text-[var(--fg-muted)]">Lease locked</span>;
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Jobs"
        meta={<span className="tabular-nums">{total} records</span>}
        actions={
          <Button variant="ghost" size="sm" onClick={() => void load()}>
            <RefreshCw size={14} strokeWidth={1.6} />
            <span>Refresh</span>
          </Button>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border)] bg-[var(--bg-rail)] px-5 py-2.5 text-[12px]">
        <div className="flex items-center gap-2">
          <span className="text-[var(--fg-muted)]">Status</span>
          <Select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
            <option value="">All statuses</option>
            <option value="queued">Queued</option>
            <option value="running">Running</option>
            <option value="succeeded">Succeeded</option>
            <option value="failed">Failed</option>
            <option value="skipped_locked">Skipped</option>
          </Select>
        </div>
        <label className="inline-flex items-center gap-2 text-[var(--fg-secondary)]">
          <input
            type="checkbox"
            checked={autoRefresh}
            onChange={(e) => setAutoRefresh(e.target.checked)}
          />
          Auto-refresh (5s)
        </label>
      </div>

      <div className="flex-1 space-y-3 p-5">
        {error && <ErrorBanner message={error} />}

        <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
          {jobs.length === 0 ? (
            <EmptyState message="No backup jobs match this filter." />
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
                    <th>Attempt</th>
                    <th>Started</th>
                    <th className="text-right">Duration</th>
                  </tr>
                </thead>
                <tbody>
                  {jobs.map((job) => {
                    const hasDetail = Boolean(job.error_message || job.error_code);
                    const expanded = expandedId === job.id;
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
                                  onClick={() => setExpandedId(expanded ? null : job.id)}
                                  className="rounded p-0.5 text-[var(--fg-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]"
                                  aria-label="Toggle error details"
                                >
                                  {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                                </button>
                              )}
                            </div>
                          </td>
                          <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                            {job.attempt}/{job.max_attempts}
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
                            <td colSpan={8} className="bg-[var(--bg-inset)] px-4 py-2.5">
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
        </div>
      </div>
    </div>
  );
}
