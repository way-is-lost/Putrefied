import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { Activity, Check, Copy, Download, Play, Search, Terminal } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type {
  DeviceDTO,
  ReachabilityResponse,
  SnapshotDetailDTO,
  SnapshotMetaDTO,
  TestSSHResponse,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { ComplianceIndicator, SeverityTag } from '../components/Status';
import { formatBytes, formatTimestamp, vendorLabel } from '../lib/format';
import { Button, EmptyState, ErrorBanner, Input, PageHeader } from '../components/ui';

export function DeviceDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { hasRole } = useAuth();
  const canOperate = hasRole('admin', 'operator');
  const isAuditor = hasRole('auditor');

  const [device, setDevice] = useState<DeviceDTO | null>(null);
  const [snapshots, setSnapshots] = useState<SnapshotMetaDTO[]>([]);
  const [selectedSnapId, setSelectedSnapId] = useState<string | null>(null);
  const [snapDetail, setSnapDetail] = useState<SnapshotDetailDTO | null>(null);
  const [configFilter, setConfigFilter] = useState('');
  const [copied, setCopied] = useState(false);
  const [sshRes, setSshRes] = useState<TestSSHResponse | null>(null);
  const [testingSSH, setTestingSSH] = useState(false);
  const [reach, setReach] = useState<ReachabilityResponse | null>(null);
  const [probing, setProbing] = useState(false);
  const [backingUp, setBackingUp] = useState(false);
  const [labEnabled, setLabEnabled] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadOverview = useCallback(async () => {
    if (!id) return;
    try {
      const [dev, snaps] = await Promise.all([
        api.getDevice(id),
        api.listDeviceSnapshots(id, 50, 0),
      ]);
      setDevice(dev);
      setSnapshots(snaps.items);
      const firstSnap = snaps.items[0];
      if (firstSnap && !selectedSnapId) {
        setSelectedSnapId(firstSnap.id);
      }
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load device');
    }
  }, [id, selectedSnapId]);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  useEffect(() => {
    if (!selectedSnapId) return;
    api
      .getSnapshot(selectedSnapId)
      .then((detail) => setSnapDetail(detail))
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load snapshot'));
  }, [selectedSnapId]);

  const configLines = useMemo(() => {
    if (!snapDetail) return [];
    const lines = snapDetail.config_text.split('\n');
    const q = configFilter.trim().toLowerCase();
    return lines
      .map((text, idx) => ({ line: idx + 1, text }))
      .filter((row) => !q || row.text.toLowerCase().includes(q));
  }, [snapDetail, configFilter]);

  const isAdmin = hasRole('admin');
  useEffect(() => {
    if (!isAdmin) return;
    api
      .labStatus()
      .then((res) => setLabEnabled(res.enabled))
      .catch(() => setLabEnabled(false));
  }, [isAdmin]);

  async function handleReachability() {
    if (!id) return;
    setProbing(true);
    try {
      setReach(await api.reachability(id));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Reachability check failed');
    } finally {
      setProbing(false);
    }
  }

  async function handleScenario(scenario: 'telnet' | 'restore') {
    try {
      await api.labScenario(scenario);
      setNotice(
        scenario === 'telnet'
          ? 'Simulated router now allows Telnet. Run Backup Now to detect it.'
          : 'Simulated router is back to SSH only. Run Backup Now to confirm.',
      );
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Lab scenario failed');
    }
  }

  async function handleTestSSH() {
    if (!id) return;
    setTestingSSH(true);
    try {
      const res = await api.testSSH(id);
      setSshRes(res);
    } catch (err) {
      setSshRes({
        success: false,
        duration_ms: 0,
        message: err instanceof ApiError ? err.message : 'SSH check failed',
      });
    } finally {
      setTestingSSH(false);
    }
  }

  async function handleBackupNow() {
    if (!id) return;
    setNotice(null);
    setError(null);
    setBackingUp(true);
    try {
      const job = await api.triggerBackup(id);
      setNotice(`Backup running (job #${job.id})...`);
      for (let i = 0; i < 60; i++) {
        await new Promise((resolve) => window.setTimeout(resolve, 1000));
        const current = await api.getJob(job.id);
        if (current.status === 'succeeded') {
          setNotice(current.changed ? 'Change detected: new snapshot saved.' : 'Backup finished: no config change.');
          if (current.snapshot_id) setSelectedSnapId(current.snapshot_id);
          await loadOverview();
          return;
        }
        if (current.status === 'failed' || current.error_code) {
          setNotice(null);
          const retry = current.status === 'queued' ? ' (will retry automatically)' : '';
          setError(`Backup failed: ${current.error_message || current.error_code}${retry}`);
          return;
        }
      }
      setNotice(`Job #${job.id} is still running. Follow it on the Jobs page.`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Backup failed');
    } finally {
      setBackingUp(false);
    }
  }

  async function handleCopyConfig() {
    if (!snapDetail) return;
    await navigator.clipboard.writeText(snapDetail.config_text);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title={
          <span className="flex items-center gap-2">
            <Link to="/devices" className="text-[var(--fg-muted)] hover:text-[var(--fg)] font-normal">
              Devices
            </Link>
            <span className="text-[var(--fg-muted)]">/</span>
            <span>{device ? device.name : id}</span>
          </span>
        }
        meta={
          device ? (
            <span className="font-mono text-[12px] tabular-nums">
              {device.host}:{device.port} · {vendorLabel(device.vendor)}
            </span>
          ) : null
        }
        actions={
          canOperate && device ? (
            <>
              {labEnabled && device.name === 'edge-cisco' && (
                <>
                  <Button variant="secondary" size="sm" onClick={() => void handleScenario('telnet')}>
                    Lab: enable Telnet
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => void handleScenario('restore')}>
                    Lab: restore SSH
                  </Button>
                </>
              )}
              <Button variant="secondary" size="sm" onClick={handleReachability} disabled={probing}>
                <Activity size={13} strokeWidth={1.6} />
                <span>{probing ? 'Probing...' : 'Reachability'}</span>
              </Button>
              <Button variant="secondary" size="sm" onClick={handleTestSSH} disabled={testingSSH}>
                <Terminal size={13} strokeWidth={1.6} />
                <span>{testingSSH ? 'Testing...' : 'Test SSH'}</span>
              </Button>
              <Button variant="primary" size="sm" onClick={handleBackupNow} disabled={backingUp}>
                <Play size={13} strokeWidth={1.6} />
                <span>{backingUp ? 'Backing up...' : 'Backup Now'}</span>
              </Button>
            </>
          ) : null
        }
      />

      {device && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2 border-b border-[var(--border)] bg-[var(--bg-rail)] px-5 py-2 text-[12px] text-[var(--fg-secondary)]">
          <div>
            <span className="text-[var(--fg-muted)] mr-1.5">Credential</span>
            <span>{device.credential_profile_name || device.credential_profile_id}</span>
          </div>
          <div>
            <span className="text-[var(--fg-muted)] mr-1.5">Interval</span>
            <span className="font-mono tabular-nums">{device.poll_interval_seconds}s</span>
          </div>
          <div>
            <span className="text-[var(--fg-muted)] mr-1.5">Last Poll</span>
            <span className="font-mono tabular-nums">{formatTimestamp(device.last_polled_at)}</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className="text-[var(--fg-muted)]">Compliance</span>
            <ComplianceIndicator status={device.compliance_status} />
          </div>
          {reach && (
            <span
              className="font-mono text-[12px] tabular-nums"
              style={{ color: reach.reachable ? 'var(--ok)' : 'var(--err)' }}
            >
              {reach.reachable
                ? `TCP ${reach.received}/${reach.sent}, loss ${reach.loss_percent.toFixed(0)}%, avg RTT ${reach.avg_rtt_ms.toFixed(2)}ms${reach.ssh_banner ? `, ${reach.ssh_banner}` : ''}`
                : `Unreachable: ${reach.error ?? 'no response'}`}
            </span>
          )}
          {sshRes && (
            <span
              className="font-mono text-[12px] tabular-nums"
              style={{ color: sshRes.success ? 'var(--ok)' : 'var(--err)' }}
            >
              {sshRes.success ? `SSH OK (${sshRes.duration_ms}ms)` : sshRes.message}
            </span>
          )}
        </div>
      )}

      <div className="flex-1 space-y-4 p-5">
        {error && <ErrorBanner message={error} />}
        {notice && (
          <div className="rounded border border-[var(--border)] bg-[var(--bg-rail)] px-3 py-2 text-[12px] text-[var(--fg-secondary)]">
            {notice}
          </div>
        )}

        <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
          <div className="border-b border-[var(--border)] bg-[var(--bg-rail)] px-3.5 py-2 text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
            Snapshots ({snapshots.length})
          </div>
          {snapshots.length === 0 ? (
            <EmptyState message="No snapshots captured yet." />
          ) : (
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Captured</th>
                    <th>SHA-256</th>
                    <th>Lines</th>
                    <th>Delta</th>
                    <th>Size</th>
                    <th>Compliance</th>
                    <th className="text-right">Diff</th>
                  </tr>
                </thead>
                <tbody>
                  {snapshots.map((s) => {
                    const selected = s.id === selectedSnapId;
                    return (
                      <tr
                        key={s.id}
                        onClick={() => setSelectedSnapId(s.id)}
                        className="cursor-pointer"
                        style={selected ? { backgroundColor: 'var(--accent-tint)' } : undefined}
                      >
                        <td className="font-mono text-[12px] tabular-nums">
                          {formatTimestamp(s.created_at)}
                        </td>
                        <td className="font-mono text-[12px] text-[var(--fg-muted)]">
                          {s.sha256_hash.slice(0, 12)}
                        </td>
                        <td className="font-mono text-[12px] tabular-nums">{s.line_count}</td>
                        <td className="font-mono text-[12px] tabular-nums">
                          {s.lines_added > 0 || s.lines_removed > 0 ? (
                            <span>
                              <span style={{ color: 'var(--ok)' }}>+{s.lines_added}</span>{' '}
                              <span style={{ color: 'var(--err)' }}>-{s.lines_removed}</span>
                            </span>
                          ) : (
                            <span className="text-[var(--fg-muted)]">0</span>
                          )}
                        </td>
                        <td className="font-mono text-[12px] text-[var(--fg-secondary)] tabular-nums">
                          {formatBytes(s.raw_size_bytes)}
                        </td>
                        <td>
                          <ComplianceIndicator status={s.compliance_status} />
                        </td>
                        <td className="text-right" onClick={(e) => e.stopPropagation()}>
                          {s.previous_snapshot_id ? (
                            <Link
                              to={`/diff?device=${device?.id ?? ''}&from=${s.previous_snapshot_id}&to=${s.id}`}
                              className="text-[12px] font-medium text-[var(--fg)] underline decoration-[var(--border)] underline-offset-2 hover:decoration-[var(--fg)]"
                            >
                              Compare
                            </Link>
                          ) : (
                            <span className="text-[11px] text-[var(--fg-muted)]">Initial</span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {snapDetail && (
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
            <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)] xl:col-span-8">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] bg-[var(--bg-rail)] px-3.5 py-2">
                <div className="flex items-center gap-2.5">
                  <span className="text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
                    Configuration
                  </span>
                  {snapDetail.redacted && (
                    <span
                      className="rounded px-1.5 py-0.5 text-[11px] font-medium"
                      style={{
                        color: 'var(--warn)',
                        backgroundColor: 'var(--warn-tint)',
                      }}
                    >
                      Redacted view
                    </span>
                  )}
                </div>

                <div className="flex items-center gap-2">
                  <div className="relative w-48">
                    <Search
                      size={12}
                      strokeWidth={1.6}
                      className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-[var(--fg-muted)]"
                    />
                    <Input
                      type="text"
                      value={configFilter}
                      onChange={(e) => setConfigFilter(e.target.value)}
                      placeholder="Filter lines..."
                      className="h-[26px] pl-7 text-[12px]"
                    />
                  </div>
                  <Button variant="secondary" size="xs" onClick={handleCopyConfig}>
                    {copied ? <Check size={12} /> : <Copy size={12} />}
                    <span>{copied ? 'Copied' : 'Copy'}</span>
                  </Button>
                  {!isAuditor && !snapDetail.redacted && (
                    <a
                      href={api.snapshotDownloadUrl(snapDetail.snapshot.id)}
                      className="inline-flex h-[26px] items-center gap-1 rounded border border-[var(--border)] bg-[var(--bg-surface)] px-2 text-[12px] font-medium text-[var(--fg)] hover:bg-[var(--bg-hover)]"
                    >
                      <Download size={12} strokeWidth={1.6} />
                      <span>Download .cfg</span>
                    </a>
                  )}
                </div>
              </div>

              <div className="max-h-[560px] overflow-auto bg-[var(--bg-inset)] font-mono text-[12px] leading-[1.55]">
                <table className="w-full border-collapse">
                  <tbody>
                    {configLines.map((row) => (
                      <tr key={row.line} className="hover:bg-[var(--bg-hover)]">
                        <td className="w-12 select-none border-r border-[var(--border-subtle)] px-2.5 text-right text-[var(--fg-muted)] tabular-nums">
                          {row.line}
                        </td>
                        <td className="whitespace-pre px-3 text-[var(--fg)]">{row.text}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>

            <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)] xl:col-span-4">
              <div className="border-b border-[var(--border)] bg-[var(--bg-rail)] px-3.5 py-2 text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
                Compliance Checks ({snapDetail.compliance_results.length})
              </div>
              {snapDetail.compliance_results.length === 0 ? (
                <EmptyState message="No compliance rules evaluated." />
              ) : (
                <div className="divide-y divide-[var(--border-subtle)]">
                  {snapDetail.compliance_results.map((res) => (
                    <div key={res.id} className="space-y-1.5 px-3.5 py-2.5">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span
                              className="h-1.5 w-1.5 rounded-full shrink-0"
                              style={{ backgroundColor: res.passed ? 'var(--ok)' : 'var(--err)' }}
                            />
                            <span className="truncate text-[13px] font-medium text-[var(--fg)]">
                              {res.rule_name}
                            </span>
                          </div>
                          <div className="font-mono text-[11px] text-[var(--fg-muted)]">
                            {res.rule_key}
                          </div>
                        </div>
                        <SeverityTag severity={res.severity} />
                      </div>
                      {res.details.map((cit, i) => (
                        <div
                          key={i}
                          className="rounded bg-[var(--bg-inset)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--fg-secondary)]"
                        >
                          {cit.section && <span className="text-[var(--fg-muted)]">[{cit.section}] </span>}
                          {cit.line ? <span className="text-[var(--fg-muted)]">L{cit.line}: </span> : null}
                          <span>{cit.message}</span>
                        </div>
                      ))}
                    </div>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}
      </div>
    </div>
  );
}
