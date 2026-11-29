import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Pencil, Play, Plus, Search, Terminal, Trash2, Upload } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type {
  BulkImportResponse,
  CredentialDTO,
  DeviceDTO,
  DeviceRequest,
  TestSSHResponse,
  Vendor,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { ComplianceIndicator } from '../components/Status';
import { formatRelativeTime, formatTimestamp, vendorLabel } from '../lib/format';
import {
  Button,
  EmptyState,
  ErrorBanner,
  Field,
  Input,
  Modal,
  PageHeader,
  Select,
  Textarea,
} from '../components/ui';

const VENDORS: Vendor[] = ['cisco_ios', 'arista_eos', 'juniper_junos', 'nokia_srlinux', 'frr'];

export function DevicesPage() {
  const { hasRole } = useAuth();
  const canEdit = hasRole('admin', 'operator');
  const canDelete = hasRole('admin');

  const [devices, setDevices] = useState<DeviceDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [creds, setCreds] = useState<CredentialDTO[]>([]);
  const [search, setSearch] = useState('');
  const [vendorFilter, setVendorFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [sshResults, setSshResults] = useState<Record<string, TestSSHResponse>>({});
  const [testingId, setTestingId] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<DeviceDTO | null>(null);
  const [form, setForm] = useState<DeviceRequest>({
    name: '',
    host: '',
    port: 22,
    vendor: 'cisco_ios',
    credential_profile_id: '',
    poll_interval_seconds: 3600,
    enabled: true,
    allow_legacy_ssh: false,
  });
  const [saving, setSaving] = useState(false);

  const [importOpen, setImportOpen] = useState(false);
  const [importText, setImportText] = useState('');
  const [importType, setImportType] = useState<'text/csv' | 'application/json'>('text/csv');
  const [importResult, setImportResult] = useState<BulkImportResponse | null>(null);

  const loadDevices = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listDevices({
        search: search || undefined,
        vendor: vendorFilter || undefined,
        compliance_status: statusFilter || undefined,
        limit: 200,
      });
      setDevices(res.items);
      setTotal(res.total);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load devices');
    } finally {
      setLoading(false);
    }
  }, [search, vendorFilter, statusFilter]);

  useEffect(() => {
    void loadDevices();
  }, [loadDevices]);

  useEffect(() => {
    if (canEdit) {
      api
        .listCredentials()
        .then((res) => setCreds(res.items))
        .catch(() => {});
    }
  }, [canEdit]);

  function openCreate() {
    setEditing(null);
    setForm({
      name: '',
      host: '',
      port: 22,
      vendor: 'cisco_ios',
      credential_profile_id: creds[0]?.id ?? '',
      poll_interval_seconds: 3600,
      enabled: true,
      allow_legacy_ssh: false,
    });
    setModalOpen(true);
  }

  function openEdit(d: DeviceDTO) {
    setEditing(d);
    setForm({
      name: d.name,
      host: d.host,
      port: d.port,
      vendor: d.vendor,
      credential_profile_id: d.credential_profile_id,
      poll_interval_seconds: d.poll_interval_seconds,
      enabled: d.enabled,
      allow_legacy_ssh: d.allow_legacy_ssh,
    });
    setModalOpen(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      if (editing) {
        await api.updateDevice(editing.id, form);
      } else {
        await api.createDevice(form);
      }
      setModalOpen(false);
      await loadDevices();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save device');
    } finally {
      setSaving(false);
    }
  }

  async function handleTestSSH(id: string) {
    setTestingId(id);
    try {
      const res = await api.testSSH(id);
      setSshResults((prev) => ({ ...prev, [id]: res }));
    } catch (err) {
      setSshResults((prev) => ({
        ...prev,
        [id]: {
          success: false,
          duration_ms: 0,
          message: err instanceof ApiError ? err.message : 'SSH check failed',
        },
      }));
    } finally {
      setTestingId(null);
    }
  }

  async function handleBackup(d: DeviceDTO) {
    setNotice(null);
    setError(null);
    try {
      const job = await api.triggerBackup(d.id);
      setNotice(`Backup queued for ${d.name} (job #${job.id})`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to queue backup');
    }
  }

  async function handleDelete(d: DeviceDTO) {
    if (!window.confirm(`Delete device "${d.name}" and its snapshots?`)) return;
    try {
      await api.deleteDevice(d.id);
      await loadDevices();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  }

  async function handleBackupAll() {
    setError(null);
    setNotice(null);
    try {
      const res = await api.backupAll();
      setNotice(`Queued ${res.queued} backups (${res.skipped} skipped)`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Backup all failed');
    }
  }

  async function handleImport(dryRun: boolean) {
    setError(null);
    try {
      const res = await api.importDevices(importText, importType, dryRun);
      setImportResult(res);
      if (!dryRun) {
        await loadDevices();
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Import failed');
    }
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Devices"
        meta={<span className="tabular-nums">{total} total</span>}
        actions={
          canEdit ? (
            <>
              <Button variant="secondary" size="sm" onClick={() => { setImportResult(null); setImportOpen(true); }}>
                <Upload size={13} strokeWidth={1.6} />
                <span>Import</span>
              </Button>
              <Button variant="secondary" size="sm" onClick={handleBackupAll}>
                <Play size={13} strokeWidth={1.6} />
                <span>Backup All</span>
              </Button>
              <Button variant="primary" size="sm" onClick={openCreate}>
                <Plus size={14} strokeWidth={1.8} />
                <span>Add Device</span>
              </Button>
            </>
          ) : null
        }
      />

      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border)] bg-[var(--bg-rail)] px-5 py-2.5">
        <div className="relative min-w-[220px] flex-1 max-w-xs">
          <Search
            size={13}
            strokeWidth={1.6}
            className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--fg-muted)]"
          />
          <Input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter hostname or IP..."
            className="pl-8"
          />
        </div>
        <Select value={vendorFilter} onChange={(e) => setVendorFilter(e.target.value)}>
          <option value="">All vendors</option>
          {VENDORS.map((v) => (
            <option key={v} value={v}>
              {vendorLabel(v)}
            </option>
          ))}
        </Select>
        <Select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
          <option value="">All compliance</option>
          <option value="compliant">Compliant</option>
          <option value="non_compliant">Non-compliant</option>
          <option value="unknown">Unknown</option>
        </Select>
      </div>

      <div className="flex-1 space-y-3 p-5">
        {error && <ErrorBanner message={error} />}
        {notice && (
          <div className="rounded border border-[var(--border)] bg-[var(--bg-rail)] px-3 py-2 text-[12px] text-[var(--fg-secondary)]">
            {notice}
          </div>
        )}

        <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
          {loading ? (
            <div className="px-4 py-6 text-[13px] text-[var(--fg-muted)]">Loading devices...</div>
          ) : devices.length === 0 ? (
            <EmptyState message="No matching devices." />
          ) : (
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Device</th>
                    <th>Endpoint</th>
                    <th>Vendor</th>
                    <th>Credential</th>
                    <th>Last Poll</th>
                    <th>Compliance</th>
                    {canEdit && <th className="text-right">Actions</th>}
                  </tr>
                </thead>
                <tbody>
                  {devices.map((d) => {
                    const ssh = sshResults[d.id];
                    return (
                      <tr key={d.id}>
                        <td>
                          <div className="flex items-center gap-2">
                            <Link
                              to={`/devices/${d.id}`}
                              className="font-medium text-[var(--fg)] hover:underline"
                            >
                              {d.name}
                            </Link>
                            {!d.enabled && (
                              <span className="rounded border border-[var(--border)] px-1 py-0.5 text-[10px] uppercase text-[var(--fg-muted)]">
                                Disabled
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="font-mono text-[12px] text-[var(--fg-secondary)] tabular-nums">
                          {d.host}:{d.port}
                        </td>
                        <td className="text-[12px] text-[var(--fg-secondary)]">
                          {vendorLabel(d.vendor)}
                        </td>
                        <td className="text-[12px] text-[var(--fg-secondary)]">
                          {d.credential_profile_name || d.credential_profile_id}
                        </td>
                        <td
                          className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums whitespace-nowrap"
                          title={formatTimestamp(d.last_polled_at)}
                        >
                          {formatRelativeTime(d.last_polled_at)}
                        </td>
                        <td>
                          <ComplianceIndicator status={d.compliance_status} />
                        </td>
                        {canEdit && (
                          <td className="text-right">
                            <div className="inline-flex items-center justify-end gap-1.5">
                              {ssh && (
                                <span
                                  className="mr-1 font-mono text-[11px] tabular-nums"
                                  style={{ color: ssh.success ? 'var(--ok)' : 'var(--err)' }}
                                >
                                  {ssh.success ? `SSH OK (${ssh.duration_ms}ms)` : ssh.message}
                                </span>
                              )}
                              <Button
                                variant="secondary"
                                size="xs"
                                onClick={() => handleTestSSH(d.id)}
                                disabled={testingId === d.id}
                              >
                                <Terminal size={12} strokeWidth={1.6} />
                                <span>{testingId === d.id ? 'Testing...' : 'Test SSH'}</span>
                              </Button>
                              <Button
                                variant="secondary"
                                size="xs"
                                onClick={() => handleBackup(d)}
                              >
                                <Play size={12} strokeWidth={1.6} />
                                <span>Backup Now</span>
                              </Button>
                              <Button
                                variant="ghost"
                                size="xs"
                                onClick={() => openEdit(d)}
                                title="Edit device"
                                aria-label={`Edit ${d.name}`}
                              >
                                <Pencil size={12} strokeWidth={1.6} />
                              </Button>
                              {canDelete && (
                                <Button
                                  variant="ghost"
                                  size="xs"
                                  onClick={() => handleDelete(d)}
                                  title="Delete device"
                                  aria-label={`Delete ${d.name}`}
                                  className="hover:text-[var(--err)]"
                                >
                                  <Trash2 size={12} strokeWidth={1.6} />
                                </Button>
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
      </div>

      {modalOpen && (
        <Modal title={editing ? `Edit ${editing.name}` : 'Add Device'} onClose={() => setModalOpen(false)}>
          <form onSubmit={handleSave} className="space-y-3">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field label="Name">
                <Input
                  required
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  placeholder="core-rtr-01"
                />
              </Field>
              <Field label="Host or IP">
                <Input
                  required
                  className="font-mono"
                  value={form.host}
                  onChange={(e) => setForm({ ...form, host: e.target.value })}
                  placeholder="10.0.0.1"
                />
              </Field>
              <Field label="SSH Port">
                <Input
                  type="number"
                  min={1}
                  max={65535}
                  className="font-mono tabular-nums"
                  value={form.port}
                  onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
                />
              </Field>
              <Field label="Vendor">
                <Select
                  className="w-full"
                  value={form.vendor}
                  onChange={(e) => setForm({ ...form, vendor: e.target.value as Vendor })}
                >
                  {VENDORS.map((v) => (
                    <option key={v} value={v}>
                      {vendorLabel(v)}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Credential Profile">
                <Select
                  className="w-full"
                  required
                  value={form.credential_profile_id}
                  onChange={(e) => setForm({ ...form, credential_profile_id: e.target.value })}
                >
                  <option value="" disabled>
                    Select profile...
                  </option>
                  {creds.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} ({c.username})
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Poll Interval (sec)">
                <Input
                  type="number"
                  min={60}
                  max={604800}
                  className="font-mono tabular-nums"
                  value={form.poll_interval_seconds}
                  onChange={(e) =>
                    setForm({ ...form, poll_interval_seconds: Number(e.target.value) })
                  }
                />
              </Field>
            </div>

            <div className="flex flex-wrap gap-5 pt-1 text-[12px] text-[var(--fg-secondary)]">
              <label className="inline-flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={form.enabled ?? true}
                  onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
                />
                Polling enabled
              </label>
              <label className="inline-flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={form.allow_legacy_ssh}
                  onChange={(e) => setForm({ ...form, allow_legacy_ssh: e.target.checked })}
                />
                Allow legacy SSH algorithms
              </label>
            </div>

            <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button type="button" variant="secondary" onClick={() => setModalOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" disabled={saving}>
                {saving ? 'Saving...' : editing ? 'Save Changes' : 'Create Device'}
              </Button>
            </div>
          </form>
        </Modal>
      )}

      {importOpen && (
        <Modal title="Bulk Device Import" onClose={() => setImportOpen(false)} maxWidth="max-w-2xl">
          <div className="space-y-3">
            <div className="flex items-center gap-3 text-[12px]">
              <Select
                value={importType}
                onChange={(e) => setImportType(e.target.value as 'text/csv' | 'application/json')}
              >
                <option value="text/csv">CSV</option>
                <option value="application/json">JSON Array</option>
              </Select>
              <span className="font-mono text-[11px] text-[var(--fg-muted)]">
                name,host,port,vendor,credential_profile,poll_interval_seconds
              </span>
            </div>

            <Textarea
              rows={7}
              className="font-mono"
              value={importText}
              onChange={(e) => setImportText(e.target.value)}
              placeholder={
                'name,host,port,vendor,credential_profile,poll_interval_seconds\ncore-ios-1,10.0.0.1,22,cisco_ios,lab-ro,3600'
              }
            />

            {importResult && (
              <div className="space-y-2 rounded border border-[var(--border)] bg-[var(--bg-inset)] p-3 text-[12px]">
                <div className="flex gap-4 font-mono tabular-nums">
                  <span>total: {importResult.total}</span>
                  <span style={{ color: 'var(--ok)' }}>created: {importResult.created}</span>
                  <span>valid: {importResult.valid}</span>
                  <span style={{ color: importResult.failed > 0 ? 'var(--err)' : 'var(--fg-muted)' }}>
                    failed: {importResult.failed}
                  </span>
                </div>
                <div className="max-h-36 overflow-y-auto space-y-1 font-mono text-[11px]">
                  {importResult.results.map((r) => (
                    <div key={r.row}>
                      row {r.row} ({r.name}): {r.status}
                      {r.error ? ` (${r.error})` : ''}
                    </div>
                  ))}
                </div>
              </div>
            )}

            <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button variant="secondary" onClick={() => setImportOpen(false)}>
                Close
              </Button>
              <Button variant="secondary" onClick={() => handleImport(true)}>
                Validate (Dry Run)
              </Button>
              <Button variant="primary" onClick={() => handleImport(false)}>
                Import Devices
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}
