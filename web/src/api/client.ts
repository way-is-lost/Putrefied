import type {
  AuditLogDTO,
  BackupAllResponse,
  BackupJobDTO,
  BulkImportResponse,
  ComplianceRuleDTO,
  ComplianceRuleRequest,
  ComplianceSummaryDTO,
  CreateUserRequest,
  CredentialDTO,
  CredentialRequest,
  DashboardSummaryDTO,
  DeviceDTO,
  DeviceRequest,
  DeviceViolationDTO,
  ErrorEnvelope,
  ListEnvelope,
  LoginRequest,
  NetworkMapDTO,
  ReachabilityResponse,
  ReevaluateResponse,
  ResetPasswordRequest,
  RuleTestRequest,
  RuleTestResponse,
  SnapshotDetailDTO,
  SnapshotDiffResponse,
  SnapshotMetaDTO,
  TestSSHResponse,
  TOMLImportRequest,
  TOMLImportResponse,
  UpdateUserRequest,
  UserDTO,
} from './types';

export class ApiError extends Error {
  status: number;
  code: string;
  details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(`/api/v1${path}`, {
    ...init,
    credentials: 'include',
    headers,
  });

  if (!res.ok) {
    let code = 'HTTP_ERROR';
    let message = res.statusText || 'Request failed';
    let details: unknown;
    try {
      const env = (await res.json()) as Partial<ErrorEnvelope>;
      if (env.error) {
        code = env.error.code || code;
        message = env.error.message || message;
        details = env.error.details;
      }
    } catch {
      // keep fallback status text
    }
    throw new ApiError(res.status, code, message, details);
  }

  return (await res.json()) as T;
}

