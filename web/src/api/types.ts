// Frozen TypeScript API contract matching internal/api/dto.go and internal/storage/models.go 1:1.

export type UserRole = 'admin' | 'operator' | 'auditor';
export type Vendor = 'cisco_ios' | 'arista_eos' | 'juniper_junos' | 'nokia_srlinux' | 'frr';
export type AuthType = 'password' | 'ssh_key';
export type ComplianceStatus = 'unknown' | 'compliant' | 'non_compliant';
export type Severity = 'critical' | 'high' | 'medium' | 'low' | 'info';
export type MatchType = 'must_contain' | 'must_not_contain';
export type JobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'skipped_locked';
export type TriggerType = 'scheduled' | 'manual';

export interface APIError {
  code: string;
  message: string;
  details?: unknown;
}

export interface ErrorEnvelope {
  error: APIError;
}

export interface ListEnvelope<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}

export interface HealthResponse {
  status: string;
  app?: string;
  version?: string;
}

export interface LoginRequest {
  username: string;
  password: string;
}

export interface UserDTO {
  id: string;
  username: string;
  role: UserRole;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateUserRequest {
  username: string;
  password: string;
  role: UserRole;
  is_active?: boolean;
}

export interface UpdateUserRequest {
  role: UserRole;
  is_active: boolean;
}

export interface ResetPasswordRequest {
  password: string;
}

export interface CredentialDTO {
  id: string;
  name: string;
  username: string;
  auth_type: AuthType;
  has_enable_secret: boolean;
  key_version: number;
  device_count: number;
  created_at: string;
  updated_at: string;
}

export interface CredentialRequest {
  name: string;
  username: string;
  auth_type: AuthType;
  secret?: string;
  enable_secret?: string;
  clear_enable_secret?: boolean;
}

export interface DeviceDTO {
  id: string;
  name: string;
  host: string;
  port: number;
  vendor: Vendor;
  credential_profile_id: string;
  credential_profile_name?: string;
  poll_interval_seconds: number;
  enabled: boolean;
  allow_legacy_ssh: boolean;
  ssh_host_key_fingerprint?: string | null;
  next_poll_at?: string | null;
  last_polled_at?: string | null;
  last_snapshot_id?: string | null;
  compliance_status: ComplianceStatus;
  created_at: string;
  updated_at: string;
}

export interface DeviceRequest {
  name: string;
  host: string;
  port: number;
  vendor: Vendor;
  credential_profile_id: string;
  poll_interval_seconds: number;
  enabled?: boolean;
  allow_legacy_ssh: boolean;
}

export interface ImportRowResult {
  row: number;
  name: string;
  host: string;
  status: 'created' | 'valid' | 'error';
  error?: string;
}

export interface BulkImportResponse {
  dry_run: boolean;
  total: number;
  created: number;
  valid: number;
  failed: number;
  results: ImportRowResult[];
}

export interface TestSSHResponse {
  success: boolean;
  duration_ms: number;
  error_code?: string;
  message: string;
}

export interface BackupAllResponse {
  queued: number;
  skipped: number;
}

export interface SnapshotMetaDTO {
  id: string;
  device_id: string;
  sha256_hash: string;
  compression_codec: string;
  key_version: number;
  raw_size_bytes: number;
  line_count: number;
  lines_added: number;
  lines_removed: number;
  previous_snapshot_id?: string | null;
  compliance_status: ComplianceStatus;
  created_at: string;
}

export interface ComplianceCitation {
  section?: string;
  line?: number;
  message: string;
  snippet?: string;
}

export interface ComplianceResultDTO {
  id: string;
  snapshot_id: string;
  rule_id?: string | null;
  rule_key: string;
  rule_name: string;
  severity: Severity;
  passed: boolean;
  details: ComplianceCitation[];
  evaluated_at: string;
}

export interface SnapshotDetailDTO {
  snapshot: SnapshotMetaDTO;
  device_name: string;
  vendor: Vendor;
  config_text: string;
  redacted: boolean;
  compliance_results: ComplianceResultDTO[];
}

export interface SnapshotDiffResponse {
  from_snapshot: SnapshotMetaDTO;
  to_snapshot: SnapshotMetaDTO;
  from_text: string;
  to_text: string;
  redacted: boolean;
  lines_added: number;
  lines_removed: number;
  unified_diff: string;
}

export interface ComplianceRuleDTO {
  id: string;
  rule_key: string;
  name: string;
  description: string;
  severity: Severity;
  vendors: Vendor[];
  section_regex: string;
  require_section_match: boolean;
  match_type: MatchType;
  pattern: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface ComplianceRuleRequest {
  rule_key: string;
  name: string;
  description: string;
  severity: Severity;
  vendors: Vendor[];
  section_regex: string;
  require_section_match: boolean;
  match_type: MatchType;
  pattern: string;
  enabled?: boolean;
}

export interface RuleTestRequest {
  rule: ComplianceRuleRequest;
  vendor: Vendor;
  config_text?: string;
  snapshot_id?: string;
}

export interface RuleTestResponse {
  passed: boolean;
  citations: ComplianceCitation[];
}

export interface TOMLImportRequest {
  toml: string;
  overwrite: boolean;
}

export interface TOMLImportResponse {
  created: number;
  updated: number;
  skipped: number;
}

export interface ReevaluateResponse {
  evaluated: number;
  compliant: number;
  non_compliant: number;
}

export interface ComplianceSummaryDTO {
  total_devices: number;
  compliant_devices: number;
  non_compliant_devices: number;
  unknown_devices: number;
  total_rules: number;
  enabled_rules: number;
  open_violations_by_severity: Record<Severity, number>;
}

export interface DeviceViolationDTO {
  device_id: string;
  device_name: string;
  vendor: Vendor;
  snapshot_id: string;
  evaluated_at: string;
  result: ComplianceResultDTO;
}

export interface BackupJobDTO {
  id: number;
  device_id: string;
  device_name?: string;
  trigger_type: TriggerType;
  triggered_by?: string | null;
  status: JobStatus;
  attempt: number;
  max_attempts: number;
  run_after: string;
  worker_id?: string;
  lease_expires_at?: string | null;
  changed?: boolean | null;
  snapshot_id?: string | null;
  error_code?: string;
  error_message?: string;
  created_at: string;
  started_at?: string | null;
  finished_at?: string | null;
}

export interface DashboardSummaryDTO {
  total_devices: number;
  enabled_devices: number;
  compliant_devices: number;
  non_compliant_devices: number;
  unknown_devices: number;
  failed_jobs_24h: number;
  running_jobs: number;
  queued_jobs: number;
  recent_jobs: BackupJobDTO[];
}

export interface AuditLogDTO {
  id: number;
  actor_user_id?: string | null;
  actor_username: string;
  action: string;
  resource_type: string;
  resource_id: string;
  metadata: Record<string, unknown>;
  source_ip: string;
  created_at: string;
}

export interface NetworkEndpointDTO {
  device_id: string;
  device: string;
  interface: string;
  address: string;
}

export interface NetworkMapDTO {
  nodes: {
    device_id: string;
    name: string;
    vendor: string;
    interfaces: { name: string; address: string; network: string; shutdown: boolean }[];
  }[];
  subnets: { network: string; usable_hosts: number; endpoints: NetworkEndpointDTO[] }[];
  conflicts: { address: string; endpoints: NetworkEndpointDTO[] }[];
}

export interface ReachabilityResponse {
  reachable: boolean;
  sent: number;
  received: number;
  loss_percent: number;
  rtt_ms: number[];
  avg_rtt_ms: number;
  ssh_banner?: string;
  error?: string;
}
