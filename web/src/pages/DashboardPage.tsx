import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Activity,
  AlertCircle,
  CheckCircle2,
  Loader2,
  Play,
  RefreshCw,
  Router,
  ShieldAlert,
  ShieldCheck,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { DashboardSummaryDTO } from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { JobStatusBadge } from '../components/Badges';

function formatTimestamp(ts: string): string {
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? ts : d.toLocaleString();
}

export function DashboardPage() {
  const { hasRole } = useAuth();
  const canOperate = hasRole('operator', 'admin');

  const [summary, setSummary] = useState<DashboardSummaryDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [runningAll, setRunningAll] = useState(false);
  const [banner, setBanner] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);

  const loadSummary = useCallback(async () => {
    setError(null);
    try {
      const data = await api.dashboardSummary();
      setSummary(data);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load dashboard summary');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary]);

  async function handleBackupAll() {
    setRunningAll(true);
    setBanner(null);
    try {
      const res = await api.backupAll();
      setBanner({
        kind: 'success',
        text: `Backup run queued: ${res.queued} device(s) queued, ${res.skipped} skipped (already active or locked).`,
      });
      await loadSummary();
    } catch (err) {
      setBanner({
        kind: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to trigger fleet backup',
      });
    } finally {
      setRunningAll(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100">Dashboard</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Fleet backup posture, compliance overview, and recent collector activity.
          </p>
        </div>

        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => void loadSummary()}
            disabled={loading}
            className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm font-medium text-slate-200 hover:bg-slate-800 transition-colors disabled:opacity-60"
          >
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
            <span>Refresh</span>
          </button>

          {canOperate && (
            <button
              type="button"
              onClick={() => void handleBackupAll()}
              disabled={runningAll}
              className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold px-4 py-2 text-sm transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
            >
              {runningAll ? (
                <Loader2 className="w-4 h-4 animate-spin" />
              ) : (
                <Play className="w-4 h-4" />
              )}
              <span>{runningAll ? 'Queueing...' : 'Run All Backups'}</span>
            </button>
          )}
        </div>
      </div>

      {banner && (
        <div
          role="status"
          className={`flex items-start gap-2.5 rounded-xl border px-4 py-3 text-sm ${
            banner.kind === 'success'
              ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-200'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-300'
          }`}
        >
          {banner.kind === 'success' ? (
            <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5 text-cyan-400" />
          ) : (
            <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
          )}
          <span>{banner.text}</span>
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
        >
          <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
          <span>{error}</span>
        </div>
      )}

      {loading && !summary ? (
        <div className="flex items-center justify-center py-16 text-slate-400 text-sm gap-2">
          <Loader2 className="w-5 h-5 animate-spin text-cyan-400" />
          <span>Loading dashboard...</span>
        </div>
      ) : (
        summary && (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
              <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-xs font-medium uppercase tracking-wider text-slate-400">
                  <span>Total Devices</span>
                  <Router className="w-4 h-4 text-cyan-400" />
                </div>
                <div className="mt-3 text-3xl font-bold text-slate-100">
                  {summary.total_devices}
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  {summary.enabled_devices} enabled
                </div>
              </div>

              <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-xs font-medium uppercase tracking-wider text-slate-400">
                  <span>Compliant</span>
                  <ShieldCheck className="w-4 h-4 text-emerald-400" />
                </div>
                <div className="mt-3 text-3xl font-bold text-emerald-300">
                  {summary.compliant_devices}
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  {summary.unknown_devices} unknown / pending
                </div>
              </div>

              <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-xs font-medium uppercase tracking-wider text-slate-400">
                  <span>Non-Compliant</span>
                  <ShieldAlert className="w-4 h-4 text-rose-400" />
                </div>
                <div className="mt-3 text-3xl font-bold text-rose-300">
                  {summary.non_compliant_devices}
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  Devices with open rule violations
                </div>
              </div>

              <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-xs font-medium uppercase tracking-wider text-slate-400">
                  <span>Active / Failed Jobs (24h)</span>
                  <Activity className="w-4 h-4 text-cyan-400" />
                </div>
                <div className="mt-3 flex items-baseline gap-2">
                  <span className="text-3xl font-bold text-cyan-300">
                    {summary.running_jobs + summary.queued_jobs}
                  </span>
                  <span className="text-slate-500 text-lg">/</span>
                  <span
                    className={`text-3xl font-bold ${
                      summary.failed_jobs_24h > 0 ? 'text-rose-300' : 'text-slate-300'
                    }`}
                  >
                    {summary.failed_jobs_24h}
                  </span>
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  {summary.running_jobs} running · {summary.queued_jobs} queued
                </div>
              </div>
            </div>

            <div className="rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
              <div className="px-5 py-4 border-b border-slate-800 flex items-center justify-between">
                <h2 className="text-sm font-semibold text-slate-100">Recent Job Activity</h2>
                <Link
                  to="/jobs"
                  className="text-xs font-medium text-cyan-400 hover:text-cyan-300 transition-colors"
                >
                  View all jobs
                </Link>
              </div>

              {summary.recent_jobs.length === 0 ? (
                <div className="px-5 py-10 text-center text-sm text-slate-400">
                  No backup jobs recorded yet.
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-sm">
                    <thead className="bg-slate-950/60 text-xs uppercase tracking-wider text-slate-400 border-b border-slate-800">
                      <tr>
                        <th className="px-4 py-3 font-medium">Device</th>
                        <th className="px-4 py-3 font-medium">Trigger</th>
                        <th className="px-4 py-3 font-medium">Status</th>
                        <th className="px-4 py-3 font-medium">Changed</th>
                        <th className="px-4 py-3 font-medium">Error</th>
                        <th className="px-4 py-3 font-medium">Created</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-800/80">
                      {summary.recent_jobs.map((job) => (
                        <tr key={job.id} className="hover:bg-slate-800/30 transition-colors">
                          <td className="px-4 py-3 font-medium">
                            <Link
                              to={`/devices/${job.device_id}`}
                              className="text-cyan-300 hover:text-cyan-200 hover:underline"
                            >
                              {job.device_name || job.device_id}
                            </Link>
                          </td>
                          <td className="px-4 py-3 text-slate-300 capitalize">{job.trigger_type}</td>
                          <td className="px-4 py-3">
                            <JobStatusBadge status={job.status} />
                          </td>
                          <td className="px-4 py-3 text-slate-300">
                            {job.changed === true
                              ? 'Yes'
                              : job.changed === false
                                ? 'No'
                                : '-'}
                          </td>
                          <td className="px-4 py-3 text-xs text-rose-300 max-w-xs truncate" title={job.error_message || undefined}>
                            {job.error_message ? job.error_message : <span className="text-slate-500">-</span>}
                          </td>
                          <td className="px-4 py-3 text-xs text-slate-400 whitespace-nowrap">
                            {formatTimestamp(job.created_at)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </>
        )
      )}
    </div>
  );
}
