import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ChangeEvent,
  type FormEvent,
} from 'react';
import { Link } from 'react-router-dom';
import {
  AlertCircle,
  CheckCircle2,
  Download,
  Loader2,
  Pencil,
  Play,
  Plus,
  Search,
  Terminal,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type {
  BulkImportResponse,
  ComplianceStatus,
  CredentialDTO,
  DeviceDTO,
  DeviceRequest,
  TestSSHResponse,
  Vendor,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { ComplianceBadge, vendorLabel } from '../components/Badges';

const VENDORS: Vendor[] = [
  'cisco_ios',
  'arista_eos',
  'juniper_junos',
  'nokia_srlinux',
  'frr',
];

const COMPLIANCE_OPTIONS: { value: ComplianceStatus; label: string }[] = [
  { value: 'compliant', label: 'Compliant' },
  { value: 'non_compliant', label: 'Non-Compliant' },
  { value: 'unknown', label: 'Unknown' },
];

interface DeviceFormState {
  name: string;
  host: string;
  port: string;
  vendor: Vendor;
  credential_profile_id: string;
  poll_interval_seconds: string;
  enabled: boolean;
  allow_legacy_ssh: boolean;
}

const DEFAULT_FORM: DeviceFormState = {
  name: '',
  host: '',
  port: '22',
  vendor: 'cisco_ios',
  credential_profile_id: '',
  poll_interval_seconds: '3600',
  enabled: true,
  allow_legacy_ssh: false,
};

function formatTimestamp(ts?: string | null): string {
  if (!ts) return 'Never';
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? ts : d.toLocaleString();
}

export function DevicesPage() {
  const { hasRole } = useAuth();
  const canOperate = hasRole('operator', 'admin');

  const [devices, setDevices] = useState<DeviceDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<{ kind: 'success' | 'warning' | 'error'; text: string } | null>(null);

  // Filters
  const [search, setSearch] = useState('');
  const [vendorFilter, setVendorFilter] = useState('');
  const [complianceFilter, setComplianceFilter] = useState('');

  // Credentials (Admin can list; Operator falls back gracefully on 403)
  const [credentials, setCredentials] = useState<CredentialDTO[]>([]);
  const [credsAvailable, setCredsAvailable] = useState(false);

  // Per-device inline actions
  const [testingIds, setTestingIds] = useState<Record<string, boolean>>({});
  const [testResults, setTestResults] = useState<Record<string, TestSSHResponse>>({});
  const [backingUpIds, setBackingUpIds] = useState<Record<string, boolean>>({});

  // Add / Edit Device Modal
  const [modalOpen, setModalOpen] = useState(false);
  const [editingDevice, setEditingDevice] = useState<DeviceDTO | null>(null);
  const [form, setForm] = useState<DeviceFormState>(DEFAULT_FORM);
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Delete Confirmation Modal
  const [deleteTarget, setDeleteTarget] = useState<DeviceDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  // Bulk Import Modal
  const [importOpen, setImportOpen] = useState(false);
  const [importFormat, setImportFormat] = useState<'csv' | 'json'>('csv');
  const [importPayload, setImportPayload] = useState('');
  const [importing, setImporting] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);
  const [importResult, setImportResult] = useState<BulkImportResponse | null>(null);

  const loadDevices = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listDevices({
        search: search.trim() || undefined,
        vendor: vendorFilter || undefined,
        compliance_status: complianceFilter || undefined,
        limit: 200,
      });
      setDevices(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load devices');
    } finally {
      setLoading(false);
    }
  }, [search, vendorFilter, complianceFilter]);

  useEffect(() => {
    void loadDevices();
  }, [loadDevices]);

  useEffect(() => {
    if (!canOperate) return;
    let cancelled = false;
    (async () => {
      try {
        const res = await api.listCredentials();
        if (!cancelled) {
          setCredentials(res.items);
          setCredsAvailable(true);
        }
      } catch {
        // Non-admin operators receive 403 on /credentials; fall back to manual UUID / known profile input.
        if (!cancelled) {
          setCredentials([]);
          setCredsAvailable(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [canOperate]);

  const knownCredentialProfiles = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of credentials) {
      map.set(c.id, `${c.name} (${c.username})`);
    }
    for (const d of devices) {
      if (d.credential_profile_id && !map.has(d.credential_profile_id)) {
        map.set(
          d.credential_profile_id,
          d.credential_profile_name || d.credential_profile_id,
        );
      }
    }
    return Array.from(map.entries()).map(([id, label]) => ({ id, label }));
  }, [credentials, devices]);

  function openAddModal() {
    setEditingDevice(null);
    const firstCred = credentials[0];
    setForm({
      ...DEFAULT_FORM,
      credential_profile_id: firstCred ? firstCred.id : '',
    });
    setFormError(null);
    setModalOpen(true);
  }

  function openEditModal(d: DeviceDTO) {
    setEditingDevice(d);
    setForm({
      name: d.name,
      host: d.host,
      port: String(d.port),
      vendor: d.vendor,
      credential_profile_id: d.credential_profile_id,
      poll_interval_seconds: String(d.poll_interval_seconds),
      enabled: d.enabled,
      allow_legacy_ssh: d.allow_legacy_ssh,
    });
    setFormError(null);
    setModalOpen(true);
  }

  async function handleSaveDevice(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFormError(null);

    const portNum = Number(form.port);
    const intervalNum = Number(form.poll_interval_seconds);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      setFormError('Port must be an integer between 1 and 65535.');
      return;
    }
    if (!Number.isInteger(intervalNum) || intervalNum < 60) {
      setFormError('Poll interval must be at least 60 seconds.');
      return;
    }
    if (!form.credential_profile_id.trim()) {
      setFormError('Credential profile ID is required.');
      return;
    }

    const payload: DeviceRequest = {
      name: form.name.trim(),
      host: form.host.trim(),
      port: portNum,
      vendor: form.vendor,
      credential_profile_id: form.credential_profile_id.trim(),
      poll_interval_seconds: intervalNum,
      enabled: form.enabled,
      allow_legacy_ssh: form.allow_legacy_ssh,
    };

    setSaving(true);
    try {
      if (editingDevice) {
        await api.updateDevice(editingDevice.id, payload);
        setBanner({ kind: 'success', text: `Updated device "${payload.name}".` });
      } else {
        await api.createDevice(payload);
        setBanner({ kind: 'success', text: `Added device "${payload.name}".` });
      }
      setModalOpen(false);
      await loadDevices();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Failed to save device');
    } finally {
      setSaving(false);
    }
  }

  async function handleConfirmDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteDevice(deleteTarget.id);
      setBanner({ kind: 'success', text: `Deleted device "${deleteTarget.name}".` });
      setDeleteTarget(null);
      await loadDevices();
    } catch (err) {
      setBanner({
        kind: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to delete device',
      });
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  }

  async function handleTestSSH(d: DeviceDTO) {
    setTestingIds((prev) => ({ ...prev, [d.id]: true }));
    try {
      const res = await api.testSSH(d.id);
      setTestResults((prev) => ({ ...prev, [d.id]: res }));
    } catch (err) {
      setTestResults((prev) => ({
        ...prev,
        [d.id]: {
          success: false,
          duration_ms: 0,
          error_code: err instanceof ApiError ? err.code : 'ERROR',
          message: err instanceof ApiError ? err.message : 'SSH test request failed',
        },
      }));
    } finally {
      setTestingIds((prev) => ({ ...prev, [d.id]: false }));
    }
  }

  async function handleTriggerBackup(d: DeviceDTO) {
    setBackingUpIds((prev) => ({ ...prev, [d.id]: true }));
    try {
      const job = await api.triggerBackup(d.id);
      setBanner({
        kind: 'success',
        text: `Backup queued for "${d.name}" (Job #${job.id}, status: ${job.status}).`,
      });
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setBanner({
          kind: 'warning',
          text: `Backup skipped for "${d.name}": ${err.message || 'a backup job is already running (409 locked)'}.`,
        });
      } else {
        setBanner({
          kind: 'error',
          text: err instanceof ApiError ? err.message : `Failed to queue backup for "${d.name}"`,
        });
      }
    } finally {
      setBackingUpIds((prev) => ({ ...prev, [d.id]: false }));
    }
  }

  function openImportModal() {
    setImportError(null);
    setImportResult(null);
    setImportOpen(true);
  }

  function handleImportFileChange(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    const lower = file.name.toLowerCase();
    if (lower.endsWith('.json') || file.type.includes('json')) {
      setImportFormat('json');
    } else if (lower.endsWith('.csv') || file.type.includes('csv')) {
      setImportFormat('csv');
    }
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setImportPayload(reader.result);
      }
    };
    reader.readAsText(file);
  }

  function handleImportPayloadChange(val: string) {
    setImportPayload(val);
    const trimmed = val.trimStart();
    if (trimmed.startsWith('[') || trimmed.startsWith('{')) {
      setImportFormat('json');
    }
  }

  async function runImport(dryRun: boolean) {
    if (!importPayload.trim()) {
      setImportError('Paste CSV or JSON content, or upload a file first.');
      return;
    }
    setImporting(true);
    setImportError(null);
    setImportResult(null);
    try {
      const contentType = importFormat === 'json' ? 'application/json' : 'text/csv';
      const res = await api.importDevices(importPayload, contentType, dryRun);
      setImportResult(res);
      if (!dryRun && res.created > 0) {
        await loadDevices();
      }
    } catch (err) {
      setImportError(err instanceof ApiError ? err.message : 'Bulk import failed');
    } finally {
      setImporting(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100">Devices</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Network device inventory, SSH verification, and on-demand backup triggers ({total} total).
          </p>
        </div>

        {canOperate && (
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={openImportModal}
              className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-900 hover:bg-slate-800 px-3.5 py-2 text-sm font-medium text-slate-200 transition-colors"
            >
              <Upload className="w-4 h-4 text-cyan-400" />
              <span>Bulk Import</span>
            </button>
            <button
              type="button"
              onClick={openAddModal}
              className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold px-4 py-2 text-sm transition-colors"
            >
              <Plus className="w-4 h-4" />
              <span>Add Device</span>
            </button>
          </div>
        )}
      </div>

      {banner && (
        <div
          role="status"
          className={`flex items-center justify-between gap-3 rounded-xl border px-4 py-3 text-sm ${
            banner.kind === 'success'
              ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-200'
              : banner.kind === 'warning'
                ? 'border-amber-500/30 bg-amber-500/10 text-amber-200'
                : 'border-rose-500/30 bg-rose-500/10 text-rose-300'
          }`}
        >
          <div className="flex items-start gap-2.5">
            {banner.kind === 'success' ? (
              <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5 text-cyan-400" />
            ) : (
              <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
            )}
            <span>{banner.text}</span>
          </div>
          <button
            type="button"
            onClick={() => setBanner(null)}
            className="text-slate-400 hover:text-slate-200 p-1"
            aria-label="Dismiss message"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* Filter Bar */}
      <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 grid grid-cols-1 md:grid-cols-3 gap-3">
        <div className="relative">
          <Search className="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search by device name or host..."
            aria-label="Search devices"
            className="w-full rounded-lg border border-slate-700 bg-slate-950/80 pl-9 pr-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-cyan-500 focus:outline-none focus:ring-1 focus:ring-cyan-500"
          />
        </div>

        <select
          value={vendorFilter}
          onChange={(e) => setVendorFilter(e.target.value)}
          aria-label="Filter by vendor"
          className="rounded-lg border border-slate-700 bg-slate-950/80 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none focus:ring-1 focus:ring-cyan-500"
        >
          <option value="">All Vendors</option>
          {VENDORS.map((v) => (
            <option key={v} value={v}>
              {vendorLabel(v)}
            </option>
          ))}
        </select>

        <select
          value={complianceFilter}
          onChange={(e) => setComplianceFilter(e.target.value)}
          aria-label="Filter by compliance status"
          className="rounded-lg border border-slate-700 bg-slate-950/80 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none focus:ring-1 focus:ring-cyan-500"
        >
          <option value="">All Compliance Statuses</option>
          {COMPLIANCE_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </div>

      {error && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
        >
          <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
          <span>{error}</span>
        </div>
      )}

      {/* Devices Table */}
      <div className="rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
        {loading ? (
          <div className="flex items-center justify-center py-16 text-slate-400 text-sm gap-2">
            <Loader2 className="w-5 h-5 animate-spin text-cyan-400" />
            <span>Loading devices...</span>
          </div>
        ) : devices.length === 0 ? (
          <div className="px-6 py-12 text-center text-sm text-slate-400">
            No devices match the current filters.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/60 text-xs uppercase tracking-wider text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-4 py-3 font-medium">Name</th>
                  <th className="px-4 py-3 font-medium">Host:Port</th>
                  <th className="px-4 py-3 font-medium">Vendor</th>
                  <th className="px-4 py-3 font-medium">Credential Profile</th>
                  <th className="px-4 py-3 font-medium">Compliance</th>
                  <th className="px-4 py-3 font-medium">Last Polled</th>
                  {canOperate && <th className="px-4 py-3 font-medium text-right">Actions</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {devices.map((d) => {
                  const isTesting = Boolean(testingIds[d.id]);
                  const isBackingUp = Boolean(backingUpIds[d.id]);
                  const sshResult = testResults[d.id];
                  return (
                    <tr key={d.id} className="hover:bg-slate-800/30 transition-colors">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-2">
                          <Link
                            to={`/devices/${d.id}`}
                            className="font-medium text-cyan-300 hover:text-cyan-200 hover:underline"
                          >
                            {d.name}
                          </Link>
                          {!d.enabled && (
                            <span className="px-1.5 py-0.5 text-[10px] font-medium uppercase rounded bg-slate-800 text-slate-400 border border-slate-700">
                              Disabled
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-300">
                        {d.host}:{d.port}
                      </td>
                      <td className="px-4 py-3 text-slate-300">{vendorLabel(d.vendor)}</td>
                      <td className="px-4 py-3 text-slate-300 text-xs">
                        {d.credential_profile_name || (
                          <span className="font-mono text-slate-400">{d.credential_profile_id}</span>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <ComplianceBadge status={d.compliance_status} />
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-400 whitespace-nowrap">
                        {formatTimestamp(d.last_polled_at)}
                      </td>
                      {canOperate && (
                        <td className="px-4 py-3">
                          <div className="flex flex-col items-end gap-1.5">
                            <div className="flex items-center justify-end gap-1.5">
                              <button
                                type="button"
                                onClick={() => void handleTestSSH(d)}
                                disabled={isTesting}
                                title="Test SSH connectivity"
                                className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-950/70 hover:bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-200 transition-colors disabled:opacity-60"
                              >
                                {isTesting ? (
                                  <Loader2 className="w-3.5 h-3.5 animate-spin text-cyan-400" />
                                ) : (
                                  <Terminal className="w-3.5 h-3.5 text-cyan-400" />
                                )}
                                <span>Test SSH</span>
                              </button>

                              <button
                                type="button"
                                onClick={() => void handleTriggerBackup(d)}
                                disabled={isBackingUp}
                                title="Queue immediate backup"
                                className="inline-flex items-center gap-1 rounded-md border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-2.5 py-1 text-xs font-medium text-cyan-300 transition-colors disabled:opacity-60"
                              >
                                {isBackingUp ? (
                                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                                ) : (
                                  <Play className="w-3.5 h-3.5" />
                                )}
                                <span>Backup Now</span>
                              </button>

                              <button
                                type="button"
                                onClick={() => openEditModal(d)}
                                title="Edit device"
                                className="p-1.5 rounded-md text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors"
                              >
                                <Pencil className="w-3.5 h-3.5" />
                              </button>

                              <button
                                type="button"
                                onClick={() => setDeleteTarget(d)}
                                title="Delete device"
                                className="p-1.5 rounded-md text-slate-400 hover:text-rose-300 hover:bg-slate-800 transition-colors"
                              >
                                <Trash2 className="w-3.5 h-3.5" />
                              </button>
                            </div>

                            {sshResult && (
                              <span
                                title={sshResult.message}
                                className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium border max-w-xs truncate ${
                                  sshResult.success
                                    ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
                                    : 'bg-rose-500/15 text-rose-300 border-rose-500/30'
                                }`}
                              >
                                {sshResult.success
                                  ? `SSH OK (${sshResult.duration_ms}ms)`
                                  : `SSH Fail (${sshResult.duration_ms}ms): ${sshResult.error_code || sshResult.message}`}
                              </span>
                            )}
                          </div>
                        </td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Add / Edit Device Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-lg rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-slate-800">
              <h2 className="text-lg font-semibold text-slate-100">
                {editingDevice ? `Edit Device: ${editingDevice.name}` : 'Add Device'}
              </h2>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="text-slate-400 hover:text-slate-200 p-1"
                aria-label="Close modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={(e) => void handleSaveDevice(e)} className="p-6 space-y-4">
              {formError && (
                <div
                  role="alert"
                  className="flex items-start gap-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-xs text-rose-300"
                >
                  <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
                  <span>{formError}</span>
                </div>
              )}

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Device Name
                  </label>
                  <input
                    type="text"
                    required
                    value={form.name}
                    onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                    placeholder="core-rtr-01"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Vendor
                  </label>
                  <select
                    value={form.vendor}
                    onChange={(e) => setForm((f) => ({ ...f, vendor: e.target.value as Vendor }))}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
                  >
                    {VENDORS.map((v) => (
                      <option key={v} value={v}>
                        {vendorLabel(v)}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div className="sm:col-span-2">
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Host / IP Address
                  </label>
                  <input
                    type="text"
                    required
                    value={form.host}
                    onChange={(e) => setForm((f) => ({ ...f, host: e.target.value }))}
                    placeholder="10.0.0.1"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-mono text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    SSH Port
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={65535}
                    required
                    value={form.port}
                    onChange={(e) => setForm((f) => ({ ...f, port: e.target.value }))}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-mono text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Credential Profile
                  </label>
                  {credsAvailable ? (
                    <select
                      required
                      value={form.credential_profile_id}
                      onChange={(e) =>
                        setForm((f) => ({ ...f, credential_profile_id: e.target.value }))
                      }
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
                    >
                      <option value="">Select credential profile...</option>
                      {credentials.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.name} ({c.username})
                        </option>
                      ))}
                    </select>
                  ) : (
                    <>
                      <input
                        type="text"
                        required
                        list="known-credential-profiles"
                        value={form.credential_profile_id}
                        onChange={(e) =>
                          setForm((f) => ({ ...f, credential_profile_id: e.target.value }))
                        }
                        placeholder="Credential Profile UUID"
                        className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-mono text-slate-100 focus:border-cyan-500 focus:outline-none"
                      />
                      <datalist id="known-credential-profiles">
                        {knownCredentialProfiles.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.label}
                          </option>
                        ))}
                      </datalist>
                      <p className="text-[11px] text-slate-400 mt-1">
                        Enter a credential profile UUID (credential listing requires Admin role).
                      </p>
                    </>
                  )}
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Poll Interval (seconds)
                  </label>
                  <input
                    type="number"
                    min={60}
                    required
                    value={form.poll_interval_seconds}
                    onChange={(e) =>
                      setForm((f) => ({ ...f, poll_interval_seconds: e.target.value }))
                    }
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-mono text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-6 pt-1">
                <label className="inline-flex items-center gap-2 text-sm text-slate-300 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.enabled}
                    onChange={(e) => setForm((f) => ({ ...f, enabled: e.target.checked }))}
                    className="rounded border-slate-700 bg-slate-950 text-cyan-500 focus:ring-cyan-500"
                  />
                  <span>Enabled for scheduled polling</span>
                </label>

                <label className="inline-flex items-center gap-2 text-sm text-slate-300 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.allow_legacy_ssh}
                    onChange={(e) =>
                      setForm((f) => ({ ...f, allow_legacy_ssh: e.target.checked }))
                    }
                    className="rounded border-slate-700 bg-slate-950 text-cyan-500 focus:ring-cyan-500"
                  />
                  <span>Allow legacy SSH ciphers</span>
                </label>
              </div>

              <div className="flex items-center justify-end gap-2.5 pt-3 border-t border-slate-800">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="rounded-lg border border-slate-700 bg-slate-950 hover:bg-slate-800 px-4 py-2 text-sm font-medium text-slate-300 transition-colors"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold px-4 py-2 text-sm transition-colors disabled:opacity-60"
                >
                  {saving && <Loader2 className="w-4 h-4 animate-spin" />}
                  <span>{editingDevice ? 'Save Changes' : 'Create Device'}</span>
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Delete Confirmation Modal */}
      {deleteTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl p-6 space-y-4">
            <h2 className="text-lg font-semibold text-slate-100">Delete Device</h2>
            <p className="text-sm text-slate-300">
              Are you sure you want to delete{' '}
              <span className="font-semibold text-white">{deleteTarget.name}</span> (
              <span className="font-mono text-xs">{deleteTarget.host}:{deleteTarget.port}</span>)?
              This removes the device and its scheduled polling configuration.
            </p>
            <div className="flex items-center justify-end gap-2.5 pt-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                disabled={deleting}
                className="rounded-lg border border-slate-700 bg-slate-950 hover:bg-slate-800 px-4 py-2 text-sm font-medium text-slate-300 transition-colors"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={() => void handleConfirmDelete()}
                disabled={deleting}
                className="inline-flex items-center gap-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white font-semibold px-4 py-2 text-sm transition-colors disabled:opacity-60"
              >
                {deleting && <Loader2 className="w-4 h-4 animate-spin" />}
                <span>Delete Device</span>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Bulk Import Modal */}
      {importOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-3xl max-h-[90vh] flex flex-col rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-slate-800">
              <h2 className="text-lg font-semibold text-slate-100">Bulk Import Devices</h2>
              <button
                type="button"
                onClick={() => setImportOpen(false)}
                className="text-slate-400 hover:text-slate-200 p-1"
                aria-label="Close bulk import modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="p-6 space-y-4 overflow-y-auto">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5">
                  <button
                    type="button"
                    onClick={() => setImportFormat('csv')}
                    className={`px-3 py-1.5 text-xs font-medium rounded-md transition-colors ${
                      importFormat === 'csv'
                        ? 'bg-cyan-500/20 text-cyan-300'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    CSV
                  </button>
                  <button
                    type="button"
                    onClick={() => setImportFormat('json')}
                    className={`px-3 py-1.5 text-xs font-medium rounded-md transition-colors ${
                      importFormat === 'json'
                        ? 'bg-cyan-500/20 text-cyan-300'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    JSON
                  </button>
                </div>

                <label className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-950 hover:bg-slate-800 px-3 py-1.5 text-xs font-medium text-slate-200 cursor-pointer transition-colors">
                  <Download className="w-3.5 h-3.5 text-cyan-400" />
                  <span>Upload .csv / .json</span>
                  <input
                    type="file"
                    accept=".csv,.json,text/csv,application/json"
                    onChange={handleImportFileChange}
                    className="sr-only"
                  />
                </label>
              </div>

              <div className="text-xs text-slate-400">
                {importFormat === 'csv' ? (
                  <span>
                    CSV headers:{' '}
                    <code className="text-cyan-300">
                      name,host,port,vendor,credential_profile,poll_interval_seconds,enabled,allow_legacy_ssh
                    </code>
                  </span>
                ) : (
                  <span>
                    JSON array (or <code className="text-cyan-300">{'{"devices": [...]}'}</code>) with{' '}
                    <code className="text-cyan-300">name, host, port, vendor, credential_profile</code>
                  </span>
                )}
              </div>

              <textarea
                rows={7}
                value={importPayload}
                onChange={(e) => handleImportPayloadChange(e.target.value)}
                placeholder={
                  importFormat === 'csv'
                    ? 'name,host,port,vendor,credential_profile,poll_interval_seconds\ncore-rtr-01,10.0.0.1,22,cisco_ios,lab-default,3600'
                    : '[\n  {\n    "name": "core-rtr-01",\n    "host": "10.0.0.1",\n    "port": 22,\n    "vendor": "cisco_ios",\n    "credential_profile": "lab-default"\n  }\n]'
                }
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-xs font-mono text-slate-100 placeholder-slate-600 focus:border-cyan-500 focus:outline-none"
              />

              {importError && (
                <div
                  role="alert"
                  className="flex items-start gap-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-xs text-rose-300"
                >
                  <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
                  <span>{importError}</span>
                </div>
              )}

              {importResult && (
                <div className="space-y-3">
                  <div className="flex flex-wrap items-center gap-3 text-xs rounded-lg border border-slate-800 bg-slate-950/70 px-3.5 py-2.5">
                    <span className="font-semibold text-slate-200">
                      {importResult.dry_run ? 'Dry Run Summary:' : 'Import Summary:'}
                    </span>
                    <span className="text-slate-300">Total: {importResult.total}</span>
                    {importResult.dry_run ? (
                      <span className="text-cyan-300">Valid: {importResult.valid}</span>
                    ) : (
                      <span className="text-emerald-300">Created: {importResult.created}</span>
                    )}
                    <span className={importResult.failed > 0 ? 'text-rose-300' : 'text-slate-400'}>
                      Failed: {importResult.failed}
                    </span>
                  </div>

                  {importResult.results.length > 0 && (
                    <div className="max-h-56 overflow-y-auto rounded-lg border border-slate-800">
                      <table className="w-full text-left text-xs">
                        <thead className="bg-slate-950 text-slate-400 uppercase tracking-wider border-b border-slate-800 sticky top-0">
                          <tr>
                            <th className="px-3 py-2 font-medium">Row</th>
                            <th className="px-3 py-2 font-medium">Name</th>
                            <th className="px-3 py-2 font-medium">Host</th>
                            <th className="px-3 py-2 font-medium">Status</th>
                            <th className="px-3 py-2 font-medium">Error</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-800/80">
                          {importResult.results.map((r) => (
                            <tr key={`${r.row}-${r.name}-${r.host}`}>
                              <td className="px-3 py-2 font-mono text-slate-400">{r.row}</td>
                              <td className="px-3 py-2 text-slate-200">{r.name || '-'}</td>
                              <td className="px-3 py-2 font-mono text-slate-300">{r.host || '-'}</td>
                              <td className="px-3 py-2">
                                <span
                                  className={`inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-medium border ${
                                    r.status === 'created'
                                      ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
                                      : r.status === 'valid'
                                        ? 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30'
                                        : 'bg-rose-500/15 text-rose-300 border-rose-500/30'
                                  }`}
                                >
                                  {r.status}
                                </span>
                              </td>
                              <td className="px-3 py-2 text-rose-300">{r.error || '-'}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>
              )}
            </div>

            <div className="flex items-center justify-end gap-2.5 px-6 py-4 border-t border-slate-800 bg-slate-900">
              <button
                type="button"
                onClick={() => setImportOpen(false)}
                className="rounded-lg border border-slate-700 bg-slate-950 hover:bg-slate-800 px-4 py-2 text-sm font-medium text-slate-300 transition-colors"
              >
                Close
              </button>
              <button
                type="button"
                disabled={importing}
                onClick={() => void runImport(true)}
                className="inline-flex items-center gap-2 rounded-lg border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 px-4 py-2 text-sm font-medium text-cyan-300 transition-colors disabled:opacity-60"
              >
                {importing && <Loader2 className="w-4 h-4 animate-spin" />}
                <span>Dry Run</span>
              </button>
              <button
                type="button"
                disabled={importing}
                onClick={() => void runImport(false)}
                className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold px-4 py-2 text-sm transition-colors disabled:opacity-60"
              >
                {importing && <Loader2 className="w-4 h-4 animate-spin" />}
                <span>Import Devices</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
