import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { RefreshCw } from 'lucide-react';
import { api } from '../api/client';
import type { NetworkMapDTO } from '../api/types';
import { vendorLabel } from '../lib/format';
import { Button, EmptyState, ErrorBanner, MetricStrip, PageHeader } from '../components/ui';

const WIDTH = 900;
const DEVICE_Y = 60;
const SUBNET_Y = 250;

function spread(index: number, count: number, width: number) {
  return ((index + 0.5) * width) / count;
}

function Diagram({ map }: { map: NetworkMapDTO }) {
  const navigate = useNavigate();
  const shared = map.subnets.filter((s) => new Set(s.endpoints.map((e) => e.device_id)).size > 1);
  const width = Math.max(WIDTH, map.nodes.length * 170, shared.length * 190);
  const conflicted = new Set(map.conflicts.map((c) => c.address));
  const deviceX = new Map(map.nodes.map((n, i) => [n.device_id, spread(i, map.nodes.length, width)]));

  return (
    <div className="overflow-x-auto">
      <svg viewBox={`0 0 ${width} 310`} style={{ minWidth: width * 0.75 }} className="w-full" role="img" aria-label="Devices connected to the subnets they share">
        {shared.flatMap((s, si) =>
          s.endpoints.map((e) => {
            const x1 = deviceX.get(e.device_id) ?? 0;
            const x2 = spread(si, shared.length, width);
            const bad = conflicted.has(e.address.split('/')[0] ?? '');
            // Stagger labels per subnet so links leaving the same device do not overlap.
            const t = 0.35 + (si % 3) * 0.2;
            return (
              <g key={`${s.network}-${e.device_id}-${e.interface}`}>
                <line x1={x1} y1={DEVICE_Y + 24} x2={x2} y2={SUBNET_Y - 18} stroke={bad ? 'var(--err)' : 'var(--fg-muted)'} strokeWidth={bad ? 2 : 1.2} strokeDasharray={bad ? '5 4' : undefined} />
                <text x={x1 + (x2 - x1) * t} y={DEVICE_Y + 24 + (SUBNET_Y - DEVICE_Y - 42) * t} textAnchor="middle" fontSize="11" fill={bad ? 'var(--err)' : 'var(--fg-secondary)'} stroke="var(--bg-surface)" strokeWidth="4" paintOrder="stroke">
                  {e.address}
                </text>
              </g>
            );
          }),
        )}
        {map.nodes.map((n) => {
          const x = deviceX.get(n.device_id) ?? 0;
          return (
            <g key={n.device_id} className="cursor-pointer" onClick={() => navigate(`/devices/${n.device_id}`)}>
              <rect x={x - 72} y={DEVICE_Y - 24} width="144" height="48" rx="5" fill="var(--bg-rail)" stroke="var(--border)" />
              <text x={x} y={DEVICE_Y - 3} textAnchor="middle" fontSize="13" fontWeight="600" fill="var(--fg)">{n.name}</text>
              <text x={x} y={DEVICE_Y + 14} textAnchor="middle" fontSize="11" fill="var(--fg-muted)">{vendorLabel(n.vendor)}</text>
            </g>
          );
        })}
        {shared.map((s, i) => {
          const x = spread(i, shared.length, width);
          return (
            <g key={s.network}>
              <rect x={x - 72} y={SUBNET_Y - 18} width="144" height="36" rx="18" fill="var(--bg-inset)" stroke="var(--border)" />
              <text x={x} y={SUBNET_Y + 4} textAnchor="middle" fontSize="12" fill="var(--fg)">{s.network}</text>
            </g>
          );
        })}
      </svg>
    </div>
  );
}

export function NetworkMapPage() {
  const [map, setMap] = useState<NetworkMapDTO | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      setMap(await api.networkTopology());
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load network map');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Network Map"
        meta="Built from the latest backup of each device"
        actions={
          <Button variant="secondary" size="sm" onClick={() => void load()}>
            <RefreshCw size={13} strokeWidth={1.6} />
            <span>Refresh</span>
          </Button>
        }
      />
      {map && (
        <MetricStrip
          items={[
            { label: 'Devices', value: map.nodes.length },
            { label: 'Subnets', value: map.subnets.length },
            { label: 'IP conflicts', value: map.conflicts.length, tone: map.conflicts.length > 0 ? 'err' : 'ok' },
          ]}
        />
      )}
      <div className="flex-1 space-y-4 p-5">
        {error && <ErrorBanner message={error} />}
        {map?.conflicts.map((c) => (
          <ErrorBanner
            key={c.address}
            message={`Duplicate IP ${c.address}: ${c.endpoints.map((e) => `${e.device} (${e.interface})`).join(' and ')}`}
          />
        ))}
        {map && map.nodes.length === 0 && <EmptyState message="Add devices and run a backup to see the map." />}
        {map && map.nodes.length > 0 && (
          <>
            <section className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)] p-3">
              <Diagram map={map} />
            </section>
            <section className="overflow-x-auto rounded border border-[var(--border)] bg-[var(--bg-surface)]">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Subnet</th>
                    <th>Usable hosts</th>
                    <th>Connected interfaces</th>
                  </tr>
                </thead>
                <tbody>
                  {map.subnets.map((s) => (
                    <tr key={s.network}>
                      <td className="font-mono text-[12px]">{s.network}</td>
                      <td className="font-mono text-[12px] tabular-nums">{s.usable_hosts}</td>
                      <td className="text-[12px]">
                        {s.endpoints.map((e) => (
                          <span key={`${e.device_id}-${e.interface}`} className="mr-4 inline-block">
                            <Link to={`/devices/${e.device_id}`} className="font-medium underline underline-offset-2">
                              {e.device}
                            </Link>{' '}
                            <span className="font-mono text-[var(--fg-muted)]">
                              {e.interface} {e.address}
                            </span>
                          </span>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          </>
        )}
      </div>
    </div>
  );
}
