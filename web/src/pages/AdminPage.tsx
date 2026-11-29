import React, { useCallback, useEffect, useState } from 'react';
import { KeyRound, Plus, Trash2 } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { AuditLogDTO, UserDTO, UserRole } from '../api/types';
import { RoleTag } from '../components/Status';
import { formatTimestamp } from '../lib/format';
import {
  Button,
  EmptyState,
  ErrorBanner,
  Field,
  Input,
  Modal,
  PageHeader,
  Select,
  Tabs,
} from '../components/ui';

export function AdminPage() {
  const [tab, setTab] = useState<'users' | 'audit'>('users');
  const [users, setUsers] = useState<UserDTO[]>([]);
  const [logs, setLogs] = useState<AuditLogDTO[]>([]);
  const [actionFilter, setActionFilter] = useState('');
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<UserRole>('operator');

  const [resetUser, setResetUser] = useState<UserDTO | null>(null);
  const [newPassword, setNewPassword] = useState('');

  const load = useCallback(async () => {
    try {
      const [uRes, aRes] = await Promise.all([
        api.listUsers(),
        api.listAuditLogs({ action: actionFilter || undefined, limit: 100 }),
      ]);
      setUsers(uRes.items);
      setLogs(aRes.items);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load admin data');
    }
  }, [actionFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleCreateUser(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await api.createUser({ username, password, role, is_active: true });
      setCreateOpen(false);
      setUsername('');
      setPassword('');
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to create user');
    }
  }

  async function handleRoleChange(u: UserDTO, nextRole: UserRole) {
    try {
      await api.updateUser(u.id, { role: nextRole, is_active: u.is_active });
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update user');
    }
  }

  async function handleToggleActive(u: UserDTO) {
    try {
      await api.updateUser(u.id, { role: u.role, is_active: !u.is_active });
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to toggle status');
    }
  }

  async function handleResetPassword(e: React.FormEvent) {
    e.preventDefault();
    if (!resetUser) return;
    try {
      await api.resetUserPassword(resetUser.id, { password: newPassword });
      setResetUser(null);
      setNewPassword('');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to reset password');
    }
  }

  async function handleDeleteUser(u: UserDTO) {
    if (!window.confirm(`Delete user "${u.username}"?`)) return;
    try {
      await api.deleteUser(u.id);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  }

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Admin"
        meta={<span className="tabular-nums">{users.length} users</span>}
        actions={
          tab === 'users' ? (
            <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus size={14} strokeWidth={1.8} />
              <span>Create User</span>
            </Button>
          ) : null
        }
      />

      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { id: 'users', label: 'Users', count: users.length },
          { id: 'audit', label: 'Audit Log', count: logs.length },
        ]}
      />

      <div className="flex-1 space-y-3 p-5">
        {error && <ErrorBanner message={error} />}

        {tab === 'users' && (
          <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Username</th>
                    <th>Role</th>
                    <th>State</th>
                    <th>Created</th>
                    <th className="text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => (
                    <tr key={u.id}>
                      <td className="font-medium">{u.username}</td>
                      <td>
                        <Select
                          className="h-[26px] text-[12px]"
                          value={u.role}
                          onChange={(e) => handleRoleChange(u, e.target.value as UserRole)}
                        >
                          <option value="admin">admin</option>
                          <option value="operator">operator</option>
                          <option value="auditor">auditor</option>
                        </Select>
                      </td>
                      <td>
                        <button
                          type="button"
                          onClick={() => handleToggleActive(u)}
                          className="inline-flex items-center gap-1.5 text-[12px] font-medium"
                          style={{ color: u.is_active ? 'var(--ok)' : 'var(--fg-muted)' }}
                        >
                          <span
                            className="h-1.5 w-1.5 rounded-full"
                            style={{ backgroundColor: u.is_active ? 'var(--ok)' : 'var(--fg-muted)' }}
                          />
                          {u.is_active ? 'Active' : 'Disabled'}
                        </button>
                      </td>
                      <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                        {formatTimestamp(u.created_at)}
                      </td>
                      <td className="text-right">
                        <div className="inline-flex items-center gap-1">
                          <Button
                            variant="secondary"
                            size="xs"
                            onClick={() => {
                              setResetUser(u);
                              setNewPassword('');
                            }}
                          >
                            <KeyRound size={12} strokeWidth={1.6} />
                            <span>Reset Password</span>
                          </Button>
                          <Button
                            variant="ghost"
                            size="xs"
                            onClick={() => handleDeleteUser(u)}
                            title="Delete user"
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
          </div>
        )}

        {tab === 'audit' && (
          <div className="space-y-3">
            <div className="flex items-center gap-2">
              <Input
                value={actionFilter}
                onChange={(e) => setActionFilter(e.target.value)}
                placeholder="Filter by action (e.g. auth.login, snapshot.download)"
                className="max-w-sm"
              />
            </div>

            <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
              {logs.length === 0 ? (
                <EmptyState message="No audit entries recorded." />
              ) : (
                <div className="overflow-x-auto">
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Timestamp</th>
                        <th>Actor</th>
                        <th>Action</th>
                        <th>Resource</th>
                        <th>Source IP</th>
                        <th>Metadata</th>
                      </tr>
                    </thead>
                    <tbody>
                      {logs.map((l) => (
                        <tr key={l.id}>
                          <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums whitespace-nowrap">
                            {formatTimestamp(l.created_at)}
                          </td>
                          <td className="font-medium">{l.actor_username}</td>
                          <td className="font-mono text-[12px] text-[var(--fg)]">{l.action}</td>
                          <td className="font-mono text-[12px] text-[var(--fg-secondary)]">
                            {l.resource_type}
                            {l.resource_id ? `:${l.resource_id.slice(0, 10)}` : ''}
                          </td>
                          <td className="font-mono text-[12px] text-[var(--fg-muted)] tabular-nums">
                            {l.source_ip}
                          </td>
                          <td className="max-w-xs truncate font-mono text-[11px] text-[var(--fg-muted)]">
                            {Object.keys(l.metadata).length > 0 ? JSON.stringify(l.metadata) : ''}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        )}
      </div>

      {createOpen && (
        <Modal title="Create User" onClose={() => setCreateOpen(false)}>
          <form onSubmit={handleCreateUser} className="space-y-3">
            <Field label="Username">
              <Input
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="netops-alice"
              />
            </Field>
            <Field label="Password">
              <Input
                required
                type="password"
                minLength={8}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
              />
            </Field>
            <Field label="Role">
              <div className="flex items-center gap-3">
                <Select
                  className="flex-1"
                  value={role}
                  onChange={(e) => setRole(e.target.value as UserRole)}
                >
                  <option value="admin">admin</option>
                  <option value="operator">operator</option>
                  <option value="auditor">auditor</option>
                </Select>
                <RoleTag role={role} />
              </div>
            </Field>
            <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary">
                Create User
              </Button>
            </div>
          </form>
        </Modal>
      )}

      {resetUser && (
        <Modal title={`Reset Password for ${resetUser.username}`} onClose={() => setResetUser(null)}>
          <form onSubmit={handleResetPassword} className="space-y-3">
            <Field label="New Password">
              <Input
                required
                type="password"
                minLength={8}
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                placeholder="Minimum 8 characters"
              />
            </Field>
            <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button type="button" variant="secondary" onClick={() => setResetUser(null)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary">
                Update Password
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