export const api = {
  // Auth
  login: (body: LoginRequest) =>
    request<UserDTO>('/auth/login', { method: 'POST', body: JSON.stringify(body) }),
  logout: () => request<{ status: string }>('/auth/logout', { method: 'POST' }),
  me: () => request<UserDTO>('/auth/me'),

  // Dashboard
  dashboardSummary: () => request<DashboardSummaryDTO>('/dashboard/summary'),

  // Credentials
  listCredentials: () => request<ListEnvelope<CredentialDTO>>('/credentials'),
  createCredential: (body: CredentialRequest) =>
    request<CredentialDTO>('/credentials', { method: 'POST', body: JSON.stringify(body) }),
  updateCredential: (id: string, body: CredentialRequest) =>
    request<CredentialDTO>(`/credentials/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteCredential: (id: string) =>
    request<{ status: string }>(`/credentials/${id}`, { method: 'DELETE' }),

  // Devices
  listDevices: (params?: { search?: string; vendor?: string; compliance_status?: string; limit?: number; offset?: number }) => {
    const qs = new URLSearchParams();
    if (params?.search) qs.set('search', params.search);
    if (params?.vendor) qs.set('vendor', params.vendor);
    if (params?.compliance_status) qs.set('compliance_status', params.compliance_status);
    if (params?.limit) qs.set('limit', String(params.limit));
    if (params?.offset) qs.set('offset', String(params.offset));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<ListEnvelope<DeviceDTO>>(`/devices${suffix}`);
  },
  getDevice: (id: string) => request<DeviceDTO>(`/devices/${id}`),
  createDevice: (body: DeviceRequest) =>
    request<DeviceDTO>('/devices', { method: 'POST', body: JSON.stringify(body) }),
  updateDevice: (id: string, body: DeviceRequest) =>
    request<DeviceDTO>(`/devices/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteDevice: (id: string) =>
    request<{ status: string }>(`/devices/${id}`, { method: 'DELETE' }),
  importDevices: (payload: string, contentType: 'text/csv' | 'application/json', dryRun: boolean) =>
    request<BulkImportResponse>(`/devices/import${dryRun ? '?dry_run=true' : ''}`, {
      method: 'POST',
      headers: { 'Content-Type': contentType },
      body: payload,
    }),
  testSSH: (id: string) =>
    request<TestSSHResponse>(`/devices/${id}/test-ssh`, { method: 'POST' }),
  reachability: (id: string) =>
    request<ReachabilityResponse>(`/devices/${id}/reachability`, { method: 'POST' }),
  networkTopology: () => request<NetworkMapDTO>('/network/topology'),
  labStatus: () => request<{ enabled: boolean }>('/lab/status'),
  labScenario: (scenario: 'telnet' | 'restore') =>
    request<{ status: string }>('/lab/scenario', { method: 'POST', body: JSON.stringify({ scenario }) }),
  getJob: (id: number) => request<BackupJobDTO>(`/jobs/${id}`),
  triggerBackup: (id: string) =>
    request<BackupJobDTO>(`/devices/${id}/backup`, { method: 'POST' }),
  backupAll: () =>
    request<BackupAllResponse>('/devices/backup-all', { method: 'POST' }),

  // Snapshots & Diffs
  listDeviceSnapshots: (deviceId: string, limit = 50, offset = 0) =>
    request<ListEnvelope<SnapshotMetaDTO>>(`/devices/${deviceId}/snapshots?limit=${limit}&offset=${offset}`),
  getSnapshot: (id: string) => request<SnapshotDetailDTO>(`/snapshots/${id}`),
  diffSnapshots: (fromId: string, toId: string) =>
    request<SnapshotDiffResponse>(`/snapshots/diff?from=${encodeURIComponent(fromId)}&to=${encodeURIComponent(toId)}`),
  snapshotDownloadUrl: (id: string) => `/api/v1/snapshots/${id}/download`,

  // Compliance
  complianceSummary: () => request<ComplianceSummaryDTO>('/compliance/summary'),
  listViolations: (params?: { device_id?: string; severity?: string }) => {
    const qs = new URLSearchParams();
    if (params?.device_id) qs.set('device_id', params.device_id);
    if (params?.severity) qs.set('severity', params.severity);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<ListEnvelope<DeviceViolationDTO>>(`/compliance/violations${suffix}`);
  },
  listRules: () => request<ListEnvelope<ComplianceRuleDTO>>('/compliance/rules'),
  createRule: (body: ComplianceRuleRequest) =>
    request<ComplianceRuleDTO>('/compliance/rules', { method: 'POST', body: JSON.stringify(body) }),
  updateRule: (id: string, body: ComplianceRuleRequest) =>
    request<ComplianceRuleDTO>(`/compliance/rules/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteRule: (id: string) =>
    request<{ status: string }>(`/compliance/rules/${id}`, { method: 'DELETE' }),
  testRule: (body: RuleTestRequest) =>
    request<RuleTestResponse>('/compliance/rules/test', { method: 'POST', body: JSON.stringify(body) }),
  importRulesTOML: (body: TOMLImportRequest) =>
    request<TOMLImportResponse>('/compliance/rules/import', { method: 'POST', body: JSON.stringify(body) }),
  exportRulesTOML: async () => {
    const res = await fetch('/api/v1/compliance/rules/export', { credentials: 'include' });
    if (!res.ok) throw new ApiError(res.status, 'EXPORT_FAILED', 'Failed to export TOML rules');
    return res.text();
  },
  reevaluateCompliance: () =>
    request<ReevaluateResponse>('/compliance/reevaluate', { method: 'POST' }),

  // Jobs & Admin
  listJobs: (params?: { device_id?: string; status?: string; limit?: number; offset?: number }) => {
    const qs = new URLSearchParams();
    if (params?.device_id) qs.set('device_id', params.device_id);
    if (params?.status) qs.set('status', params.status);
    if (params?.limit) qs.set('limit', String(params.limit));
    if (params?.offset) qs.set('offset', String(params.offset));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<ListEnvelope<BackupJobDTO>>(`/jobs${suffix}`);
  },
  listUsers: () => request<ListEnvelope<UserDTO>>('/users'),
  createUser: (body: CreateUserRequest) =>
    request<UserDTO>('/users', { method: 'POST', body: JSON.stringify(body) }),
  updateUser: (id: string, body: UpdateUserRequest) =>
    request<UserDTO>(`/users/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteUser: (id: string) =>
    request<{ status: string }>(`/users/${id}`, { method: 'DELETE' }),
  resetUserPassword: (id: string, body: ResetPasswordRequest) =>
    request<{ status: string }>(`/users/${id}/reset-password`, { method: 'POST', body: JSON.stringify(body) }),
  listAuditLogs: (params?: { action?: string; actor_username?: string; limit?: number; offset?: number }) => {
    const qs = new URLSearchParams();
    if (params?.action) qs.set('action', params.action);
    if (params?.actor_username) qs.set('actor_username', params.actor_username);
    if (params?.limit) qs.set('limit', String(params.limit));
    if (params?.offset) qs.set('offset', String(params.offset));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<ListEnvelope<AuditLogDTO>>(`/audit-logs${suffix}`);
  },
};
