import React, { useCallback, useEffect, useState } from 'react';
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { AuthType, CredentialDTO, CredentialRequest } from '../api/types';
import { formatRelativeTime, formatTimestamp } from '../lib/format';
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

export function CredentialsPage() {
  const [creds, setCreds] = useState<CredentialDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<CredentialDTO | null>(null);
  const [form, setForm] = useState<CredentialRequest>({
    name: '',
    username: '',
    auth_type: 'password',
    secret: '',
    enable_secret: '',
    clear_enable_secret: false,
  });

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listCredentials();
      setCreds(res.items);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load credentials');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm({
      name: '',
      username: '',
      auth_type: 'password',
      secret: '',
      enable_secret: '',
      clear_enable_secret: false,
    });
    setModalOpen(true);
  }

  function openEdit(c: CredentialDTO) {
    setEditing(c);
    setForm({
      name: c.name,
      username: c.username,
      auth_type: c.auth_type,
      secret: '',
      enable_secret: '',
      clear_enable_secret: false,
    });
    setModalOpen(true);
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      if (editing) {
        await api.updateCredential(editing.id, form);
      } else {
        await api.createCredential(form);
      }
      setModalOpen(false);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save credential profile');
    }
  }

  async function handleDelete(c: CredentialDTO) {
    if (!window.confirm(`Delete credential profile "${c.name}"?`)) return;
    try {
      await api.deleteCredential(c.id);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Credentials"
        meta={<span className="tabular-nums">{creds.length} profiles</span>}
        actions={
          <Button variant="primary" size="sm" onClick={openCreate}>
            <Plus size={14} strokeWidth={1.8} />
            <span>Add Credential</span>
          </Button>
        }
      />

      <div className="flex-1 space-y-3 p-5">
        {error && <ErrorBanner message={error} />}

        <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
          {loading ? (
            <div className="px-4 py-6 text-[13px] text-[var(--fg-muted)]">Loading...</div>
          ) : creds.length === 0 ? (
            <EmptyState message="No credential profiles configured." />
          ) : (
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Profile</th>
                    <th>Username</th>
                    <th>Auth Method</th>
                    <th>Enable Secret</th>
                    <th>Key Ver</th>
                    <th>Devices</th>
                    <th>Updated</th>
                    <th className="text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {creds.map((c) => (
                    <tr key={c.id}>
                      <td className="font-medium">{c.name}</td>
                      <td className="font-mono text-[12px] text-[var(--fg-secondary)]">
                        {c.username}
                      </td>
                      <td className="text-[12px] text-[var(--fg-secondary)]">
                        {c.auth_type === 'ssh_key' ? 'SSH Key' : 'Password'}
                      </td>
                      <td className="text-[12px] text-[var(--fg-secondary)]">
                        {c.has_enable_secret ? 'Configured' : 'None'}
                      </td>
                      <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                        v{c.key_version}
                      </td>
                      <td className="font-mono text-[12px] tabular-nums">{c.device_count}</td>
                      <td
                        className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums"
                        title={formatTimestamp(c.updated_at)}
                      >
                        {formatRelativeTime(c.updated_at)}
                      </td>
                      <td className="text-right">
                        <div className="inline-flex items-center gap-1">
                          <Button variant="ghost" size="xs" onClick={() => openEdit(c)} title="Edit">
                            <Pencil size={12} strokeWidth={1.6} />
                          </Button>
                          <Button
                            variant="ghost"
                            size="xs"
                            disabled={c.device_count > 0}
                            title={
                              c.device_count > 0
                                ? 'In use by one or more devices'
                                : 'Delete profile'
                            }
                            onClick={() => handleDelete(c)}
                            className="hover:text-[var(--err)]"
                          >
                            <Trash2 size={12} strokeWidth={1.6} />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>

      {modalOpen && (
        <Modal
          title={editing ? `Edit ${editing.name}` : 'Add Credential Profile'}
          onClose={() => setModalOpen(false)}
        >
          <form onSubmit={handleSubmit} className="space-y-3">
            <Field label="Profile Name">
              <Input
                required
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="cisco-readonly-prod"
              />
            </Field>

            <div className="grid grid-cols-2 gap-3">
              <Field label="SSH Username">
                <Input
                  required
                  className="font-mono"
                  value={form.username}
                  onChange={(e) => setForm({ ...form, username: e.target.value })}
                  placeholder="netops_ro"
                />
              </Field>
              <Field label="Auth Type">
                <Select
                  className="w-full"
                  value={form.auth_type}
                  onChange={(e) =>
                    setForm({ ...form, auth_type: e.target.value as AuthType, secret: '' })
                  }
                >
                  <option value="password">Password</option>
                  <option value="ssh_key">SSH Private Key</option>
                </Select>
              </Field>
            </div>

            <Field
              label={form.auth_type === 'ssh_key' ? 'PEM / OpenSSH Private Key' : 'SSH Password'}
              hint={editing ? 'leave blank to keep existing' : undefined}
            >
              {form.auth_type === 'ssh_key' ? (
                <Textarea
                  rows={5}
                  required={!editing}
                  className="font-mono"
                  value={form.secret ?? ''}
                  onChange={(e) => setForm({ ...form, secret: e.target.value })}
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                />
              ) : (
                <Input
                  type="password"
                  required={!editing}
                  value={form.secret ?? ''}
                  onChange={(e) => setForm({ ...form, secret: e.target.value })}
                  placeholder="Enter SSH password"
                />
              )}
            </Field>

            <Field label="Enable Secret" hint="optional">
              <Input
                type="password"
                value={form.enable_secret ?? ''}
                onChange={(e) => setForm({ ...form, enable_secret: e.target.value })}
                placeholder="Optional enable/privileged password"
              />
            </Field>

            {editing?.has_enable_secret && (
              <label className="inline-flex items-center gap-2 text-[12px] text-[var(--fg-secondary)]">
                <input
                  type="checkbox"
                  checked={form.clear_enable_secret ?? false}
                  onChange={(e) => setForm({ ...form, clear_enable_secret: e.target.checked })}
                />
                Clear stored enable secret
              </label>
            )}

            <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button type="button" variant="secondary" onClick={() => setModalOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary">
                {editing ? 'Save Changes' : 'Create Profile'}
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
