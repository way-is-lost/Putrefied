import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Clock,
  Download,
  Eye,
  FileText,
  GitCompare,
  Lock,
  Play,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Terminal,
  XCircle,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type {
  BackupJobDTO,
  ComplianceCitation,
  ComplianceResultDTO,
  DeviceDTO,
  Severity,
  SnapshotDetailDTO,
  SnapshotMetaDTO,
  TestSSHResponse,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { ComplianceBadge, SeverityBadge, vendorLabel } from '../components/Badges';

function formatTimestamp(iso?: string | null): string {
  if (!iso) return 'Never';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString();
}

function formatInterval(seconds: number): string {
  if (seconds >= 3600 && seconds % 3600 === 0) {
    return `${seconds / 3600}h`;
  }
  if (seconds >= 60 && seconds % 60 === 0) {
    return `${seconds / 60}m`;
  }
  return `${seconds}s`;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function severityRank(severity: Severity): number {
  switch (severity) {
    case 'critical':
      return 0;
    case 'high':
      return 1;
    case 'medium':
      return 2;
    case 'low':
      return 3;
    case 'info':
      return 4;
  }
}

function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return fallback;
}

export function DeviceDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { hasRole } = useAuth();
  const canOperate = hasRole('operator', 'admin');

  const [device, setDevice] = useState<DeviceDTO | null>(null);
  const [snapshots, setSnapshots] = useState<SnapshotMetaDTO[]>([]);
  const [loadingPage, setLoadingPage] = useState(true);
  const [pageError, setPageError] = useState<string | null>(null);

  const [selectedSnapshotId, setSelectedSnapshotId] = useState<string | null>(null);
  const [snapshotDetail, setSnapshotDetail] = useState<SnapshotDetailDTO | null>(null);
  const [loadingSnapshot, setLoadingSnapshot] = useState(false);
  const [snapshotError, setSnapshotError] = useState<string | null>(null);

  const [testingSSH, setTestingSSH] = useState(false);
  const [sshResult, setSshResult] = useState<TestSSHResponse | null>(null);
  const [sshError, setSshError] = useState<string | null>(null);

  const [backingUp, setBackingUp] = useState(false);
  const [backupJob, setBackupJob] = useState<BackupJobDTO | null>(null);
  const [backupError, setBackupError] = useState<string | null>(null);

  const [highlightedLine, setHighlightedLine] = useState<number | null>(null);
  const lineRefs = useRef<Map<number, HTMLDivElement>>(new Map());
  const snapshotReqRef = useRef(0);

  const loadSnapshot = useCallback(async (snapshotId: string) => {
    const reqId = ++snapshotReqRef.current;
    setSelectedSnapshotId(snapshotId);
    setHighlightedLine(null);
    setLoadingSnapshot(true);
    setSnapshotError(null);
    try {
      const detail = await api.getSnapshot(snapshotId);
      if (snapshotReqRef.current !== reqId) return;
      setSnapshotDetail(detail);
    } catch (err) {
      if (snapshotReqRef.current !== reqId) return;
      setSnapshotDetail(null);
      setSnapshotError(errorMessage(err, 'Failed to load snapshot details'));
    } finally {
      if (snapshotReqRef.current === reqId) {
        setLoadingSnapshot(false);
      }
    }
  }, []);

  const loadDeviceData = useCallback(async () => {
    if (!id) {
      setPageError('Missing device ID');
      setLoadingPage(false);
      return;
    }

    setLoadingPage(true);
    setPageError(null);
    try {
      const [dev, snapList] = await Promise.all([
        api.getDevice(id),
        api.listDeviceSnapshots(id, 50, 0),
      ]);
      setDevice(dev);
      setSnapshots(snapList.items);

      const preferredId =
        dev.last_snapshot_id && snapList.items.some((s) => s.id === dev.last_snapshot_id)
          ? dev.last_snapshot_id
          : snapList.items[0]?.id;

      if (preferredId) {
        void loadSnapshot(preferredId);
      } else {
        setSelectedSnapshotId(null);
        setSnapshotDetail(null);
      }
    } catch (err) {
      setPageError(errorMessage(err, 'Failed to load device details'));
    } finally {
      setLoadingPage(false);
    }
  }, [id, loadSnapshot]);

  useEffect(() => {
    void loadDeviceData();
  }, [loadDeviceData]);

  const handleTestSSH = async () => {
    if (!device) return;
    setTestingSSH(true);
    setSshResult(null);
    setSshError(null);
    try {
      const res = await api.testSSH(device.id);
      setSshResult(res);
    } catch (err) {
      setSshError(errorMessage(err, 'SSH test failed'));
    } finally {
      setTestingSSH(false);
    }
  };

  const handleBackupNow = async () => {
    if (!device) return;
    setBackingUp(true);
    setBackupJob(null);
    setBackupError(null);
    try {
      const job = await api.triggerBackup(device.id);
      setBackupJob(job);
    } catch (err) {
      setBackupError(errorMessage(err, 'Failed to queue backup job'));
    } finally {
      setBackingUp(false);
    }
  };

  const sortedResults = useMemo<ComplianceResultDTO[]>(() => {
    if (!snapshotDetail) return [];
    return [...snapshotDetail.compliance_results].sort((a, b) => {
      if (a.passed !== b.passed) return a.passed ? 1 : -1;
      const sevDiff = severityRank(a.severity) - severityRank(b.severity);
      if (sevDiff !== 0) return sevDiff;
      return a.rule_name.localeCompare(b.rule_name);
    });
  }, [snapshotDetail]);

  const failingLineCitations = useMemo(() => {
    const map = new Map<number, Array<{ ruleName: string; citation: ComplianceCitation }>>();
    for (const result of sortedResults) {
      if (result.passed) continue;
      for (const citation of result.details) {
        if (typeof citation.line === 'number' && citation.line > 0) {
          const existing = map.get(citation.line) ?? [];
          existing.push({ ruleName: result.rule_name, citation });
          map.set(citation.line, existing);
        }
      }
    }
    return map;
  }, [sortedResults]);

  const configLines = useMemo(() => {
    if (!snapshotDetail) return [];
    return snapshotDetail.config_text.replace(/\r\n/g, '\n').split('\n');
  }, [snapshotDetail]);

  const jumpToLine = useCallback((lineNumber: number) => {
    setHighlightedLine(lineNumber);
    const el = lineRefs.current.get(lineNumber);
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  }, []);

  const failingCount = useMemo(
    () => sortedResults.filter((r) => !r.passed).length,
    [sortedResults],
  );

  if (loadingPage) {
    return (
      <div className="flex items-center justify-center py-20 text-slate-400">
        <RefreshCw className="w-5 h-5 animate-spin mr-2 text-cyan-400" />
        <span>Loading device details...</span>
      </div>
    );
  }

  if (pageError || !device) {
    return (
      <div className="space-y-4">
        <Link
          to="/devices"
          className="inline-flex items-center gap-1.5 text-sm text-slate-400 hover:text-slate-200 transition-colors"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to Devices
        </Link>
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-5 text-rose-200 flex items-start gap-3">
          <AlertTriangle className="w-5 h-5 text-rose-400 shrink-0 mt-0.5" />
          <div>
            <h2 className="font-semibold">Unable to load device</h2>
            <p className="text-sm text-rose-300/90 mt-1">{pageError ?? 'Device not found'}</p>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <Link
          to="/devices"
          className="inline-flex items-center gap-1.5 text-sm text-slate-400 hover:text-slate-200 transition-colors"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to Devices
        </Link>

        <button
          type="button"
          onClick={() => void loadDeviceData()}
          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-700 bg-slate-900 text-xs font-medium text-slate-300 hover:bg-slate-800 hover:text-white transition-colors"
        >
          <RefreshCw className="w-3.5 h-3.5" />
          Refresh
        </button>
      </div>

      {/* Device Header Card */}
      <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-6 space-y-4">
        <div className="flex flex-col lg:flex-row lg:items-start lg:justify-between gap-4">
          <div className="space-y-2">
            <div className="flex flex-wrap items-center gap-2.5">
              <h1 className="text-2xl font-bold tracking-tight text-slate-100">{device.name}</h1>
              <ComplianceBadge status={device.compliance_status} />
              {device.allow_legacy_ssh && (
                <span className="inline-flex items-center gap-1 px-2 py-0.5 text-xs font-medium rounded-full border bg-amber-500/15 text-amber-300 border-amber-500/30">
                  <AlertTriangle className="w-3 h-3" />
                  Legacy SSH
                </span>
              )}
              {!device.enabled && (
                <span className="inline-flex items-center px-2 py-0.5 text-xs font-medium rounded-full border bg-slate-700/40 text-slate-400 border-slate-600/40">
                  Disabled
                </span>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-x-5 gap-y-1.5 text-sm text-slate-300">
              <span className="font-mono text-cyan-300">
                {device.host}:{device.port}
              </span>
              <span className="text-slate-500">•</span>
              <span>{vendorLabel(device.vendor)}</span>
              <span className="text-slate-500">•</span>
              <span className="inline-flex items-center gap-1.5 text-slate-300">
                <Clock className="w-3.5 h-3.5 text-slate-400" />
                Poll: {formatInterval(device.poll_interval_seconds)}
              </span>
              <span className="text-slate-500">•</span>
              <span className="text-slate-400">
                Last Polled: <span className="text-slate-200">{formatTimestamp(device.last_polled_at)}</span>
              </span>
            </div>

            {device.credential_profile_name && (
              <div className="text-xs text-slate-400">
                Credential Profile:{' '}
                <span className="text-slate-200 font-medium">{device.credential_profile_name}</span>
              </div>
            )}
          </div>

          {canOperate && (
            <div className="flex flex-wrap items-center gap-2.5 shrink-0">
              <button
                type="button"
                onClick={() => void handleTestSSH()}
                disabled={testingSSH}
                className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg border border-slate-700 bg-slate-800 hover:bg-slate-700 disabled:opacity-50 text-sm font-medium text-slate-100 transition-colors"
              >
                {testingSSH ? (
                  <RefreshCw className="w-4 h-4 animate-spin text-cyan-400" />
                ) : (
                  <Terminal className="w-4 h-4 text-cyan-400" />
                )}
                Test SSH
              </button>

              <button
                type="button"
                onClick={() => void handleBackupNow()}
                disabled={backingUp}
                className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 disabled:opacity-50 text-slate-950 text-sm font-semibold transition-colors"
              >
                {backingUp ? (
                  <RefreshCw className="w-4 h-4 animate-spin" />
                ) : (
                  <Play className="w-4 h-4" />
                )}
                Backup Now
              </button>
            </div>
          )}
        </div>

        {/* Action feedback banners */}
        {(sshResult || sshError) && (
          <div
            className={`rounded-lg border px-4 py-3 text-sm flex items-start gap-2.5 ${
              sshResult?.success
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                : 'border-rose-500/30 bg-rose-500/10 text-rose-200'
            }`}
          >
            {sshResult?.success ? (
              <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
            ) : (
              <XCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
            )}
            <div className="flex-1 min-w-0">
              {sshResult ? (
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium">
                    SSH Test {sshResult.success ? 'Succeeded' : 'Failed'}
                  </span>
                  <span className="text-xs opacity-80">({sshResult.duration_ms} ms)</span>
                  {sshResult.error_code && (
                    <span className="font-mono text-xs px-1.5 py-0.5 rounded bg-slate-950/50">
                      {sshResult.error_code}
                    </span>
                  )}
                  <span className="text-slate-200">— {sshResult.message}</span>
                </div>
              ) : (
                <span>{sshError}</span>
              )}
            </div>
          </div>
        )}

        {(backupJob || backupError) && (
          <div
            className={`rounded-lg border px-4 py-3 text-sm flex items-start gap-2.5 ${
              backupJob
                ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-200'
                : 'border-rose-500/30 bg-rose-500/10 text-rose-200'
            }`}
          >
            {backupJob ? (
              <CheckCircle2 className="w-4 h-4 text-cyan-400 shrink-0 mt-0.5" />
            ) : (
              <XCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
            )}
            <div>
              {backupJob ? (
                <span>
                  Backup job <span className="font-mono font-semibold">#{backupJob.id}</span>{' '}
                  queued (<span className="font-medium">{backupJob.status}</span>). Click Refresh
                  once completed to view the new snapshot.
                </span>
              ) : (
                <span>{backupError}</span>
              )}
            </div>
          </div>
        )}
      </section>

      {/* Split Layout: Snapshot History Table + Selected Snapshot Config & Compliance Panel */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left Column: Snapshot History Table */}
        <section className="lg:col-span-5 rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
          <div className="px-4 py-3.5 border-b border-slate-800 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-100 flex items-center gap-2">
              <FileText className="w-4 h-4 text-cyan-400" />
              Snapshot History
            </h2>
            <span className="text-xs text-slate-400">{snapshots.length} snapshots</span>
          </div>

          {snapshots.length === 0 ? (
            <div className="p-8 text-center text-sm text-slate-400">
              No configuration snapshots have been captured for this device yet.
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-slate-950/60 text-slate-400 uppercase tracking-wider border-b border-slate-800">
                  <tr>
                    <th className="px-3.5 py-2.5 font-medium">Timestamp & Hash</th>
                    <th className="px-3 py-2.5 font-medium">Delta</th>
                    <th className="px-3 py-2.5 font-medium">Status</th>
                    <th className="px-3.5 py-2.5 font-medium text-right">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/80">
                  {snapshots.map((snap) => {
                    const isSelected = snap.id === selectedSnapshotId;
                    const compareUrl = snap.previous_snapshot_id
                      ? `/diff?device=${encodeURIComponent(device.id)}&from=${encodeURIComponent(snap.previous_snapshot_id)}&to=${encodeURIComponent(snap.id)}`
                      : `/diff?device=${encodeURIComponent(device.id)}&to=${encodeURIComponent(snap.id)}`;

                    return (
                      <tr
                        key={snap.id}
                        className={`transition-colors ${
                          isSelected ? 'bg-cyan-500/10' : 'hover:bg-slate-800/40'
                        }`}
                      >
                        <td className="px-3.5 py-3 align-top">
                          <div className="text-slate-200 font-medium">
                            {formatTimestamp(snap.created_at)}
                          </div>
                          <div className="font-mono text-[11px] text-slate-400 mt-0.5">
                            {snap.sha256_hash.slice(0, 12)}
                          </div>
                        </td>
                        <td className="px-3 py-3 align-top whitespace-nowrap font-mono">
                          <span className="text-emerald-400">+{snap.lines_added}</span>
                          <span className="text-slate-500 mx-1">/</span>
                          <span className="text-rose-400">-{snap.lines_removed}</span>
                        </td>
                        <td className="px-3 py-3 align-top">
                          <ComplianceBadge status={snap.compliance_status} />
                        </td>
                        <td className="px-3.5 py-3 align-top text-right">
                          <div className="inline-flex items-center justify-end gap-1.5">
                            <button
                              type="button"
                              onClick={() => void loadSnapshot(snap.id)}
                              className={`inline-flex items-center gap-1 px-2 py-1 rounded border text-[11px] font-medium transition-colors ${
                                isSelected
                                  ? 'border-cyan-500/50 bg-cyan-500/20 text-cyan-200'
                                  : 'border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700'
                              }`}
                            >
                              <Eye className="w-3 h-3" />
                              View
                            </button>

                            <Link
                              to={compareUrl}
                              title="Compare snapshot in Diff Viewer"
                              className="inline-flex items-center gap-1 px-2 py-1 rounded border border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700 text-[11px] font-medium transition-colors"
                            >
                              <GitCompare className="w-3 h-3" />
                              Compare
                            </Link>

                            {canOperate && (
                              <a
                                href={api.snapshotDownloadUrl(snap.id)}
                                download
                                title="Download raw .cfg"
                                className="inline-flex items-center gap-1 px-2 py-1 rounded border border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700 text-[11px] font-medium transition-colors"
                              >
                                <Download className="w-3 h-3" />
                                .cfg
                              </a>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {/* Right Column: Selected Snapshot Config & Compliance Panel */}
        <section className="lg:col-span-7 space-y-5">
          {loadingSnapshot ? (
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-12 flex items-center justify-center text-slate-400">
              <RefreshCw className="w-5 h-5 animate-spin mr-2 text-cyan-400" />
              <span>Loading snapshot configuration...</span>
            </div>
          ) : snapshotError ? (
            <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-5 text-rose-200 flex items-start gap-3">
              <AlertTriangle className="w-5 h-5 text-rose-400 shrink-0 mt-0.5" />
              <div>
                <h3 className="font-semibold text-sm">Failed to load snapshot</h3>
                <p className="text-xs text-rose-300 mt-1">{snapshotError}</p>
              </div>
            </div>
          ) : !snapshotDetail ? (
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-12 text-center text-sm text-slate-400">
              Select a snapshot from the history table to inspect its compliance results and
              configuration.
            </div>
          ) : (
            <>
              {/* Redacted View Notice Banner */}
              {snapshotDetail.redacted && (
                <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 flex items-start gap-3 text-amber-200">
                  <Lock className="w-5 h-5 text-amber-400 shrink-0 mt-0.5" />
                  <div className="text-sm">
                    <div className="font-semibold">Redacted View</div>
                    <p className="text-xs text-amber-200/80 mt-0.5">
                      Line-preserving <span className="font-mono">[REDACTED]</span> secret scrubbing
                      is active for the Auditor role. Raw configuration downloads are disabled.
                    </p>
                  </div>
                </div>
              )}

              {/* Compliance Evaluation Breakdown */}
              <div className="rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
                <div className="px-4 py-3.5 border-b border-slate-800 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    {failingCount > 0 ? (
                      <ShieldAlert className="w-4 h-4 text-rose-400" />
                    ) : (
                      <ShieldCheck className="w-4 h-4 text-emerald-400" />
                    )}
                    <h2 className="text-sm font-semibold text-slate-100">
                      Compliance Evaluation
                    </h2>
                  </div>
                  <div className="flex items-center gap-2 text-xs">
                    <span className="text-slate-400">
                      {sortedResults.length} rules ({failingCount} failing)
                    </span>
                    <ComplianceBadge status={snapshotDetail.snapshot.compliance_status} />
                  </div>
                </div>

                {sortedResults.length === 0 ? (
                  <div className="p-4 text-xs text-slate-400">
                    No compliance rules were evaluated for this snapshot.
                  </div>
                ) : (
                  <div className="divide-y divide-slate-800/80 max-h-80 overflow-y-auto">
                    {sortedResults.map((result) => (
                      <div key={result.id} className="p-3.5 space-y-2">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2 min-w-0">
                            {result.passed ? (
                              <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />
                            ) : (
                              <XCircle className="w-4 h-4 text-rose-400 shrink-0" />
                            )}
                            <span className="text-sm font-medium text-slate-100 truncate">
                              {result.rule_name}
                            </span>
                            <span className="font-mono text-[11px] text-slate-400">
                              {result.rule_key}
                            </span>
                          </div>
                          <div className="flex items-center gap-2">
                            <SeverityBadge severity={result.severity} />
                            <span
                              className={`text-[11px] font-semibold uppercase ${
                                result.passed ? 'text-emerald-400' : 'text-rose-400'
                              }`}
                            >
                              {result.passed ? 'Pass' : 'Fail'}
                            </span>
                          </div>
                        </div>

                        {result.details.length > 0 && (
                          <div className="pl-6 space-y-1.5">
                            {result.details.map((cit, idx) => {
                              const citLine = cit.line;
                              return (
                                <div
                                  key={`${result.id}-${idx}`}
                                  className="rounded-lg border border-slate-800 bg-slate-950/70 px-3 py-2 text-xs space-y-1"
                                >
                                  <div className="flex flex-wrap items-center gap-2">
                                    {cit.section && (
                                      <span className="font-mono text-[11px] px-1.5 py-0.5 rounded bg-slate-800 text-cyan-300">
                                        {cit.section}
                                      </span>
                                    )}
                                    {typeof citLine === 'number' && citLine > 0 && (
                                      <button
                                        type="button"
                                        onClick={() => jumpToLine(citLine)}
                                        className="font-mono text-[11px] px-1.5 py-0.5 rounded border border-rose-500/40 bg-rose-500/15 text-rose-300 hover:bg-rose-500/25 transition-colors cursor-pointer"
                                      >
                                        Line {citLine}
                                      </button>
                                    )}
                                    <span className="text-slate-200">{cit.message}</span>
                                  </div>
                                  {cit.snippet && (
                                    <pre className="font-mono text-[11px] text-slate-400 overflow-x-auto whitespace-pre-wrap">
                                      {cit.snippet}
                                    </pre>
                                  )}
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Line-Numbered Configuration Viewer */}
              <div className="rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
                <div className="px-4 py-3 border-b border-slate-800 flex flex-wrap items-center justify-between gap-2">
                  <div className="space-y-0.5">
                    <h2 className="text-sm font-semibold text-slate-100">Configuration</h2>
                    <div className="text-[11px] text-slate-400 flex flex-wrap items-center gap-3">
                      <span className="font-mono">
                        SHA: {snapshotDetail.snapshot.sha256_hash.slice(0, 12)}
                      </span>
                      <span>{snapshotDetail.snapshot.line_count} lines</span>
                      <span>{formatBytes(snapshotDetail.snapshot.raw_size_bytes)}</span>
                      <span>{formatTimestamp(snapshotDetail.snapshot.created_at)}</span>
                    </div>
                  </div>

                  {canOperate && (
                    <a
                      href={api.snapshotDownloadUrl(snapshotDetail.snapshot.id)}
                      download
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-700 bg-slate-800 hover:bg-slate-700 text-xs font-medium text-slate-200 transition-colors"
                    >
                      <Download className="w-3.5 h-3.5" />
                      Download .cfg
                    </a>
                  )}
                </div>

                <div className="max-h-[640px] overflow-auto bg-slate-950 font-mono text-xs leading-6">
                  <div className="min-w-max py-2">
                    {configLines.map((lineText, idx) => {
                      const lineNum = idx + 1;
                      const isFocused = highlightedLine === lineNum;
                      const citations = failingLineCitations.get(lineNum);
                      const isFailingLine = Boolean(citations && citations.length > 0);

                      return (
                        <div
                          key={lineNum}
                          ref={(el) => {
                            if (el) {
                              lineRefs.current.set(lineNum, el);
                            } else {
                              lineRefs.current.delete(lineNum);
                            }
                          }}
                          title={
                            citations
                              ?.map((c) => `${c.ruleName}: ${c.citation.message}`)
                              .join(' | ')
                          }
                          className={`flex items-stretch px-3 border-l-2 transition-colors ${
                            isFocused
                              ? 'bg-amber-500/20 border-amber-400'
                              : isFailingLine
                                ? 'bg-rose-500/10 border-rose-500/70'
                                : 'border-transparent hover:bg-slate-900/80'
                          }`}
                        >
                          <span
                            className={`w-12 shrink-0 pr-4 text-right select-none ${
                              isFocused
                                ? 'text-amber-300 font-semibold'
                                : isFailingLine
                                  ? 'text-rose-400 font-semibold'
                                  : 'text-slate-600'
                            }`}
                          >
                            {lineNum}
                          </span>
                          <span className="text-slate-200 whitespace-pre pr-4">
                            {lineText.length > 0 ? lineText : ' '}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </div>
            </>
          )}
        </section>
      </div>
    </div>
  );
}
