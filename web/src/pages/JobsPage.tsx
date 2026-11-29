import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Activity, ChevronLeft, ChevronRight, RefreshCw, X } from 'lucide-react';
import { ApiError, api } from '../api/client';
import type { BackupJobDTO, JobStatus } from '../api/types';
import { JobStatusBadge } from '../components/Badges';

const JOB_STATUSES: JobStatus[] = ['queued', 'running', 'succeeded', 'failed', 'skipped_locked'];
const PAGE_SIZES = [25, 50, 100];

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return fallback;
}

function formatTimestamp(value?: string | null): string {
  if (!value) return '-';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString();
}

function formatChanged(changed?: boolean | null): string {
  if (changed === true) return 'Yes';
  if (changed === false) return 'No';
  return '-';
}

export function JobsPage() {
  const [jobs, setJobs] = useState<BackupJobDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [statusFilter, setStatusFilter] = useState<JobStatus | 'all'>('all');
  const [limit, setLimit] = useState(25);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadJobs = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listJobs({
        status: statusFilter === 'all' ? undefined : statusFilter,
        limit,
        offset,
      });
      setJobs(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to load backup jobs'));
    } finally {
      setLoading(false);
    }
  }, [statusFilter, limit, offset]);

  useEffect(() => {
    void loadJobs();
  }, [loadJobs]);

  const handleStatusChange = (nextStatus: JobStatus | 'all') => {
    setStatusFilter(nextStatus);
    setOffset(0);
  };

  const handleLimitChange = (nextLimit: number) => {
    setLimit(nextLimit);
    setOffset(0);
  };

  const startRow = total === 0 ? 0 : offset + 1;
  const endRow = Math.min(offset + jobs.length, total);
  const hasPrev = offset > 0;
  const hasNext = offset + limit < total;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100 flex items-center gap-2.5">
            <Activity className="w-6 h-6 text-cyan-400" />
            Job History
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Scheduled and manual backup execution queue, retries, and outcomes.
          </p>
        </div>

        <button
          type="button"
          onClick={() => void loadJobs()}
          disabled={loading}
          className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-50 transition-colors self-start sm:self-auto"
        >
          <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
          Refresh
        </button>
      </div>

      {error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200 flex items-center justify-between">
          <span>{error}</span>
          <button
            type="button"
            onClick={() => setError(null)}
            className="text-rose-300 hover:text-white"
            aria-label="Dismiss error"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* Filter Bar */}
      <div className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => handleStatusChange('all')}
            className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors ${
              statusFilter === 'all'
                ? 'bg-cyan-500/15 text-cyan-300 border-cyan-500/40'
                : 'bg-slate-950/60 text-slate-300 border-slate-800 hover:border-slate-700'
            }`}
          >
            All
          </button>
          {JOB_STATUSES.map((status) => (
            <button
              key={status}
              type="button"
              onClick={() => handleStatusChange(status)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors ${
                statusFilter === status
                  ? 'bg-cyan-500/15 text-cyan-300 border-cyan-500/40'
                  : 'bg-slate-950/60 text-slate-300 border-slate-800 hover:border-slate-700'
              }`}
            >
              {status}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2 text-xs text-slate-400">
          <label htmlFor="jobs-page-size">Per page:</label>
          <select
            id="jobs-page-size"
            value={limit}
            onChange={(e) => handleLimitChange(Number(e.target.value))}
            className="rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-xs text-slate-200 focus:outline-none focus:border-cyan-500"
          >
            {PAGE_SIZES.map((size) => (
              <option key={size} value={size}>
                {size}
              </option>
            ))}
          </select>
        </div>
      </div>

      {/* Jobs Table */}
      <div className="rounded-xl border border-slate-800 bg-slate-900/60 overflow-hidden">
        {loading && jobs.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-400">Loading backup jobs...</div>
        ) : jobs.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-400">
            No backup jobs match the selected filter.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/60 border-b border-slate-800 text-xs uppercase tracking-wider text-slate-400">
                <tr>
                  <th className="px-4 py-3 font-medium">Job ID</th>
                  <th className="px-4 py-3 font-medium">Device</th>
                  <th className="px-4 py-3 font-medium">Trigger</th>
                  <th className="px-4 py-3 font-medium">Status</th>
                  <th className="px-4 py-3 font-medium">Attempt</th>
                  <th className="px-4 py-3 font-medium">Changed</th>
                  <th className="px-4 py-3 font-medium">Error</th>
                  <th className="px-4 py-3 font-medium">Started</th>
                  <th className="px-4 py-3 font-medium">Finished</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {jobs.map((job) => {
                  const changedLabel = formatChanged(job.changed);
                  return (
                    <tr key={job.id} className="hover:bg-slate-800/30 transition-colors">
                      <td className="px-4 py-3 font-mono text-xs text-slate-300 whitespace-nowrap">
                        #{job.id}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <Link
                          to={`/devices/${job.device_id}`}
                          className="font-medium text-cyan-400 hover:text-cyan-300 hover:underline"
                        >
                          {job.device_name || job.device_id}
                        </Link>
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <span
                          className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-medium border ${
                            job.trigger_type === 'manual'
                              ? 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30'
                              : 'bg-slate-800 text-slate-300 border-slate-700'
                          }`}
                        >
                          {job.trigger_type}
                        </span>
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <JobStatusBadge status={job.status} />
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-300 whitespace-nowrap">
                        {job.attempt}/{job.max_attempts}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <span
                          className={`text-xs font-medium ${
                            changedLabel === 'Yes'
                              ? 'text-emerald-300'
                              : changedLabel === 'No'
                                ? 'text-slate-300'
                                : 'text-slate-500'
                          }`}
                        >
                          {changedLabel}
                        </span>
                      </td>
                      <td className="px-4 py-3 max-w-xs">
                        {job.error_code || job.error_message ? (
                          <div className="space-y-0.5">
                            {job.error_code && (
                              <div className="font-mono text-[11px] text-rose-300">
                                {job.error_code}
                              </div>
                            )}
                            {job.error_message && (
                              <div className="text-xs text-rose-200/90 break-words">
                                {job.error_message}
                              </div>
                            )}
                          </div>
                        ) : (
                          <span className="text-slate-500 text-xs">-</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-300 whitespace-nowrap">
                        {formatTimestamp(job.started_at)}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-300 whitespace-nowrap">
                        {formatTimestamp(job.finished_at)}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {/* Pagination Footer */}
        <div className="px-4 py-3 border-t border-slate-800 bg-slate-950/40 flex items-center justify-between text-xs text-slate-400">
          <div>
            Showing <span className="font-medium text-slate-200">{startRow}</span>–
            <span className="font-medium text-slate-200">{endRow}</span> of{' '}
            <span className="font-medium text-slate-200">{total}</span> jobs
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={!hasPrev || loading}
              onClick={() => setOffset((prev) => Math.max(0, prev - limit))}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
            >
              <ChevronLeft className="w-3.5 h-3.5" />
              Prev
            </button>
            <button
              type="button"
              disabled={!hasNext || loading}
              onClick={() => setOffset((prev) => prev + limit)}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
            >
              Next
              <ChevronRight className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

export default JobsPage;
