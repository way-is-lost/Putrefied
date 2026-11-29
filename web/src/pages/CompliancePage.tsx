import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  FileCode,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  Upload,
  X,
  XCircle,
} from 'lucide-react';
import { ApiError, api } from '../api/client';
import type {
  ComplianceCitation,
  ComplianceRuleDTO,
  ComplianceRuleRequest,
  ComplianceSummaryDTO,
  DeviceDTO,
  DeviceViolationDTO,
  MatchType,
  ReevaluateResponse,
  RuleTestResponse,
  Severity,
  TOMLImportResponse,
  Vendor,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { SeverityBadge, vendorLabel } from '../components/Badges';

const SEVERITIES: Severity[] = ['critical', 'high', 'medium', 'low', 'info'];
const VENDORS: Vendor[] = ['cisco_ios', 'arista_eos', 'juniper_junos', 'nokia_srlinux', 'frr'];

type ActiveTab = 'violations' | 'rules';

interface RuleFormState {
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
}

const emptyRuleForm = (): RuleFormState => ({
  rule_key: '',
  name: '',
  description: '',
  severity: 'medium',
  vendors: ['cisco_ios'],
  section_regex: '',
  require_section_match: false,
  match_type: 'must_contain',
  pattern: '',
  enabled: true,
});

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return fallback;
}

function formatDateTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
}

