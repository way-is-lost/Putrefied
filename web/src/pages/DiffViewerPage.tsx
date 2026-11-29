import { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import ReactDiffViewer, { DiffMethod } from 'react-diff-viewer-continued';
import { api } from '../api/client';
import type { DeviceDTO, SnapshotDiffResponse, SnapshotMetaDTO } from '../api/types';
import { formatTimestamp } from '../lib/format';
import { Button, EmptyState, ErrorBanner, PageHeader, Select } from '../components/ui';
import { useTheme } from '../theme/ThemeContext';

export function DiffViewerPage() {
  const { resolvedTheme } = useTheme();
  const [searchParams, setSearchParams] = useSearchParams();
  const [devices, setDevices] = useState<DeviceDTO[]>([]);
  const [selectedDevice, setSelectedDevice] = useState(searchParams.get('device') ?? '');
  const [snapshots, setSnapshots] = useState<SnapshotMetaDTO[]>([]);
  const [fromId, setFromId] = useState(searchParams.get('from') ?? '');
  const [toId, setToId] = useState(searchParams.get('to') ?? '');
  const [splitView, setSplitView] = useState(true);
  const [diff, setDiff] = useState<SnapshotDiffResponse | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listDevices({ limit: 200 })
      .then((res) => {
        setDevices(res.items);
        const firstDev = res.items[0];
        if (!selectedDevice && firstDev) {
          setSelectedDevice(firstDev.id);
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load devices'));
  }, [selectedDevice]);

  useEffect(() => {
    if (!selectedDevice) return;
    api
      .listDeviceSnapshots(selectedDevice, 50, 0)
      .then((res) => {
        setSnapshots(res.items);
        const latest = res.items[0];
        const previous = res.items[1];
        if (latest && previous && (!fromId || !toId)) {
          setToId(latest.id);
          setFromId(previous.id);
        } else if (latest && res.items.length === 1) {
          setToId(latest.id);
          setFromId(latest.id);
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load snapshots'));
  }, [selectedDevice, fromId, toId]);

  useEffect(() => {
    if (!fromId || !toId) return;
    api
      .diffSnapshots(fromId, toId)
      .then((res) => {
        setDiff(res);
        setError(null);
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Diff failed'));
  }, [fromId, toId]);

  const diffStyles = useMemo(() => {
    const p = resolvedTheme.palette;
    return {
      variables: {
        dark: {
          diffViewerBackground: p.inset,
          diffViewerColor: p.fg,
          addedBackground: p.diffAddedBg,
          addedColor: p.fg,
          removedBackground: p.diffRemovedBg,
          removedColor: p.fg,
          wordAddedBackground: p.diffAddedGutterBg,
          wordRemovedBackground: p.diffRemovedGutterBg,
          addedGutterBackground: p.diffAddedGutterBg,
          removedGutterBackground: p.diffRemovedGutterBg,
          gutterBackground: p.rail,
          gutterBackgroundDark: p.rail,
          highlightBackground: p.diffHighlightBg,
          highlightGutterBackground: p.diffHighlightBg,
          codeFoldGutterBackground: p.rail,
          codeFoldBackground: p.surface,
          emptyLineBackground: p.inset,
          gutterColor: p.fgMuted,
          addedGutterColor: p.ok,
          removedGutterColor: p.err,
          codeFoldContentColor: p.fgSecondary,
          diffViewerTitleBackground: p.rail,
          diffViewerTitleColor: p.fg,
          diffViewerTitleBorderColor: p.border,
        },
        light: {
          diffViewerBackground: p.inset,
          diffViewerColor: p.fg,
          addedBackground: p.diffAddedBg,
          addedColor: p.fg,
          removedBackground: p.diffRemovedBg,
          removedColor: p.fg,
          wordAddedBackground: p.diffAddedGutterBg,
          wordRemovedBackground: p.diffRemovedGutterBg,
          addedGutterBackground: p.diffAddedGutterBg,
          removedGutterBackground: p.diffRemovedGutterBg,
          gutterBackground: p.rail,
          gutterBackgroundDark: p.rail,
          highlightBackground: p.diffHighlightBg,
          highlightGutterBackground: p.diffHighlightBg,
          codeFoldGutterBackground: p.rail,
          codeFoldBackground: p.surface,
          emptyLineBackground: p.inset,
          gutterColor: p.fgMuted,
          addedGutterColor: p.ok,
          removedGutterColor: p.err,
          codeFoldContentColor: p.fgSecondary,
          diffViewerTitleBackground: p.rail,
          diffViewerTitleColor: p.fg,
          diffViewerTitleBorderColor: p.border,
        },
      },
      line: {
        fontFamily: "'JetBrains Mono Variable', 'JetBrains Mono', ui-monospace, monospace",
        fontSize: '12px',
        lineHeight: '1.5',
      },
      gutter: {
        fontFamily: "'JetBrains Mono Variable', 'JetBrains Mono', ui-monospace, monospace",
        fontSize: '11px',
      },
    };
  }, [resolvedTheme]);

  function onChangeDevice(nextId: string) {
    setSelectedDevice(nextId);
    setFromId('');
    setToId('');
    setDiff(null);
    setSearchParams({ device: nextId });
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Diff Viewer"
        meta={
          diff ? (
            <span className="font-mono text-[12px] tabular-nums">
              <span style={{ color: 'var(--ok)' }}>+{diff.lines_added}</span>{' '}
              <span style={{ color: 'var(--err)' }}>-{diff.lines_removed}</span>
              {diff.redacted ? ' · Redacted view' : ''}
            </span>
          ) : null
        }
        actions={
          <div className="inline-flex overflow-hidden rounded border border-[var(--border)]">
            <Button
              variant={splitView ? 'primary' : 'ghost'}
              size="xs"
              className="rounded-none border-0"
              onClick={() => setSplitView(true)}
            >
              Split
            </Button>
            <Button
              variant={!splitView ? 'primary' : 'ghost'}
              size="xs"
              className="rounded-none border-0"
              onClick={() => setSplitView(false)}
            >
              Unified
            </Button>
          </div>
        }
      />

      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--border)] bg-[var(--bg-rail)] px-5 py-2.5 text-[12px]">
        <label className="flex items-center gap-2">
          <span className="text-[var(--fg-muted)]">Device</span>
          <Select value={selectedDevice} onChange={(e) => onChangeDevice(e.target.value)}>
            {devices.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </Select>
        </label>

        <label className="flex items-center gap-2">
          <span className="text-[var(--fg-muted)]">From</span>
          <Select value={fromId} onChange={(e) => setFromId(e.target.value)}>
            {snapshots.map((s) => (
              <option key={s.id} value={s.id}>
                {formatTimestamp(s.created_at)} ({s.sha256_hash.slice(0, 8)})
              </option>
            ))}
          </Select>
        </label>

        <label className="flex items-center gap-2">
          <span className="text-[var(--fg-muted)]">To</span>
          <Select value={toId} onChange={(e) => setToId(e.target.value)}>
            {snapshots.map((s) => (
              <option key={s.id} value={s.id}>
                {formatTimestamp(s.created_at)} ({s.sha256_hash.slice(0, 8)})
              </option>
            ))}
          </Select>
        </label>
      </div>

      <div className="flex-1 p-5">
        {error && <div className="mb-3"><ErrorBanner message={error} /></div>}

        {!diff ? (
          <EmptyState message="Select a device with snapshots to compare revisions." />
        ) : (
          <div className="overflow-hidden rounded border border-[var(--border)]">
            <ReactDiffViewer
              oldValue={diff.from_text}
              newValue={diff.to_text}
              splitView={splitView}
              compareMethod={DiffMethod.LINES}
              useDarkTheme={resolvedTheme.isDark}
              leftTitle={`Base ${diff.from_snapshot.sha256_hash.slice(0, 10)} (${formatTimestamp(diff.from_snapshot.created_at)})`}
              rightTitle={`Target ${diff.to_snapshot.sha256_hash.slice(0, 10)} (${formatTimestamp(diff.to_snapshot.created_at)})`}
              styles={diffStyles}
            />
          </div>
        )}
      </div>
    </div>
  );
}
