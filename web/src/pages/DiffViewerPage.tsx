import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import ReactDiffViewer from 'react-diff-viewer-continued';
import {
  AlertTriangle,
  ArrowLeftRight,
  Columns,
  GitCompare,
  List,
  Lock,
  RefreshCw,
  Router,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { DeviceDTO, SnapshotDiffResponse, SnapshotMetaDTO } from '../api/types';
import { ComplianceBadge, vendorLabel } from '../components/Badges';

function formatTimestamp(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString();
}

function formatSnapshotOption(snap: SnapshotMetaDTO): string {
  return `${formatTimestamp(snap.created_at)} — ${snap.sha256_hash.slice(0, 12)} (${snap.line_count} lines)`;
}

function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return fallback;
}

export function DiffViewerPage() {
  const [searchParams, setSearchParams] = useSearchParams();

  const paramDevice = searchParams.get('device') ?? '';
  const paramFrom = searchParams.get('from') ?? '';
  const paramTo = searchParams.get('to') ?? '';

  const [devices, setDevices] = useState<DeviceDTO[]>([]);
  const [loadingDevices, setLoadingDevices] = useState(true);
  const [devicesError, setDevicesError] = useState<string | null>(null);

  const [selectedDeviceId, setSelectedDeviceId] = useState(paramDevice);
  const [snapshots, setSnapshots] = useState<SnapshotMetaDTO[]>([]);
  const [loadingSnapshots, setLoadingSnapshots] = useState(false);
  const [snapshotsError, setSnapshotsError] = useState<string | null>(null);

  const [fromId, setFromId] = useState(paramFrom);
  const [toId, setToId] = useState(paramTo);
  const [splitView, setSplitView] = useState(true);

  const [diff, setDiff] = useState<SnapshotDiffResponse | null>(null);
  const [loadingDiff, setLoadingDiff] = useState(false);
  const [diffError, setDiffError] = useState<string | null>(null);

  const selectionRef = useRef({ fromId, toId, paramFrom });
  selectionRef.current = { fromId, toId, paramFrom };

  // Keep local selection aligned if URL query params change externally (e.g., navigation links)
  useEffect(() => {
    if (paramDevice) {
      setSelectedDeviceId(paramDevice);
    }
    setFromId(paramFrom);
    setToId(paramTo);
  }, [paramDevice, paramFrom, paramTo]);

  const syncSearchParams = (deviceId: string, nextFrom: string, nextTo: string) => {
    const next = new URLSearchParams();
    if (deviceId) next.set('device', deviceId);
    if (nextFrom) next.set('from', nextFrom);
    if (nextTo) next.set('to', nextTo);
    setSearchParams(next, { replace: true });
  };

  // Load device list
  useEffect(() => {
    let cancelled = false;
    setLoadingDevices(true);
    setDevicesError(null);

    api
      .listDevices({ limit: 200 })
      .then((res) => {
        if (cancelled) return;
        setDevices(res.items);
        if (!paramDevice && res.items.length > 0) {
          const first = res.items[0];
          if (first) {
            setSelectedDeviceId(first.id);
          }
        }
      })
      .catch((err) => {
        if (cancelled) return;
        setDevicesError(errorMessage(err, 'Failed to load devices'));
      })
      .finally(() => {
        if (!cancelled) setLoadingDevices(false);
      });

    return () => {
      cancelled = true;
    };
  }, [paramDevice]);

  // Load snapshots when selected device changes
  useEffect(() => {
    if (!selectedDeviceId) {
      setSnapshots([]);
      return;
    }

    let cancelled = false;
    setLoadingSnapshots(true);
    setSnapshotsError(null);

    api
      .listDeviceSnapshots(selectedDeviceId, 100, 0)
      .then((res) => {
        if (cancelled) return;
        const items = res.items;
        setSnapshots(items);

        const validIds = new Set(items.map((s) => s.id));
        const { fromId: curFrom, toId: curTo, paramFrom: curParamFrom } = selectionRef.current;
        const hasValidTo = curTo !== '' && validIds.has(curTo);
        const hasValidFrom = curFrom !== '' && validIds.has(curFrom);

        if (hasValidTo || hasValidFrom) {
          // Preserve URL-selected snapshots; if only `to` is provided, auto-fill `from` if previous exists
          const resolvedTo = hasValidTo ? curTo : '';
          let resolvedFrom = hasValidFrom ? curFrom : '';
          if (!resolvedFrom && resolvedTo && !curParamFrom) {
            const toSnap = items.find((s) => s.id === resolvedTo);
            if (toSnap?.previous_snapshot_id && validIds.has(toSnap.previous_snapshot_id)) {
              resolvedFrom = toSnap.previous_snapshot_id;
            }
          }
          setFromId(resolvedFrom);
          setToId(resolvedTo);
        } else {
          // Default selection when picking a device without preset snapshot params
          const latest = items[0];
          const second = items[1];
          if (latest && second) {
            const defaultFrom =
              latest.previous_snapshot_id && validIds.has(latest.previous_snapshot_id)
                ? latest.previous_snapshot_id
                : second.id;
            setFromId(defaultFrom);
            setToId(latest.id);
          } else if (latest) {
            setFromId('');
            setToId(latest.id);
          } else {
            setFromId('');
            setToId('');
          }
        }
      })
      .catch((err) => {
        if (cancelled) return;
        setSnapshots([]);
        setSnapshotsError(errorMessage(err, 'Failed to load device snapshots'));
      })
      .finally(() => {
        if (!cancelled) setLoadingSnapshots(false);
      });

    return () => {
      cancelled = true;
    };
  }, [selectedDeviceId]);

  // Fetch diff whenever both snapshots are chosen
  useEffect(() => {
    if (!fromId || !toId) {
      setDiff(null);
      setDiffError(null);
      return;
    }

    let cancelled = false;
    setLoadingDiff(true);
    setDiffError(null);

    api
      .diffSnapshots(fromId, toId)
      .then((res) => {
        if (cancelled) return;
        setDiff(res);
      })
      .catch((err) => {
        if (cancelled) return;
        setDiff(null);
        setDiffError(errorMessage(err, 'Failed to compute snapshot diff'));
      })
      .finally(() => {
        if (!cancelled) setLoadingDiff(false);
      });

    return () => {
      cancelled = true;
    };
  }, [fromId, toId]);

  const selectedDevice = useMemo(
    () => devices.find((d) => d.id === selectedDeviceId) ?? null,
    [devices, selectedDeviceId],
  );

  const handleDeviceChange = (nextDeviceId: string) => {
    setSelectedDeviceId(nextDeviceId);
    setFromId('');
    setToId('');
    setDiff(null);
    syncSearchParams(nextDeviceId, '', '');
  };

  const handleFromChange = (nextFrom: string) => {
    setFromId(nextFrom);
    syncSearchParams(selectedDeviceId, nextFrom, toId);
  };

  const handleToChange = (nextTo: string) => {
    setToId(nextTo);
    syncSearchParams(selectedDeviceId, fromId, nextTo);
  };

  const handleSwap = () => {
    if (!fromId && !toId) return;
    const nextFrom = toId;
    const nextTo = fromId;
    setFromId(nextFrom);
    setToId(nextTo);
    syncSearchParams(selectedDeviceId, nextFrom, nextTo);
  };

  const leftTitle = diff
    ? `Snapshot A · ${diff.from_snapshot.sha256_hash.slice(0, 12)} (${formatTimestamp(diff.from_snapshot.created_at)})`
    : 'Snapshot A';
  const rightTitle = diff
    ? `Snapshot B · ${diff.to_snapshot.sha256_hash.slice(0, 12)} (${formatTimestamp(diff.to_snapshot.created_at)})`
    : 'Snapshot B';

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100 flex items-center gap-2.5">
            <GitCompare className="w-6 h-6 text-cyan-400" />
            Config Diff Viewer
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Compare stored device configuration snapshots side-by-side or in unified mode.
          </p>
        </div>

        {/* Split / Unified Toggle */}
        <div className="inline-flex rounded-lg border border-slate-700 bg-slate-900 p-1 self-start">
          <button
            type="button"
            onClick={() => setSplitView(true)}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium transition-colors ${
              splitView
                ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/30'
                : 'text-slate-400 hover:text-slate-200 border border-transparent'
            }`}
          >
            <Columns className="w-3.5 h-3.5" />
            Split
          </button>
          <button
            type="button"
            onClick={() => setSplitView(false)}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium transition-colors ${
              !splitView
                ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/30'
                : 'text-slate-400 hover:text-slate-200 border border-transparent'
            }`}
          >
            <List className="w-3.5 h-3.5" />
            Unified
          </button>
        </div>
      </div>

      {/* Selector Controls */}
      <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-4">
        {devicesError && (
          <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-sm text-rose-200 flex items-center gap-2">
            <AlertTriangle className="w-4 h-4 text-rose-400 shrink-0" />
            <span>{devicesError}</span>
          </div>
        )}

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 items-end">
          {/* Device Selector */}
          <div className="lg:col-span-4 space-y-1.5">
            <label
              htmlFor="diff-device-select"
              className="block text-xs font-medium text-slate-400 uppercase tracking-wider"
            >
              Device
            </label>
            <div className="flex items-center gap-2">
              <select
                id="diff-device-select"
                value={selectedDeviceId}
                onChange={(e) => handleDeviceChange(e.target.value)}
                disabled={loadingDevices}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500 disabled:opacity-50"
              >
                <option value="">
                  {loadingDevices ? 'Loading devices...' : 'Select a device...'}
                </option>
                {devices.map((dev) => (
                  <option key={dev.id} value={dev.id}>
                    {dev.name} ({dev.host}) — {vendorLabel(dev.vendor)}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {/* Snapshot A (from) */}
          <div className="lg:col-span-3 space-y-1.5">
            <label
              htmlFor="diff-from-select"
              className="block text-xs font-medium text-slate-400 uppercase tracking-wider"
            >
              Snapshot A (From)
            </label>
            <select
              id="diff-from-select"
              value={fromId}
              onChange={(e) => handleFromChange(e.target.value)}
              disabled={!selectedDeviceId || loadingSnapshots}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500 disabled:opacity-50"
            >
              <option value="">
                {loadingSnapshots ? 'Loading snapshots...' : 'Select Snapshot A...'}
              </option>
              {snapshots.map((snap) => (
                <option key={snap.id} value={snap.id}>
                  {formatSnapshotOption(snap)}
                </option>
              ))}
            </select>
          </div>

          {/* Swap Button */}
          <div className="lg:col-span-1 flex justify-center">
            <button
              type="button"
              onClick={handleSwap}
              disabled={!fromId && !toId}
              title="Swap Snapshot A and Snapshot B"
              className="w-full lg:w-auto inline-flex items-center justify-center p-2 rounded-lg border border-slate-700 bg-slate-800 text-slate-300 hover:bg-slate-700 hover:text-white disabled:opacity-40 transition-colors"
            >
              <ArrowLeftRight className="w-4 h-4" />
            </button>
          </div>

          {/* Snapshot B (to) */}
          <div className="lg:col-span-4 space-y-1.5">
            <label
              htmlFor="diff-to-select"
              className="block text-xs font-medium text-slate-400 uppercase tracking-wider"
            >
              Snapshot B (To)
            </label>
            <select
              id="diff-to-select"
              value={toId}
              onChange={(e) => handleToChange(e.target.value)}
              disabled={!selectedDeviceId || loadingSnapshots}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500 disabled:opacity-50"
            >
              <option value="">
                {loadingSnapshots ? 'Loading snapshots...' : 'Select Snapshot B...'}
              </option>
              {snapshots.map((snap) => (
                <option key={snap.id} value={snap.id}>
                  {formatSnapshotOption(snap)}
                </option>
              ))}
            </select>
          </div>
        </div>

        {selectedDevice && (
          <div className="pt-1 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400 border-t border-slate-800/80">
            <div className="flex items-center gap-2">
              <Router className="w-3.5 h-3.5 text-cyan-400" />
              <Link
                to={`/devices/${selectedDevice.id}`}
                className="text-cyan-300 hover:underline font-medium"
              >
                {selectedDevice.name}
              </Link>
              <span className="font-mono text-slate-400">
                ({selectedDevice.host}:{selectedDevice.port})
              </span>
              <ComplianceBadge status={selectedDevice.compliance_status} />
            </div>
            <span>{snapshots.length} available snapshots</span>
          </div>
        )}

        {snapshotsError && (
          <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-sm text-rose-200 flex items-center gap-2">
            <AlertTriangle className="w-4 h-4 text-rose-400 shrink-0" />
            <span>{snapshotsError}</span>
          </div>
        )}
      </section>

      {/* Diff Output */}
      {loadingDiff ? (
        <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-14 flex items-center justify-center text-slate-400">
          <RefreshCw className="w-5 h-5 animate-spin mr-2 text-cyan-400" />
          <span>Computing configuration diff...</span>
        </div>
      ) : diffError ? (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-5 text-rose-200 flex items-start gap-3">
          <AlertTriangle className="w-5 h-5 text-rose-400 shrink-0 mt-0.5" />
          <div>
            <h2 className="font-semibold text-sm">Unable to load diff</h2>
            <p className="text-xs text-rose-300 mt-1">{diffError}</p>
          </div>
        </div>
      ) : !fromId || !toId ? (
        <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-12 text-center text-sm text-slate-400">
          {selectedDeviceId && snapshots.length < 2
            ? 'At least two snapshots are needed to compare differences for this device.'
            : 'Select both Snapshot A (From) and Snapshot B (To) to view the configuration diff.'}
        </div>
      ) : diff ? (
        <div className="space-y-4">
          {/* Auditor Redaction Notice */}
          {diff.redacted && (
            <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 flex items-start gap-3 text-amber-200">
              <Lock className="w-5 h-5 text-amber-400 shrink-0 mt-0.5" />
              <div className="text-sm">
                <div className="font-semibold">Redacted for Auditor</div>
                <p className="text-xs text-amber-200/80 mt-0.5">
                  Line-preserving <span className="font-mono">[REDACTED]</span> secret scrubbing is
                  applied to both snapshot texts for the Auditor role.
                </p>
              </div>
            </div>
          )}

          {/* Summary Bar */}
          <div className="rounded-xl border border-slate-800 bg-slate-900/70 px-4 py-3 flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-3 text-xs">
              <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border border-slate-700 bg-slate-950 font-mono font-semibold">
                <span className="text-emerald-400">+{diff.lines_added}</span>
                <span className="text-slate-500">/</span>
                <span className="text-rose-400">-{diff.lines_removed}</span>
              </span>

              {diff.from_text === diff.to_text && (
                <span className="text-slate-400">No textual differences between selected snapshots.</span>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-3 text-xs text-slate-300">
              <div className="flex items-center gap-1.5">
                <span className="text-slate-400">From:</span>
                <span className="font-mono">{diff.from_snapshot.sha256_hash.slice(0, 12)}</span>
                <ComplianceBadge status={diff.from_snapshot.compliance_status} />
              </div>
              <span className="text-slate-600">→</span>
              <div className="flex items-center gap-1.5">
                <span className="text-slate-400">To:</span>
                <span className="font-mono">{diff.to_snapshot.sha256_hash.slice(0, 12)}</span>
                <ComplianceBadge status={diff.to_snapshot.compliance_status} />
              </div>
            </div>
          </div>

          {/* React Diff Viewer */}
          <div className="rounded-xl border border-slate-800 overflow-hidden bg-slate-950 text-xs">
            <ReactDiffViewer
              oldValue={diff.from_text}
              newValue={diff.to_text}
              splitView={splitView}
              useDarkTheme={true}
              leftTitle={leftTitle}
              rightTitle={rightTitle}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}