export function CompliancePage() {
  const { hasRole } = useAuth();
  const isAdmin = hasRole('admin');
  const canReevaluate = hasRole('operator', 'admin');

  const [activeTab, setActiveTab] = useState<ActiveTab>('violations');
  const [summary, setSummary] = useState<ComplianceSummaryDTO | null>(null);
  const [violations, setViolations] = useState<DeviceViolationDTO[]>([]);
  const [rules, setRules] = useState<ComplianceRuleDTO[]>([]);
  const [severityFilter, setSeverityFilter] = useState<Severity | 'all'>('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);

  const [reevaluating, setReevaluating] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [togglingRuleId, setTogglingRuleId] = useState<string | null>(null);
  const [deletingRuleId, setDeletingRuleId] = useState<string | null>(null);
  const [confirmDeleteRule, setConfirmDeleteRule] = useState<ComplianceRuleDTO | null>(null);

  // Rule Editor & Live Tester Modal state
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingRule, setEditingRule] = useState<ComplianceRuleDTO | null>(null);
  const [ruleForm, setRuleForm] = useState<RuleFormState>(emptyRuleForm);
  const [savingRule, setSavingRule] = useState(false);
  const [editorError, setEditorError] = useState<string | null>(null);

  // Live Rule Tester state
  const [testVendor, setTestVendor] = useState<Vendor>('cisco_ios');
  const [testConfigText, setTestConfigText] = useState('');
  const [testDevices, setTestDevices] = useState<DeviceDTO[]>([]);
  const [selectedTestDeviceId, setSelectedTestDeviceId] = useState('');
  const [loadingSnapshotConfig, setLoadingSnapshotConfig] = useState(false);
  const [testingRule, setTestingRule] = useState(false);
  const [testResult, setTestResult] = useState<RuleTestResponse | null>(null);
  const [testError, setTestError] = useState<string | null>(null);

  // TOML Import Modal state
  const [importOpen, setImportOpen] = useState(false);
  const [tomlText, setTomlText] = useState('');
  const [tomlOverwrite, setTomlOverwrite] = useState(false);
  const [importingToml, setImportingToml] = useState(false);
  const [importResult, setImportResult] = useState<TOMLImportResponse | null>(null);
  const [importError, setImportError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sumRes, violRes, rulesRes] = await Promise.all([
        api.complianceSummary(),
        api.listViolations(severityFilter === 'all' ? undefined : { severity: severityFilter }),
        api.listRules(),
      ]);
      setSummary(sumRes);
      setViolations(violRes.items);
      setRules(rulesRes.items);
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to load compliance data'));
    } finally {
      setLoading(false);
    }
  }, [severityFilter]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const groupedViolations = useMemo(() => {
    const groups: Record<Severity, DeviceViolationDTO[]> = {
      critical: [],
      high: [],
      medium: [],
      low: [],
      info: [],
    };
    for (const v of violations) {
      const sev = v.result.severity;
      groups[sev].push(v);
    }
    return groups;
  }, [violations]);

  const handleReevaluate = async () => {
    setReevaluating(true);
    setError(null);
    setBanner(null);
    try {
      const res: ReevaluateResponse = await api.reevaluateCompliance();
      setBanner(
        `Fleet re-evaluated: ${res.evaluated} snapshot${res.evaluated === 1 ? '' : 's'} checked (${res.compliant} compliant, ${res.non_compliant} non-compliant).`,
      );
      await loadData();
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to re-evaluate fleet compliance'));
    } finally {
      setReevaluating(false);
    }
  };

  const handleExportTOML = async () => {
    setExporting(true);
    setError(null);
    try {
      const toml = await api.exportRulesTOML();
      const blob = new Blob([toml], { type: 'application/toml;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'putrefied-compliance-rules.toml';
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to export TOML rules'));
    } finally {
      setExporting(false);
    }
  };

  const loadDevicesForTester = async () => {
    if (testDevices.length > 0) return;
    try {
      const res = await api.listDevices({ limit: 200 });
      setTestDevices(res.items.filter((d) => Boolean(d.last_snapshot_id)));
    } catch {
      // Optional convenience dropdown; ignore errors silently
    }
  };

  const openNewRuleModal = () => {
    setEditingRule(null);
    setRuleForm(emptyRuleForm());
    setTestVendor('cisco_ios');
    setTestConfigText('');
    setSelectedTestDeviceId('');
    setTestResult(null);
    setTestError(null);
    setEditorError(null);
    setEditorOpen(true);
    void loadDevicesForTester();
  };

  const openEditRuleModal = (rule: ComplianceRuleDTO) => {
    setEditingRule(rule);
    setRuleForm({
      rule_key: rule.rule_key,
      name: rule.name,
      description: rule.description,
      severity: rule.severity,
      vendors: [...rule.vendors],
      section_regex: rule.section_regex,
      require_section_match: rule.require_section_match,
      match_type: rule.match_type,
      pattern: rule.pattern,
      enabled: rule.enabled,
    });
    setTestVendor(rule.vendors[0] ?? 'cisco_ios');
    setTestConfigText('');
    setSelectedTestDeviceId('');
    setTestResult(null);
    setTestError(null);
    setEditorError(null);
    setEditorOpen(true);
    void loadDevicesForTester();
  };

  const handleLoadDeviceSnapshot = async (deviceId: string) => {
    setSelectedTestDeviceId(deviceId);
    if (!deviceId) return;
    const dev = testDevices.find((d) => d.id === deviceId);
    if (!dev || !dev.last_snapshot_id) return;

    setLoadingSnapshotConfig(true);
    setTestError(null);
    try {
      const snap = await api.getSnapshot(dev.last_snapshot_id);
      setTestVendor(snap.vendor);
      setTestConfigText(snap.config_text);
      setTestResult(null);
    } catch (err) {
      setTestError(extractErrorMessage(err, 'Failed to load device snapshot config'));
    } finally {
      setLoadingSnapshotConfig(false);
    }
  };

  const toggleVendorInForm = (vendor: Vendor) => {
    setRuleForm((prev) => {
      const exists = prev.vendors.includes(vendor);
      const nextVendors = exists
        ? prev.vendors.filter((v) => v !== vendor)
        : [...prev.vendors, vendor];
      return { ...prev, vendors: nextVendors };
    });
  };

  const buildRulePayload = (): ComplianceRuleRequest => ({
    rule_key: ruleForm.rule_key.trim(),
    name: ruleForm.name.trim(),
    description: ruleForm.description.trim(),
    severity: ruleForm.severity,
    vendors: ruleForm.vendors,
    section_regex: ruleForm.section_regex,
    require_section_match: ruleForm.require_section_match,
    match_type: ruleForm.match_type,
    pattern: ruleForm.pattern,
    enabled: ruleForm.enabled,
  });

  const handleTestRule = async () => {
    setTestError(null);
    setTestResult(null);

    if (!ruleForm.pattern.trim()) {
      setTestError('Pattern regex is required before testing.');
      return;
    }
    if (!testConfigText.trim()) {
      setTestError('Paste sample config text or load a device snapshot to test against.');
      return;
    }

    setTestingRule(true);
    try {
      const payload = buildRulePayload();
      const res = await api.testRule({
        rule: {
          ...payload,
          rule_key: payload.rule_key || 'preview-rule',
          name: payload.name || 'Preview Rule',
          vendors: payload.vendors.length > 0 ? payload.vendors : [testVendor],
        },
        vendor: testVendor,
        config_text: testConfigText,
      });
      setTestResult(res);
    } catch (err) {
      setTestError(extractErrorMessage(err, 'Rule test failed'));
    } finally {
      setTestingRule(false);
    }
  };

  const handleSaveRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setEditorError(null);

    if (!ruleForm.rule_key.trim() || !ruleForm.name.trim()) {
      setEditorError('Rule key and name are required.');
      return;
    }
    if (ruleForm.vendors.length === 0) {
      setEditorError('Select at least one target vendor.');
      return;
    }
    if (!ruleForm.pattern.trim()) {
      setEditorError('Match pattern regex is required.');
      return;
    }

    setSavingRule(true);
    try {
      const payload = buildRulePayload();
      if (editingRule) {
        await api.updateRule(editingRule.id, payload);
        setBanner(`Updated compliance rule "${payload.rule_key}".`);
      } else {
        await api.createRule(payload);
        setBanner(`Created compliance rule "${payload.rule_key}".`);
      }
      setEditorOpen(false);
      await loadData();
    } catch (err) {
      setEditorError(extractErrorMessage(err, 'Failed to save compliance rule'));
    } finally {
      setSavingRule(false);
    }
  };

  const handleToggleRuleEnabled = async (rule: ComplianceRuleDTO) => {
    setTogglingRuleId(rule.id);
    setError(null);
    try {
      await api.updateRule(rule.id, {
        rule_key: rule.rule_key,
        name: rule.name,
        description: rule.description,
        severity: rule.severity,
        vendors: rule.vendors,
        section_regex: rule.section_regex,
        require_section_match: rule.require_section_match,
        match_type: rule.match_type,
        pattern: rule.pattern,
        enabled: !rule.enabled,
      });
      await loadData();
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to toggle rule status'));
    } finally {
      setTogglingRuleId(null);
    }
  };

  const handleDeleteRule = async (rule: ComplianceRuleDTO) => {
    setDeletingRuleId(rule.id);
    setError(null);
    try {
      await api.deleteRule(rule.id);
      setConfirmDeleteRule(null);
      setBanner(`Deleted rule "${rule.rule_key}".`);
      await loadData();
    } catch (err) {
      setError(extractErrorMessage(err, 'Failed to delete rule'));
    } finally {
      setDeletingRuleId(null);
    }
  };

  const handleTomlFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const content = await file.text();
      setTomlText(content);
      setImportError(null);
    } catch {
      setImportError('Failed to read selected TOML file.');
    } finally {
      e.target.value = '';
    }
  };

  const handleImportTOML = async (e: React.FormEvent) => {
    e.preventDefault();
    setImportError(null);
    setImportResult(null);

    if (!tomlText.trim()) {
      setImportError('Paste TOML content or upload a .toml file.');
      return;
    }

    setImportingToml(true);
    try {
      const res = await api.importRulesTOML({
        toml: tomlText,
        overwrite: tomlOverwrite,
      });
      setImportResult(res);
      await loadData();
    } catch (err) {
      setImportError(extractErrorMessage(err, 'Failed to import TOML rules'));
    } finally {
      setImportingToml(false);
    }
  };

  const renderCitations = (citations: ComplianceCitation[]) => {
    if (citations.length === 0) {
      return (
        <div className="text-xs text-slate-400 italic">No detailed line citations recorded.</div>
      );
    }
    return (
      <div className="space-y-2 mt-2">
        {citations.map((cit, idx) => (
          <div
            key={`${cit.section ?? 'global'}-${cit.line ?? 0}-${idx}`}
            className="rounded-lg border border-slate-800 bg-slate-950/70 p-3 text-xs space-y-1.5"
          >
            <div className="flex flex-wrap items-center gap-2 text-slate-300">
              <span className="inline-flex items-center px-2 py-0.5 rounded bg-slate-800 text-cyan-300 font-mono text-[11px]">
                {cit.section && cit.section.trim() !== '' ? cit.section : 'Whole File / Global'}
              </span>
              {typeof cit.line === 'number' && cit.line > 0 && (
                <span className="inline-flex items-center px-2 py-0.5 rounded bg-amber-500/10 text-amber-300 border border-amber-500/30 font-mono text-[11px]">
                  Line {cit.line}
                </span>
              )}
              <span className="text-slate-200">{cit.message}</span>
            </div>
            {cit.snippet && cit.snippet.trim() !== '' && (
              <pre className="p-2 rounded bg-slate-900 border border-slate-800/80 text-slate-300 font-mono text-[11px] overflow-x-auto whitespace-pre-wrap break-all">
                {cit.snippet}
              </pre>
            )}
          </div>
        ))}
      </div>
    );
  };

  return (
    <div className="space-y-6">
      {/* Header & Action Bar */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-100 flex items-center gap-2.5">
            <ShieldAlert className="w-6 h-6 text-cyan-400" />
            Compliance Center
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Policy violations across latest device snapshots, rule catalog, and live TOML testing.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {canReevaluate && (
            <button
              type="button"
              onClick={() => void handleReevaluate()}
              disabled={reevaluating}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-cyan-500/15 text-cyan-300 border border-cyan-500/30 hover:bg-cyan-500/25 disabled:opacity-50 transition-colors"
            >
              <RefreshCw className={`w-4 h-4 ${reevaluating ? 'animate-spin' : ''}`} />
              {reevaluating ? 'Re-evaluating...' : 'Re-evaluate Fleet'}
            </button>
          )}
          {isAdmin && (
            <>
              <button
                type="button"
                onClick={openNewRuleModal}
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-cyan-500 text-slate-950 hover:bg-cyan-400 transition-colors"
              >
                <Plus className="w-4 h-4" />
                New Rule
              </button>
              <button
                type="button"
                onClick={() => {
                  setImportResult(null);
                  setImportError(null);
                  setImportOpen(true);
                }}
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 transition-colors"
              >
                <Upload className="w-4 h-4" />
                Import TOML
              </button>
              <button
                type="button"
                onClick={() => void handleExportTOML()}
                disabled={exporting}
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 disabled:opacity-50 transition-colors"
              >
                <Download className="w-4 h-4" />
                {exporting ? 'Exporting...' : 'Export TOML'}
              </button>
            </>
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

      {/* Summary Cards */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <div className="lg:col-span-5 rounded-xl border border-slate-800 bg-slate-900/60 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium uppercase tracking-wider text-slate-400">
              Fleet Compliance Posture
            </span>
            <span className="text-xs text-slate-400">
              {summary ? `${summary.enabled_rules}/${summary.total_rules} rules active` : '—'}
            </span>
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="rounded-lg border border-emerald-500/20 bg-emerald-500/10 p-3">
              <div className="flex items-center gap-1.5 text-xs text-emerald-300">
                <ShieldCheck className="w-4 h-4" />
                Compliant
              </div>
              <div className="mt-1 text-2xl font-bold text-emerald-200">
                {summary?.compliant_devices ?? 0}
              </div>
            </div>
            <div className="rounded-lg border border-rose-500/20 bg-rose-500/10 p-3">
              <div className="flex items-center gap-1.5 text-xs text-rose-300">
                <AlertTriangle className="w-4 h-4" />
                Non-Compliant
              </div>
              <div className="mt-1 text-2xl font-bold text-rose-200">
                {summary?.non_compliant_devices ?? 0}
              </div>
            </div>
            <div className="rounded-lg border border-slate-700/60 bg-slate-800/50 p-3">
              <div className="text-xs text-slate-400">Unknown / Total</div>
              <div className="mt-1 text-2xl font-bold text-slate-200">
                {summary?.unknown_devices ?? 0}
                <span className="text-sm font-normal text-slate-400">
                  {' '}
                  / {summary?.total_devices ?? 0}
                </span>
              </div>
            </div>
          </div>
        </div>

        <div className="lg:col-span-7 rounded-xl border border-slate-800 bg-slate-900/60 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium uppercase tracking-wider text-slate-400">
              Open Violations by Severity
            </span>
            <span className="text-xs text-slate-400">Click a severity to filter</span>
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
            {SEVERITIES.map((sev) => {
              const count = summary?.open_violations_by_severity?.[sev] ?? 0;
              const isSelected = severityFilter === sev;
              return (
                <button
                  key={sev}
                  type="button"
                  onClick={() => {
                    setActiveTab('violations');
                    setSeverityFilter((prev) => (prev === sev ? 'all' : sev));
                  }}
                  className={`text-left rounded-lg border p-3 transition-colors ${
                    isSelected
                      ? 'border-cyan-500/60 bg-cyan-500/10'
                      : 'border-slate-800 bg-slate-950/50 hover:border-slate-700'
                  }`}
                >
                  <SeverityBadge severity={sev} />
                  <div className="mt-2 text-xl font-bold text-slate-100">{count}</div>
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* Tabs */}
      <div className="flex items-center justify-between border-b border-slate-800">
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setActiveTab('violations')}
            className={`px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
              activeTab === 'violations'
                ? 'border-cyan-400 text-cyan-300'
                : 'border-transparent text-slate-400 hover:text-slate-200'
            }`}
          >
            Open Violations ({violations.length})
          </button>
          <button
            type="button"
            onClick={() => setActiveTab('rules')}
            className={`px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
              activeTab === 'rules'
                ? 'border-cyan-400 text-cyan-300'
                : 'border-transparent text-slate-400 hover:text-slate-200'
            }`}
          >
            Compliance Rules ({rules.length})
          </button>
        </div>

        {activeTab === 'violations' && (
          <div className="flex items-center gap-2 pb-2">
            <label htmlFor="severity-filter" className="text-xs text-slate-400">
              Severity:
            </label>
            <select
              id="severity-filter"
              value={severityFilter}
              onChange={(e) => setSeverityFilter(e.target.value as Severity | 'all')}
              className="rounded-lg bg-slate-900 border border-slate-700 text-xs text-slate-200 px-2.5 py-1.5 focus:outline-none focus:border-cyan-500"
            >
              <option value="all">All Severities</option>
              {SEVERITIES.map((sev) => (
                <option key={sev} value={sev}>
                  {sev.toUpperCase()}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>

      {/* Tab Content */}
      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-slate-900/50 p-10 text-center text-sm text-slate-400">
          Loading compliance data...
        </div>
      ) : activeTab === 'violations' ? (
        violations.length === 0 ? (
          <div className="rounded-xl border border-slate-800 bg-slate-900/50 p-10 text-center space-y-2">
            <ShieldCheck className="w-8 h-8 text-emerald-400 mx-auto" />
            <div className="text-sm font-medium text-slate-200">
              {severityFilter === 'all'
                ? 'No open compliance violations found.'
                : `No open ${severityFilter} compliance violations.`}
            </div>
            <p className="text-xs text-slate-400">
              All evaluated device snapshots currently satisfy enabled rules for this filter.
            </p>
          </div>
        ) : (
          <div className="space-y-6">
            {SEVERITIES.map((sev) => {
              const group = groupedViolations[sev];
              if (group.length === 0) return null;
              return (
                <section key={sev} className="space-y-3">
                  <div className="flex items-center gap-2.5">
                    <SeverityBadge severity={sev} />
                    <span className="text-xs font-medium text-slate-400">
                      {group.length} violation{group.length === 1 ? '' : 's'}
                    </span>
                  </div>
                  <div className="space-y-3">
                    {group.map((v) => (
                      <div
                        key={`${v.device_id}-${v.result.id}`}
                        className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 space-y-2"
                      >
                        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                          <div className="flex flex-wrap items-center gap-2.5">
                            <SeverityBadge severity={v.result.severity} />
                            <span className="font-semibold text-slate-100">
                              {v.result.rule_name}
                            </span>
                            <code className="text-xs px-2 py-0.5 rounded bg-slate-800 text-slate-300 font-mono">
                              {v.result.rule_key}
                            </code>
                          </div>
                          <div className="flex flex-wrap items-center gap-3 text-xs text-slate-400">
                            <Link
                              to={`/devices/${v.device_id}`}
                              className="font-medium text-cyan-400 hover:text-cyan-300 hover:underline"
                            >
                              {v.device_name}
                            </Link>
                            <span>{vendorLabel(v.vendor)}</span>
                            <span>Evaluated {formatDateTime(v.evaluated_at)}</span>
                          </div>
                        </div>
                        {renderCitations(v.result.details)}
                      </div>
                    ))}
                  </div>
                </section>
              );
            })}
          </div>
        )
      ) : (
        <div className="rounded-xl border border-slate-800 bg-slate-900/60 overflow-hidden">
          {rules.length === 0 ? (
            <div className="p-10 text-center text-sm text-slate-400">
              No compliance rules defined yet.
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-slate-950/60 border-b border-slate-800 text-xs uppercase tracking-wider text-slate-400">
                  <tr>
                    <th className="px-4 py-3 font-medium">Rule Key / Name</th>
                    <th className="px-4 py-3 font-medium">Severity</th>
                    <th className="px-4 py-3 font-medium">Vendors</th>
                    <th className="px-4 py-3 font-medium">Mode</th>
                    <th className="px-4 py-3 font-medium">Match Type</th>
                    <th className="px-4 py-3 font-medium">Status</th>
                    {isAdmin && <th className="px-4 py-3 font-medium text-right">Actions</th>}
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/80">
                  {rules.map((rule) => {
                    const isSectionAware = rule.section_regex.trim() !== '';
                    return (
                      <tr key={rule.id} className="hover:bg-slate-800/30 transition-colors">
                        <td className="px-4 py-3 align-top">
                          <div className="font-mono text-xs text-cyan-300">{rule.rule_key}</div>
                          <div className="font-medium text-slate-100 mt-0.5">{rule.name}</div>
                          {rule.description && (
                            <div className="text-xs text-slate-400 mt-0.5 max-w-md">
                              {rule.description}
                            </div>
                          )}
                        </td>
                        <td className="px-4 py-3 align-top">
                          <SeverityBadge severity={rule.severity} />
                        </td>
                        <td className="px-4 py-3 align-top">
                          <div className="flex flex-wrap gap-1 max-w-xs">
                            {rule.vendors.map((v) => (
                              <span
                                key={v}
                                className="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-xs"
                              >
                                {vendorLabel(v)}
                              </span>
                            ))}
                          </div>
                        </td>
                        <td className="px-4 py-3 align-top">
                          <span
                            className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-medium border ${
                              isSectionAware
                                ? 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30'
                                : 'bg-slate-800 text-slate-300 border-slate-700'
                            }`}
                          >
                            {isSectionAware ? 'Section-aware' : 'Whole-file'}
                          </span>
                          {isSectionAware && (
                            <div className="mt-1 font-mono text-[11px] text-slate-400 break-all max-w-[200px]">
                              {rule.section_regex}
                            </div>
                          )}
                        </td>
                        <td className="px-4 py-3 align-top">
                          <code className="text-xs px-2 py-0.5 rounded bg-slate-800 text-slate-200 font-mono">
                            {rule.match_type}
                          </code>
                          <div className="mt-1 font-mono text-[11px] text-slate-400 break-all max-w-[220px]">
                            {rule.pattern}
                          </div>
                        </td>
                        <td className="px-4 py-3 align-top">
                          {isAdmin ? (
                            <button
                              type="button"
                              disabled={togglingRuleId === rule.id}
                              onClick={() => void handleToggleRuleEnabled(rule)}
                              className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium border transition-colors ${
                                rule.enabled
                                  ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30 hover:bg-emerald-500/25'
                                  : 'bg-slate-800 text-slate-400 border-slate-700 hover:bg-slate-700'
                              }`}
                            >
                              <span
                                className={`w-1.5 h-1.5 rounded-full ${
                                  rule.enabled ? 'bg-emerald-400' : 'bg-slate-500'
                                }`}
                              />
                              {togglingRuleId === rule.id
                                ? 'Updating...'
                                : rule.enabled
                                  ? 'Enabled'
                                  : 'Disabled'}
                            </button>
                          ) : (
                            <span
                              className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium border ${
                                rule.enabled
                                  ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
                                  : 'bg-slate-800 text-slate-400 border-slate-700'
                              }`}
                            >
                              {rule.enabled ? 'Enabled' : 'Disabled'}
                            </span>
                          )}
                        </td>
                        {isAdmin && (
                          <td className="px-4 py-3 align-top text-right">
                            <div className="inline-flex items-center gap-1">
                              <button
                                type="button"
                                onClick={() => openEditRuleModal(rule)}
                                title="Edit rule"
                                className="p-1.5 rounded-lg text-slate-300 hover:text-cyan-300 hover:bg-slate-800 transition-colors"
                              >
                                <Pencil className="w-4 h-4" />
                              </button>
                              <button
                                type="button"
                                onClick={() => setConfirmDeleteRule(rule)}
                                title="Delete rule"
                                className="p-1.5 rounded-lg text-slate-300 hover:text-rose-300 hover:bg-slate-800 transition-colors"
                              >
                                <Trash2 className="w-4 h-4" />
                              </button>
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
      )}

      {/* Rule Editor & Live Rule Tester Modal (Admin Only) */}
      {isAdmin && editorOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-6xl max-h-[92vh] flex flex-col rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-6 py-4 border-b border-slate-800 flex items-center justify-between">
              <div>
                <h2 className="text-lg font-semibold text-slate-100">
                  {editingRule ? `Edit Rule: ${editingRule.rule_key}` : 'New Compliance Rule'}
                </h2>
                <p className="text-xs text-slate-400">
                  Configure rule regexes and test immediately against sample or snapshot config.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setEditorOpen(false)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800"
                aria-label="Close modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form
              onSubmit={(e) => void handleSaveRule(e)}
              className="flex-1 overflow-y-auto p-6 grid grid-cols-1 lg:grid-cols-2 gap-6"
            >
              {/* Left Column: Rule Definition */}
              <div className="space-y-4">
                <h3 className="text-sm font-semibold text-slate-200 uppercase tracking-wider">
                  Rule Definition
                </h3>

                {editorError && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                    {editorError}
                  </div>
                )}

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Rule Key
                    </label>
                    <input
                      type="text"
                      required
                      value={ruleForm.rule_key}
                      onChange={(e) =>
                        setRuleForm((prev) => ({ ...prev, rule_key: e.target.value }))
                      }
                      placeholder="ios-ssh-v2-only"
                      className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Severity
                    </label>
                    <select
                      value={ruleForm.severity}
                      onChange={(e) =>
                        setRuleForm((prev) => ({ ...prev, severity: e.target.value as Severity }))
                      }
                      className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                    >
                      {SEVERITIES.map((s) => (
                        <option key={s} value={s}>
                          {s.toUpperCase()}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">Name</label>
                  <input
                    type="text"
                    required
                    value={ruleForm.name}
                    onChange={(e) => setRuleForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="Require SSHv2 on VTY lines"
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Description
                  </label>
                  <textarea
                    rows={2}
                    value={ruleForm.description}
                    onChange={(e) =>
                      setRuleForm((prev) => ({ ...prev, description: e.target.value }))
                    }
                    placeholder="Explain policy intent and remediation..."
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 focus:outline-none focus:border-cyan-500"
                  />
                </div>

                <div>
                  <span className="block text-xs font-medium text-slate-300 mb-1.5">
                    Target Vendors
                  </span>
                  <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
                    {VENDORS.map((vendor) => {
                      const checked = ruleForm.vendors.includes(vendor);
                      return (
                        <label
                          key={vendor}
                          className={`flex items-center gap-2 px-2.5 py-2 rounded-lg border text-xs cursor-pointer transition-colors ${
                            checked
                              ? 'border-cyan-500/50 bg-cyan-500/10 text-cyan-200'
                              : 'border-slate-800 bg-slate-950 text-slate-300 hover:border-slate-700'
                          }`}
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleVendorInForm(vendor)}
                            className="accent-cyan-400"
                          />
                          <span>{vendorLabel(vendor)}</span>
                        </label>
                      );
                    })}
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Match Type
                    </label>
                    <select
                      value={ruleForm.match_type}
                      onChange={(e) =>
                        setRuleForm((prev) => ({
                          ...prev,
                          match_type: e.target.value as MatchType,
                        }))
                      }
                      className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                    >
                      <option value="must_contain">must_contain</option>
                      <option value="must_not_contain">must_not_contain</option>
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Section Regex (optional)
                    </label>
                    <input
                      type="text"
                      value={ruleForm.section_regex}
                      onChange={(e) =>
                        setRuleForm((prev) => ({ ...prev, section_regex: e.target.value }))
                      }
                      placeholder="^line vty"
                      className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                    />
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Pattern (RE2 Regex)
                  </label>
                  <input
                    type="text"
                    required
                    value={ruleForm.pattern}
                    onChange={(e) => setRuleForm((prev) => ({ ...prev, pattern: e.target.value }))}
                    placeholder="^\s*transport input ssh$"
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                  />
                </div>

                <div className="flex flex-wrap items-center gap-6 pt-1">
                  <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={ruleForm.require_section_match}
                      onChange={(e) =>
                        setRuleForm((prev) => ({
                          ...prev,
                          require_section_match: e.target.checked,
                        }))
                      }
                      className="accent-cyan-400"
                    />
                    Require section match (fail if no matching section exists)
                  </label>

                  <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={ruleForm.enabled}
                      onChange={(e) =>
                        setRuleForm((prev) => ({ ...prev, enabled: e.target.checked }))
                      }
                      className="accent-cyan-400"
                    />
                    Rule enabled
                  </label>
                </div>
              </div>

              {/* Right Column: Live Rule Tester */}
              <div className="space-y-4 rounded-xl border border-slate-800 bg-slate-950/60 p-4 flex flex-col">
                <div className="flex items-center justify-between">
                  <h3 className="text-sm font-semibold text-slate-200 uppercase tracking-wider flex items-center gap-2">
                    <FileCode className="w-4 h-4 text-cyan-400" />
                    Live Rule Tester
                  </h3>
                  <button
                    type="button"
                    onClick={() => void handleTestRule()}
                    disabled={testingRule}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-cyan-500/20 text-cyan-300 border border-cyan-500/40 hover:bg-cyan-500/30 disabled:opacity-50 transition-colors"
                  >
                    <Play className="w-3.5 h-3.5" />
                    {testingRule ? 'Testing...' : 'Test Rule'}
                  </button>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Sample Vendor
                    </label>
                    <select
                      value={testVendor}
                      onChange={(e) => setTestVendor(e.target.value as Vendor)}
                      className="w-full rounded-lg bg-slate-900 border border-slate-700 px-3 py-2 text-xs text-slate-100 focus:outline-none focus:border-cyan-500"
                    >
                      {VENDORS.map((v) => (
                        <option key={v} value={v}>
                          {vendorLabel(v)}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-300 mb-1">
                      Load Device Snapshot (optional)
                    </label>
                    <select
                      value={selectedTestDeviceId}
                      disabled={loadingSnapshotConfig}
                      onChange={(e) => void handleLoadDeviceSnapshot(e.target.value)}
                      className="w-full rounded-lg bg-slate-900 border border-slate-700 px-3 py-2 text-xs text-slate-100 focus:outline-none focus:border-cyan-500"
                    >
                      <option value="">
                        {loadingSnapshotConfig ? 'Loading snapshot...' : 'Paste config below...'}
                      </option>
                      {testDevices.map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name} ({vendorLabel(d.vendor)})
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-300 mb-1">
                    Sample Config Text
                  </label>
                  <textarea
                    rows={9}
                    value={testConfigText}
                    onChange={(e) => setTestConfigText(e.target.value)}
                    placeholder={'hostname core-rtr-1\n!\nline vty 0 4\n transport input telnet\n!'}
                    className="w-full rounded-lg bg-slate-900 border border-slate-700 px-3 py-2 text-xs font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
                  />
                </div>

                {testError && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                    {testError}
                  </div>
                )}

                {testResult && (
                  <div className="rounded-lg border border-slate-800 bg-slate-900/90 p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-medium text-slate-400">Dry-Run Outcome</span>
                      {testResult.passed ? (
                        <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-emerald-500/20 text-emerald-300 border border-emerald-500/40">
                          <CheckCircle2 className="w-3.5 h-3.5" />
                          PASS
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-rose-500/20 text-rose-300 border border-rose-500/40">
                          <XCircle className="w-3.5 h-3.5" />
                          FAIL
                        </span>
                      )}
                    </div>
                    {testResult.citations.length > 0 ? (
                      renderCitations(testResult.citations)
                    ) : (
                      <div className="text-xs text-slate-400">
                        Rule passed with no violation citations.
                      </div>
                    )}
                  </div>
                )}
              </div>

              {/* Footer Actions spanning both columns */}
              <div className="lg:col-span-2 pt-4 border-t border-slate-800 flex items-center justify-end gap-3">
                <button
                  type="button"
                  onClick={() => setEditorOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700 transition-colors"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={savingRule}
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-cyan-500 text-slate-950 hover:bg-cyan-400 disabled:opacity-50 transition-colors"
                >
                  {savingRule ? 'Saving...' : editingRule ? 'Save Changes' : 'Create Rule'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* TOML Import Modal (Admin Only) */}
      {isAdmin && importOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-2xl rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-6 py-4 border-b border-slate-800 flex items-center justify-between">
              <div>
                <h2 className="text-lg font-semibold text-slate-100">Import Rules from TOML</h2>
                <p className="text-xs text-slate-400">
                  Paste TOML rule definitions or upload a .toml file.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setImportOpen(false)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800"
                aria-label="Close modal"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={(e) => void handleImportTOML(e)} className="p-6 space-y-4">
              {importError && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
                  {importError}
                </div>
              )}

              {importResult && (
                <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-200 flex flex-wrap items-center gap-4">
                  <span className="font-semibold">Import Complete:</span>
                  <span>Created: {importResult.created}</span>
                  <span>Updated: {importResult.updated}</span>
                  <span>Skipped: {importResult.skipped}</span>
                </div>
              )}

              <div className="flex items-center justify-between">
                <label className="text-xs font-medium text-slate-300">TOML Content</label>
                <label className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-slate-800 text-slate-200 border border-slate-700 hover:bg-slate-700 cursor-pointer">
                  <Upload className="w-3.5 h-3.5" />
                  Upload .toml File
                  <input
                    type="file"
                    accept=".toml,text/plain"
                    onChange={(e) => void handleTomlFileUpload(e)}
                    className="hidden"
                  />
                </label>
              </div>

              <textarea
                rows={12}
                value={tomlText}
                onChange={(e) => setTomlText(e.target.value)}
                placeholder={'[[rules]]\nrule_key = "ios-no-telnet"\nname = "Disable Telnet"\n...'}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-xs font-mono text-slate-100 focus:outline-none focus:border-cyan-500"
              />

              <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                <input
                  type="checkbox"
                  checked={tomlOverwrite}
                  onChange={(e) => setTomlOverwrite(e.target.checked)}
                  className="accent-cyan-400"
                />
                Overwrite existing rules with matching rule_key
              </label>

              <div className="pt-2 border-t border-slate-800 flex items-center justify-end gap-3">
                <button
                  type="button"
                  onClick={() => setImportOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700"
                >
                  Close
                </button>
                <button
                  type="submit"
                  disabled={importingToml}
                  className="px-4 py-2 rounded-lg text-sm font-semibold bg-cyan-500 text-slate-950 hover:bg-cyan-400 disabled:opacity-50"
                >
                  {importingToml ? 'Importing...' : 'Import Rules'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Delete Rule Confirmation Modal */}
      {isAdmin && confirmDeleteRule && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 space-y-4 shadow-2xl">
            <h3 className="text-lg font-semibold text-slate-100">Delete Compliance Rule</h3>
            <p className="text-sm text-slate-300">
              Delete rule <code className="font-mono text-cyan-300">{confirmDeleteRule.rule_key}</code>{' '}
              ({confirmDeleteRule.name})? This action cannot be undone.
            </p>
            <div className="flex items-center justify-end gap-3 pt-2">
              <button
                type="button"
                onClick={() => setConfirmDeleteRule(null)}
                className="px-4 py-2 rounded-lg text-sm font-medium bg-slate-800 text-slate-200 hover:bg-slate-700"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={deletingRuleId === confirmDeleteRule.id}
                onClick={() => void handleDeleteRule(confirmDeleteRule)}
                className="px-4 py-2 rounded-lg text-sm font-semibold bg-rose-500 text-white hover:bg-rose-400 disabled:opacity-50"
              >
                {deletingRuleId === confirmDeleteRule.id ? 'Deleting...' : 'Delete Rule'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default CompliancePage;
