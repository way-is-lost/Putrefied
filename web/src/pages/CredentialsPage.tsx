import { useCallback, useEffect, useState, type FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  KeyRound,
  Loader2,
  Lock,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-react';
import { api, ApiError } from '../api/client';
import type { AuthType, CredentialDTO, CredentialRequest } from '../api/types';

interface CredentialFormState {
  name: string;
  username: string;
  auth_type: AuthType;
  secret: string;
  enable_secret: string;
  clear_enable_secret: boolean;
}

const DEFAULT_FORM: CredentialFormState = {
  name: '',
  username: '',
  auth_type: 'password',
  secret: '',
  enable_secret: '',
  clear_enable_secret: false,
};

export function CredentialsPage() {
  const [credentials, setCredentials] = useState<CredentialDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);

  // Add / Edit modal
  const [modalOpen, setModalOpen] = useState(false);
  const [editingCred, setEditingCred] = useState<CredentialDTO | null>(null);
  const [form, setForm] = useState<CredentialFormState>(DEFAULT_FORM);
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Delete confirmation modal
  const [deleteTarget, setDeleteTarget] = useState<CredentialDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadCredentials = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listCredentials();
      setCredentials(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load credential profiles');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCredentials();
  }, [loadCredentials]);

  function openAddModal() {
    setEditingCred(null);
    setForm(DEFAULT_FORM);
    setFormError(null);
    setModalOpen(true);
  }

  function openEditModal(c: CredentialDTO) {
    setEditingCred(c);
    setForm({
      name: c.name,
      username: c.username,
      auth_type: c.auth_type,
      secret: '',
      enable_secret: '',
      clear_enable_secret: false,
    });
    setFormError(null);
    setModalOpen(true);
  }

  async function handleSaveCredential(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFormError(null);

    if (!editingCred && !form.secret.trim()) {
      setFormError(
        form.auth_type === 'ssh_key'
          ? 'SSH private key is required when creating a credential profile.'
          : 'Password secret is required when creating a credential profile.',
      );
      return;
    }

    const payload: CredentialRequest = {
      name: form.name.trim(),
      username: form.username.trim(),
      auth_type: form.auth_type,
    };

    if (form.secret.trim() !== '') {
      payload.secret = form.secret;
    }
    if (editingCred && form.clear_enable_secret) {
      payload.clear_enable_secret = true;
    } else if (form.enable_secret !== '') {
      payload.enable_secret = form.enable_secret;
    }

    setSaving(true);
    try {
      if (editingCred) {
        await api.updateCredential(editingCred.id, payload);
        setBanner({ kind: 'success', text: `Updated credential profile "${payload.name}".` });
      } else {
        await api.createCredential(payload);
        setBanner({ kind: 'success', text: `Created credential profile "${payload.name}".` });
      }
      setModalOpen(false);
      await loadCredentials();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Failed to save credential profile');
    } finally {
      setSaving(false);
    }
  }

  async function handleConfirmDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteCredential(deleteTarget.id);
      setBanner({ kind: 'success', text: `Deleted credential profile "${deleteTarget.name}".` });
      setDeleteTarget(null);
      await loadCredentials();
    } catch (err) {
      setBanner({
        kind: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to delete credential profile',
      });
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100">
            Credential Profiles
          </h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Encrypted SSH authentication profiles. Secrets are write-only and never returned by the API.
          </p>
        </div>

        <button
          type="button"
          onClick={openAddModal}
          className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold px-4 py-2 text-sm transition-colors"
        >
          <Plus className="w-4 h-4" />
          <span>Add Credential Profile</span>
        </button>
      </div>

      {banner && (
        <div
          role="status"
          className={`flex items-center justify-between gap-3 rounded-xl border px-4 py-3 text-sm ${
            banner.kind === 'success'
              ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-200'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-300'
          }`}
        >
          <div className="flex items-start gap-2.5">
            {banner.kind === 'success' ? (
              <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5 text-cyan-400" />
            ) : (
              <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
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

      {error && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
        >
          <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-400" />
          <span>{error}</span>
        </div>
      )}

      <div className="rounded-xl border border-slate-800 bg-slate-900/70 overflow-hidden">
        {loading ? (
          <div className="flex items-center justify-center py-16 text-slate-400 text-sm gap-2">
            <Loader2 className="w-5 h-5 animate-spin text-cyan-400" />
            <span>Loading credential profiles...</span>
          </div>
        ) : credentials.length === 0 ? (
          <div className="px-6 py-12 text-center text-sm text-slate-400">
            No credential profiles configured yet.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/60 text-xs uppercase tracking-wider text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-4 py-3 font-medium">Name</th>
                  <th className="px-4 py-3 font-medium">Username</th>
                  <th className="px-4 py-3 font-medium">Auth Type</th>
                  <th className="px-4 py-3 font-medium">Enable Secret</th>
                  <th className="px-4 py-3 font-medium">Key Version</th>
                  <th className="px-4 py-3 font-medium">Referencing Devices</th>
                  <th className="px-4 py-3 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {credentials.map((c) => {
                  const inUse = c.device_count > 0;
                  return (
                    <tr key={c.id} className="hover:bg-slate-800/30 transition-colors">
                      <td className="px-4 py-3 font-medium text-slate-100">{c.name}</td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-300">{c.username}</td>
                      <td className="px-4 py-3">
                        <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs font-medium border border-slate-700 bg-slate-800/70 text-slate-200">
                          {c.auth_type === 'ssh_key' ? (
                            <KeyRound className="w-3 h-3 text-cyan-400" />
                          ) : (
                            <Lock className="w-3 h-3 text-cyan-400" />
                          )}
                          <span>{c.auth_type === 'ssh_key' ? 'ssh_key' : 'password'}</span>
                        </span>
                      </td>
                      <td className="px-4 py-3">
                        {c.has_enable_secret ? (
                          <span className="inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium border bg-emerald-500/15 text-emerald-300 border-emerald-500/30">
                            Configured
                          </span>
                        ) : (
                          <span className="inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium border bg-slate-800/60 text-slate-400 border-slate-700">
                            None
                          </span>
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-300">
                        v{c.key_version}
                      </td>
                      <td className="px-4 py-3 text-slate-300">
                        {c.device_count}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => openEditModal(c)}
                            title="Edit credential profile"
                            className="p-1.5 rounded-md text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors"
                          >
                            <Pencil className="w-4 h-4" />
                          </button>

                          <button
                            type="button"
                            disabled={inUse}
                            onClick={() => setDeleteTarget(c)}
                            title={
                              inUse
                                ? `Cannot delete: referenced by ${c.device_count} device(s)`
                                : 'Delete credential profile'
                            }
                            className={`p-1.5 rounded-md transition-colors ${
                              inUse
                                ? 'text-slate-600 cursor-not-allowed'
                                : 'text-slate-400 hover:text-rose-300 hover:bg-slate-800'
                            }`}
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                          {inUse && (
                            <span className="text-[11px] text-amber-300/90">
                              In use ({c.device_count})
                            </span>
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
      </div>

      {/* Add / Edit Credential Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-lg rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-6 py-4 border-b border-slate-800">
              <h2 className="text-lg font-semibold text-slate-100">
                {editingCred
                  ? `Edit Credential Profile: ${editingCred.name}`
                  : 'Add Credential Profile'}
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

            <form onSubmit={(e) => void handleSaveCredential(e)} className="p-6 space-y-4">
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
                    Profile Name
                  </label>
                  <input
                    type="text"
                    required
                    value={form.name}
                    onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                    placeholder="cisco-readonly-prod"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    SSH Username
                  </label>
                  <input
                    type="text"
                    required
                    value={form.username}
                    onChange={(e) => setForm((f) => ({ ...f, username: e.target.value }))}
                    placeholder="netops_ro"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-mono text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1.5">
                  Authentication Type
                </label>
                <div className="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5">
                  <button
                    type="button"
                    onClick={() => setForm((f) => ({ ...f, auth_type: 'password', secret: '' }))}
                    className={`px-3.5 py-1.5 text-xs font-medium rounded-md transition-colors ${
                      form.auth_type === 'password'
                        ? 'bg-cyan-500/20 text-cyan-300'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    Password
                  </button>
                  <button
                    type="button"
                    onClick={() => setForm((f) => ({ ...f, auth_type: 'ssh_key', secret: '' }))}
                    className={`px-3.5 py-1.5 text-xs font-medium rounded-md transition-colors ${
                      form.auth_type === 'ssh_key'
                        ? 'bg-cyan-500/20 text-cyan-300'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    SSH Private Key
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-300 mb-1">
                  {form.auth_type === 'ssh_key' ? 'SSH Private Key (PEM)' : 'SSH Password'}
                  {editingCred && (
                    <span className="ml-1.5 font-normal text-slate-400">
                      (optional — leave blank to keep existing)
                    </span>
                  )}
                </label>
                {form.auth_type === 'ssh_key' ? (
                  <textarea
                    rows={5}
                    required={!editingCred}
                    value={form.secret}
                    onChange={(e) => setForm((f) => ({ ...f, secret: e.target.value }))}
                    placeholder={
                      editingCred
                        ? 'Leave blank to keep existing private key'
                        : '-----BEGIN OPENSSH PRIVATE KEY-----\n...'
                    }
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-mono text-slate-100 placeholder-slate-600 focus:border-cyan-500 focus:outline-none"
                  />
                ) : (
                  <input
                    type="password"
                    required={!editingCred}
                    autoComplete="new-password"
                    value={form.secret}
                    onChange={(e) => setForm((f) => ({ ...f, secret: e.target.value }))}
                    placeholder={
                      editingCred ? 'Leave blank to keep existing password' : 'Enter SSH password'
                    }
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-600 focus:border-cyan-500 focus:outline-none"
                  />
                )}
              </div>

              <div className="space-y-2">
                <label className="block text-xs font-medium text-slate-300">
                  Enable Secret
                  <span className="ml-1.5 font-normal text-slate-400">
                    (optional
                    {editingCred?.has_enable_secret ? ' — currently configured' : ''})
                  </span>
                </label>
                <input
                  type="password"
                  autoComplete="new-password"
                  disabled={Boolean(editingCred && form.clear_enable_secret)}
                  value={form.enable_secret}
                  onChange={(e) => setForm((f) => ({ ...f, enable_secret: e.target.value }))}
                  placeholder={
                    editingCred?.has_enable_secret
                      ? 'Leave blank to keep existing enable secret'
                      : 'Optional enable/privileged password'
                  }
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-600 focus:border-cyan-500 focus:outline-none disabled:opacity-50"
                />

                {editingCred?.has_enable_secret && (
                  <label className="inline-flex items-center gap-2 text-xs text-slate-300 cursor-pointer pt-1">
                    <input
                      type="checkbox"
                      checked={form.clear_enable_secret}
                      onChange={(e) =>
                        setForm((f) => ({
                          ...f,
                          clear_enable_secret: e.target.checked,
                          enable_secret: e.target.checked ? '' : f.enable_secret,
                        }))
                      }
                      className="rounded border-slate-700 bg-slate-950 text-cyan-500 focus:ring-cyan-500"
                    />
                    <span>Clear existing enable secret</span>
                  </label>
                )}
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
                  <span>{editingCred ? 'Save Changes' : 'Create Profile'}</span>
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
            <h2 className="text-lg font-semibold text-slate-100">Delete Credential Profile</h2>
            <p className="text-sm text-slate-300">
              Are you sure you want to delete credential profile{' '}
              <span className="font-semibold text-white">{deleteTarget.name}</span>?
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
                <span>Delete Profile</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
