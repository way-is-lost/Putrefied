import { useCallback, useEffect, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  KeyRound,
  RefreshCw,
  ScrollText,
  Search,
  ShieldAlert,
  Trash2,
  UserPlus,
  Users,
  X,
} from 'lucide-react';
import { ApiError, api } from '../api/client';
import type { AuditLogDTO, UserDTO, UserRole } from '../api/types';
import { useAuth } from '../auth/AuthContext';

const ROLES: UserRole[] = ['admin', 'operator', 'auditor'];
const AUDIT_PAGE_SIZES = [25, 50, 100];

type AdminTab = 'users' | 'audit';

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return fallback;
}

function formatTimestamp(value: string): string {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString();
}

function roleBadgeClass(role: UserRole): string {
  switch (role) {
    case 'admin':
      return 'bg-rose-500/15 text-rose-300 border-rose-500/30';
    case 'operator':
      return 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30';
    case 'auditor':
      return 'bg-slate-700/50 text-slate-300 border-slate-600/50';
  }
}

export function AdminPage() {
  const { user: currentUser, hasRole } = useAuth();
  const isAdmin = hasRole('admin');

  const [activeTab, setActiveTab] = useState<AdminTab>('users');
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);

  // Users state
  const [users, setUsers] = useState<UserDTO[]>([]);
  const [usersLoading, setUsersLoading] = useState(true);
  const [updatingUserId, setUpdatingUserId] = useState<string | null>(null);
  const [deletingUserId, setDeletingUserId] = useState<string | null>(null);
  const [confirmDeleteUser, setConfirmDeleteUser] = useState<UserDTO | null>(null);

  // Create User Modal
  const [createOpen, setCreateOpen] = useState(false);
  const [newUsername, setNewUsername] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [newRole, setNewRole] = useState<UserRole>('operator');
  const [newActive, setNewActive] = useState(true);
  const [creatingUser, setCreatingUser] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  // Reset Password Modal
  const [resetTarget, setResetTarget] = useState<UserDTO | null>(null);
  const [resetPassword, setResetPassword] = useState('');
  const [resetConfirm, setResetConfirm] = useState('');
  const [resettingPassword, setResettingPassword] = useState(false);
  const [resetError, setResetError] = useState<string | null>(null);

  // Audit Logs state
  const [auditLogs, setAuditLogs] = useState<AuditLogDTO[]>([]);
  const [auditTotal, setAuditTotal] = useState(0);
  const [auditLoading, setAuditLoading] = useState(false);
  const [actorInput, setActorInput] = useState('');
  const [actionInput, setActionInput] = useState('');
  const [appliedActor, setAppliedActor] = useState('');
  const [appliedAction, setAppliedAction] = useState('');
  const [auditLimit, setAuditLimit] = useState(25);
  const [auditOffset, setAuditOffset] = useState(0);

  const loadUsers = useCallback(async () => {
    if (!isAdmin) return;
    setUsersLoading(true);
    setError(null);
    try {
      const res = await api.listUsers();
      setUsers(res.items);
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to load users'));
    } finally {
      setUsersLoading(false);
    }
  }, [isAdmin]);

  const loadAuditLogs = useCallback(async () => {
    if (!isAdmin) return;
    setAuditLoading(true);
    setError(null);
    try {
      const res = await api.listAuditLogs({
        actor_username: appliedActor || undefined,
        action: appliedAction || undefined,
        limit: auditLimit,
        offset: auditOffset,
      });
      setAuditLogs(res.items);
      setAuditTotal(res.total);
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to load audit logs'));
    } finally {
      setAuditLoading(false);
    }
  }, [isAdmin, appliedActor, appliedAction, auditLimit, auditOffset]);

  useEffect(() => {
    if (!isAdmin) return;
    if (activeTab === 'users') {
      void loadUsers();
    } else {
      void loadAuditLogs();
    }
  }, [isAdmin, activeTab, loadUsers, loadAuditLogs]);

  if (!isAdmin) {
    return (
      <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-8 text-center space-y-2">
        <ShieldAlert className="w-8 h-8 text-rose-400 mx-auto" />
        <h1 className="text-lg font-semibold text-slate-100">Administrator Access Required</h1>
        <p className="text-sm text-slate-400">
          Only administrators can manage user accounts and view immutable audit logs.
        </p>
      </div>
    );
  }

  const openCreateModal = () => {
    setNewUsername('');
    setNewPassword('');
    setNewRole('operator');
    setNewActive(true);
    setCreateError(null);
    setCreateOpen(true);
  };

  const handleCreateUser = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreateError(null);

    const trimmedUsername = newUsername.trim();
    if (!trimmedUsername) {
      setCreateError('Username is required.');
      return;
    }
    if (newPassword.length < 8) {
      setCreateError('Password must be at least 8 characters.');
      return;
    }

    setCreatingUser(true);
    try {
      const created = await api.createUser({
        username: trimmedUsername,
        password: newPassword,
        role: newRole,
        is_active: newActive,
      });
      setCreateOpen(false);
      setBanner(`Created user "${created.username}" (${created.role}).`);
      await loadUsers();
    } catch (err) {
      setCreateError(extractErrorMessage(err, 'Failed to create user'));
    } finally {
      setCreatingUser(false);
    }
  };

  const handleUpdateUser = async (target: UserDTO, nextRole: UserRole, nextActive: boolean) => {
    setUpdatingUserId(target.id);
    setError(null);
    setBanner(null);
    try {
      const updated = await api.updateUser(target.id, {
        role: nextRole,
        is_active: nextActive,
      });
      setUsers((prev) => prev.map((u) => (u.id === updated.id ? updated : u)));
      setBanner(
        `Updated "${updated.username}": role ${updated.role}, ${updated.is_active ? 'active' : 'disabled'}.`,
      );
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to update user'));
    } finally {
      setUpdatingUserId(null);
    }
  };

  const openResetPasswordModal = (target: UserDTO) => {
    setResetTarget(target);
    setResetPassword('');
    setResetConfirm('');
    setResetError(null);
  };

  const handleResetPassword = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!resetTarget) return;
    setResetError(null);

    if (resetPassword.length < 8) {
      setResetError('New password must be at least 8 characters.');
      return;
    }
    if (resetPassword !== resetConfirm) {
      setResetError('Passwords do not match.');
      return;
    }

    setResettingPassword(true);
    try {
      await api.resetUserPassword(resetTarget.id, { password: resetPassword });
      const username = resetTarget.username;
      setResetTarget(null);
      setBanner(`Password reset for "${username}". Existing sessions were invalidated.`);
    } catch (err) {
      setResetError(extractErrorMessage(err, 'Failed to reset user password'));
    } finally {
      setResettingPassword(false);
    }
  };

  const handleDeleteUser = async (target: UserDTO) => {
    setDeletingUserId(target.id);
    setError(null);
    setBanner(null);
    try {
      await api.deleteUser(target.id);
      setConfirmDeleteUser(null);
      setBanner(`Deleted user "${target.username}".`);
      await loadUsers();
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to delete user'));
    } finally {
      setDeletingUserId(null);
    }
  };

  const handleAuditFilterSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setAppliedActor(actorInput.trim());
    setAppliedAction(actionInput.trim());
    setAuditOffset(0);
  };

  const handleClearAuditFilters = () => {
    setActorInput('');
    setActionInput('');
    setAppliedActor('');
    setAppliedAction('');
    setAuditOffset(0);
  };

  const auditStartRow = auditTotal === 0 ? 0 : auditOffset + 1;
  const auditEndRow = Math.min(auditOffset + auditLogs.length, auditTotal);
  const auditHasPrev = auditOffset > 0;
  const auditHasNext = auditOffset + auditLimit < auditTotal;

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100 flex items-center gap-2.5">
            <Users className="w-6 h-6 text-cyan-400" />
            Admin &amp; Audit Logs
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Manage RBAC user accounts and inspect append-only security audit trails.
          </p>
        </div>

        <div className="flex items-center gap-2">
          {activeTab === 'users' ? (
            <button
              type="button"
              onClick={openCreateModal}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-cyan-500 text-slate-950 hover:bg-cyan-400 transition-colors"
            >
              <UserPlus className="w-4 h-4" />
              Create User
            </button>
          ) : (
            <button
              type="button"
              onClick={() => void loadAuditLogs()}
              disabled={auditLoading}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-50 transition-colors"
            >
              <RefreshCw className={`w-4 h-4 ${auditLoading ? 'animate-spin' : ''}`} />
              Refresh
            </button>
          )}
        </div>
      </div>

      {error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200 flex items-center justify-between">
          <span>{error}</span>
          <button
            type="button"
            onClick={() => setError(null)}
            className="text-rose-300 hover:text-white"
            aria-label="Dismiss error"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {banner && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200 flex items-center justify-between">
          <span>{banner}</span>
          <button
            type="button"
            onClick={() => setBanner(null)}
            className="text-emerald-300 hover:text-white"
            aria-label="Dismiss notice"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* Tabs */}
      <div className="flex items-center gap-1 border-b border-slate-800">
        <button
          type="button"
          onClick={() => setActiveTab('users')}
          className={`inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
            activeTab === 'users'
              ? 'border-cyan-400 text-cyan-300'
              : 'border-transparent text-slate-400 hover:text-slate-200'
          }`}
        >
          <Users className="w-4 h-4" />
          User Management ({users.length})
        </button>
        <button
          type="button"
          onClick={() => setActiveTab('audit')}
          className={`inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
            activeTab === 'audit'
              ? 'border-cyan-400 text-cyan-300'
              : 'border-transparent text-slate-400 hover:text-slate-200'
          }`}
        >
          <ScrollText className="w-4 h-4" />
          Audit Logs
        </button>
      </div>

      {/* Tab Content */}
      {activeTab === 'users' ? (
        <div className="rounded-xl border border-slate-800 bg-slate-900/60 overflow-hidden">
          {usersLoading && users.length === 0 ? (
            <div className="p-10 text-center text-sm text-slate-400">Loading users...</div>
          ) : users.length === 0 ? (
            <div className="p-10 text-center text-sm text-slate-400">No users found.</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-slate-950/60 border-b border-slate-800 text-xs uppercase tracking-wider text-slate-400">
                  <tr>
                    <th className="px-4 py-3 font-medium">Username</th>
                    <th className="px-4 py-3 font-medium">Role</th>
                    <th className="px-4 py-3 font-medium">Active Status</th>
                    <th className="px-4 py-3 font-medium">Created</th>
                    <th className="px-4 py-3 font-medium text-right">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/80">
                  {users.map((u) => {
                    const isSelf = currentUser?.id === u.id;
                    const isBusy = updatingUserId === u.id;
                    return (
                      <tr key={u.id} className="hover:bg-slate-800/30 transition-colors">
                        <td className="px-4 py-3 whitespace-nowrap">
                          <div className="flex items-center gap-2">
                            <span className="font-medium text-slate-100">{u.username}</span>
                            {isSelf && (
                              <span className="px-2 py-0.5 rounded-full text-[10px] font-semibold uppercase bg-cyan-500/15 text-cyan-300 border border-cyan-500/30">
                                You
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap">
                          <div className="flex items-center gap-2">
                            <select
                              aria-label={`Role for ${u.username}`}
                              value={u.role}
                              disabled={isBusy}
                              onChange={(e) =>
                                void handleUpdateUser(u, e.target.value as UserRole, u.is_active)
                              }
                              className={`rounded-lg border px-2.5 py-1 text-xs font-medium bg-slate-950 focus:outline-none focus:border-cyan-500 disabled:opacity-50 ${roleBadgeClass(u.role)}`}
                            >
                              {ROLES.map((role) => (
                                <option key={role} value={role} className="bg-slate-900 text-slate-100">
                                  {role}
                                </option>
                              ))}
                            </select>
                          </div>
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap">
                          <button
                            type="button"
                            disabled={isBusy}
                            onClick={() => void handleUpdateUser(u, u.role, !u.is_active)}
                            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium border transition-colors disabled:opacity-50 ${
                              u.is_active
                                ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30 hover:bg-emerald-500/25'
                                : 'bg-slate-800 text-slate-400 border-slate-700 hover:bg-slate-700'
                            }`}
                          >
                            <span
                              className={`w-1.5 h-1.5 rounded-full ${
                                u.is_active ? 'bg-emerald-400' : 'bg-slate-500'
                              }`}
                            />
                            {isBusy ? 'Saving...' : u.is_active ? 'Active' : 'Disabled'}
                          </button>
                        </td>
                        <td className="px-4 py-3 text-xs text-slate-400 whitespace-nowrap">
                          {formatTimestamp(u.created_at)}
                        </td>
                        <td className="px-4 py-3 text-right whitespace-nowrap">
                          <div className="inline-flex items-center gap-1.5">
                            <button
                              type="button"
                              onClick={() => openResetPasswordModal(u)}
                              title="Reset password"
                              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 transition-colors"
                            >
                              <KeyRound className="w-3.5 h-3.5" />
                              Reset Password
                            </button>
                            <button
                              type="button"
                              disabled={isSelf}
                              onClick={() => setConfirmDeleteUser(u)}
                              title={
                                isSelf ? 'You cannot delete your own account' : 'Delete user'
                              }
                              className="p-1.5 rounded-lg text-slate-300 hover:text-rose-300 hover:bg-slate-800 disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
                            >
                              <Trash2 className="w-4 h-4" />
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-4">
          {/* Audit Log Filters */}
          <form
            onSubmit={handleAuditFilterSubmit}
            className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between"
          >
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 flex-1">
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1">
                  Actor Username
                </label>
                <input
                  type="text"
                  value={actorInput}
                  onChange={(e) => setActorInput(e.target.value)}
                  placeholder="e.g. admin"
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-xs text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1">Action</label>
                <input
                  type="text"
                  value={actionInput}
                  onChange={(e) => setActionInput(e.target.value)}
                  placeholder="e.g. user.created, device.deleted"
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-xs font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <div className="flex items-center gap-2 text-xs text-slate-400 mr-2">
                <label htmlFor="audit-page-size">Per page:</label>
                <select
                  id="audit-page-size"
                  value={auditLimit}
                  onChange={(e) => {
                    setAuditLimit(Number(e.target.value));
                    setAuditOffset(0);
                  }}
                  className="rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-2 text-xs text-slate-200 focus:outline-none focus:border-cyan-500"
                >
                  {AUDIT_PAGE_SIZES.map((size) => (
                    <option key={size} value={size}>
                      {size}
                    </option>
                  ))}
                </select>
              </div>
              <button
                type="submit"
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold bg-cyan-500 text-slate-950 hover:bg-cyan-400 transition-colors"
              >
                <Search className="w-3.5 h-3.5" />
                Filter
              </button>
              {(appliedActor || appliedAction) && (
                <button
                  type="button"
                  onClick={handleClearAuditFilters}
                  className="px-3 py-2 rounded-lg text-xs font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 transition-colors"
                >
                  Clear
                </button>
              )}
            </div>
          </form>

          {/* Audit Log Table */}
          <div className="rounded-xl border border-slate-800 bg-slate-900/60 overflow-hidden">
            {auditLoading && auditLogs.length === 0 ? (
              <div className="p-10 text-center text-sm text-slate-400">Loading audit logs...</div>
            ) : auditLogs.length === 0 ? (
              <div className="p-10 text-center text-sm text-slate-400">
                No audit log entries match the current filters.
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="bg-slate-950/60 border-b border-slate-800 text-xs uppercase tracking-wider text-slate-400">
                    <tr>
                      <th className="px-4 py-3 font-medium">Timestamp</th>
                      <th className="px-4 py-3 font-medium">Actor</th>
                      <th className="px-4 py-3 font-medium">Action</th>
                      <th className="px-4 py-3 font-medium">Resource</th>
                      <th className="px-4 py-3 font-medium">Source IP</th>
                      <th className="px-4 py-3 font-medium">Metadata</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/80">
                    {auditLogs.map((log) => {
                      const hasMeta = log.metadata && Object.keys(log.metadata).length > 0;
                      return (
                        <tr key={log.id} className="hover:bg-slate-800/30 transition-colors">
                          <td className="px-4 py-3 align-top text-xs text-slate-300 whitespace-nowrap">
                            {formatTimestamp(log.created_at)}
                          </td>
                          <td className="px-4 py-3 align-top text-xs font-medium text-slate-100 whitespace-nowrap">
                            {log.actor_username || '-'}
                          </td>
                          <td className="px-4 py-3 align-top whitespace-nowrap">
                            <code className="px-2 py-0.5 rounded bg-slate-800 text-cyan-300 font-mono text-xs">
                              {log.action}
                            </code>
                          </td>
                          <td className="px-4 py-3 align-top text-xs">
                            <div className="text-slate-200 font-medium">{log.resource_type}</div>
                            <div className="font-mono text-[11px] text-slate-400 break-all">
                              {log.resource_id}
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top font-mono text-xs text-slate-300 whitespace-nowrap">
                            {log.source_ip || '-'}
                          </td>
                          <td className="px-4 py-3 align-top max-w-md">
                            {hasMeta ? (
                              <pre className="p-2 rounded bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 overflow-x-auto whitespace-pre-wrap break-all">
                                {JSON.stringify(log.metadata, null, 2)}
                              </pre>
                            ) : (
                              <span className="text-xs text-slate-500">{'{}'}</span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}

            <div className="px-4 py-3 border-t border-slate-800 bg-slate-950/40 flex items-center justify-between text-xs text-slate-400">
              <div>
                Showing <span className="font-medium text-slate-200">{auditStartRow}</span>–
                <span className="font-medium text-slate-200">{auditEndRow}</span> of{' '}
                <span className="font-medium text-slate-200">{auditTotal}</span> events
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={!auditHasPrev || auditLoading}
                  onClick={() => setAuditOffset((prev) => Math.max(0, prev - auditLimit))}
                  className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                >
                  <ChevronLeft className="w-3.5 h-3.5" />
                  Prev
                </button>
                <button
                  type="button"
                  disabled={!auditHasNext || auditLoading}
                  onClick={() => setAuditOffset((prev) => prev + auditLimit)}
                  className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                >
                  Next
                  <ChevronRight className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Create User Modal */}
      {createOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-6 py-4 border-b border-slate-800 flex items-center justify-between">
              <h2 className="text-lg font-semibold text-slate-100">Create User</h2>
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800"
                aria-label="Close modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={(e) => void handleCreateUser(e)} className="p-6 space-y-4">
              {createError && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                  {createError}
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">Username</label>
                <input
                  type="text"
                  required
                  value={newUsername}
                  onChange={(e) => setNewUsername(e.target.value)}
                  placeholder="netops-alice"
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">
                  Password (minimum 8 characters)
                </label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="••••••••"
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">Role</label>
                <select
                  value={newRole}
                  onChange={(e) => setNewRole(e.target.value as UserRole)}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                >
                  {ROLES.map((r) => (
                    <option key={r} value={r}>
                      {r}
                    </option>
                  ))}
                </select>
              </div>

              <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                <input
                  type="checkbox"
                  checked={newActive}
                  onChange={(e) => setNewActive(e.target.checked)}
                  className="accent-cyan-400"
                />
                Account active immediately
              </label>

              <div className="pt-2 border-t border-slate-800 flex items-center justify-end gap-3">
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={creatingUser}
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-cyan-500 text-slate-950 hover:bg-cyan-400 disabled:opacity-50"
                >
                  {creatingUser ? 'Creating...' : 'Create User'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Reset Password Modal */}
      {resetTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-6 py-4 border-b border-slate-800 flex items-center justify-between">
              <h2 className="text-lg font-semibold text-slate-100">
                Reset Password: {resetTarget.username}
              </h2>
              <button
                type="button"
                onClick={() => setResetTarget(null)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800"
                aria-label="Close modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={(e) => void handleResetPassword(e)} className="p-6 space-y-4">
              {resetError && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                  {resetError}
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">
                  New Password (minimum 8 characters)
                </label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={resetPassword}
                  onChange={(e) => setResetPassword(e.target.value)}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">
                  Confirm Password
                </label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={resetConfirm}
                  onChange={(e) => setResetConfirm(e.target.value)}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                />
              </div>

              <div className="pt-2 border-t border-slate-800 flex items-center justify-end gap-3">
                <button
                  type="button"
                  onClick={() => setResetTarget(null)}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={resettingPassword}
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-cyan-500 text-slate-950 hover:bg-cyan-400 disabled:opacity-50"
                >
                  {resettingPassword ? 'Resetting...' : 'Reset Password'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Delete User Confirmation Modal */}
      {confirmDeleteUser && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 space-y-4 shadow-2xl">
            <h3 className="text-lg font-semibold text-slate-100">Delete User</h3>
            <p className="text-sm text-slate-300">
              Delete user account{' '}
              <span className="font-semibold text-cyan-300">{confirmDeleteUser.username}</span> (
              {confirmDeleteUser.role})? This action cannot be undone.
            </p>
            <div className="flex items-center justify-end gap-3 pt-2">
              <button
                type="button"
                onClick={() => setConfirmDeleteUser(null)}
                className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={deletingUserId === confirmDeleteUser.id}
                onClick={() => void handleDeleteUser(confirmDeleteUser)}
                className="px-4 py-2 rounded-lg text-sm font-semibold bg-rose-500 text-white hover:bg-rose-400 disabled:opacity-50"
              >
                {deletingUserId === confirmDeleteUser.id ? 'Deleting...' : 'Delete User'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default AdminPage;
