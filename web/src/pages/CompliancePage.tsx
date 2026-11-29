import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Pencil, Play, Plus, Trash2 } from 'lucide-react';
import { api, ApiError } from '../api/client';
import type {
  ComplianceRuleDTO,
  ComplianceRuleRequest,
  ComplianceSummaryDTO,
  DeviceViolationDTO,
  MatchType,
  RuleTestResponse,
  Severity,
  Vendor,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { SeverityTag } from '../components/Status';
import { vendorLabel } from '../lib/format';
import {
  Button,
  EmptyState,
  ErrorBanner,
  Field,
  Input,
  MetricStrip,
  Modal,
  PageHeader,
  Select,
  Tabs,
  Textarea,
} from '../components/ui';

const ALL_VENDORS: Vendor[] = ['cisco_ios', 'arista_eos', 'juniper_junos', 'nokia_srlinux', 'frr'];
const SEVERITIES: Severity[] = ['critical', 'high', 'medium', 'low', 'info'];

export function CompliancePage() {
  const { hasRole } = useAuth();
  const canEdit = hasRole('admin', 'operator');
  const canDelete = hasRole('admin');

  const [tab, setTab] = useState<'violations' | 'rules' | 'toml'>('violations');
  const [summary, setSummary] = useState<ComplianceSummaryDTO | null>(null);
  const [violations, setViolations] = useState<DeviceViolationDTO[]>([]);
  const [rules, setRules] = useState<ComplianceRuleDTO[]>([]);
  const [tomlText, setTomlText] = useState('');
  const [overwriteTOML, setOverwriteTOML] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [ruleModalOpen, setRuleModalOpen] = useState(false);
  const [editingRule, setEditingRule] = useState<ComplianceRuleDTO | null>(null);
  const [ruleForm, setRuleForm] = useState<ComplianceRuleRequest>({
    rule_key: '',
    name: '',
    description: '',
    severity: 'high',
    vendors: ['cisco_ios'],
    section_regex: '',
    require_section_match: false,
    match_type: 'must_contain',
    pattern: '',
    enabled: true,
  });
  const [testVendor, setTestVendor] = useState<Vendor>('cisco_ios');
  const [testConfig, setTestConfig] = useState(
    'hostname core-rtr-1\nline vty 0 4\n transport input ssh\n',
  );
  const [testResult, setTestResult] = useState<RuleTestResponse | null>(null);

  const load = useCallback(async () => {
    try {
      const [sum, viols, ruleList] = await Promise.all([
        api.complianceSummary(),
        api.listViolations(),
        api.listRules(),
      ]);
      setSummary(sum);
      setViolations(viols.items);
      setRules(ruleList.items);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load compliance data');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function openNewRule() {
    setEditingRule(null);
    setRuleForm({
      rule_key: '',
      name: '',
      description: '',
      severity: 'high',
      vendors: ['cisco_ios'],
      section_regex: '',
      require_section_match: false,
      match_type: 'must_contain',
      pattern: '',
      enabled: true,
    });
    setTestResult(null);
    setRuleModalOpen(true);
  }

  function openEditRule(r: ComplianceRuleDTO) {
    setEditingRule(r);
    setRuleForm({
      rule_key: r.rule_key,
      name: r.name,
      description: r.description,
      severity: r.severity,
      vendors: r.vendors,
      section_regex: r.section_regex,
      require_section_match: r.require_section_match,
      match_type: r.match_type,
      pattern: r.pattern,
      enabled: r.enabled,
    });
    setTestVendor(r.vendors[0] ?? 'cisco_ios');
    setTestResult(null);
    setRuleModalOpen(true);
  }

  function toggleVendor(v: Vendor) {
    setRuleForm((prev) => ({
      ...prev,
      vendors: prev.vendors.includes(v)
        ? prev.vendors.filter((x) => x !== v)
        : [...prev.vendors, v],
    }));
  }

  async function handleSaveRule(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      if (editingRule) {
        await api.updateRule(editingRule.id, ruleForm);
      } else {
        await api.createRule(ruleForm);
      }
      setRuleModalOpen(false);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save rule');
    }
  }

  async function handleTestRule() {
    setError(null);
    try {
      const res = await api.testRule({
        rule: ruleForm,
        vendor: testVendor,
        config_text: testConfig,
      });
      setTestResult(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Rule test failed');
    }
  }

  async function handleDeleteRule(r: ComplianceRuleDTO) {
    if (!window.confirm(`Delete compliance rule "${r.name}"?`)) return;
    try {
      await api.deleteRule(r.id);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  }

  async function handleReevaluate() {
    setNotice(null);
    try {
      const res = await api.reevaluateCompliance();
      setNotice(
        `Re-evaluated ${res.evaluated} snapshots: ${res.compliant} compliant, ${res.non_compliant} non-compliant`,
      );
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Re-evaluation failed');
    }
  }

  async function handleExportTOML() {
    try {
      const out = await api.exportRulesTOML();
      setTomlText(out);
      setNotice('Loaded active rules into TOML editor');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Export failed');
    }
  }

  async function handleImportTOML() {
    setNotice(null);
    try {
      const res = await api.importRulesTOML({ toml: tomlText, overwrite: overwriteTOML });
      setNotice(`TOML import: ${res.created} created, ${res.updated} updated, ${res.skipped} skipped`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'TOML import failed');
    }
  }

  const openCritHigh = summary
    ? (summary.open_violations_by_severity.critical ?? 0) +
      (summary.open_violations_by_severity.high ?? 0)
    : 0;

  return (
    <div className="flex flex-1 flex-col">
      <PageHeader
        title="Compliance"
        meta={
          summary ? (
            <span className="tabular-nums">
              {summary.enabled_rules} of {summary.total_rules} rules active
            </span>
          ) : null
        }
        actions={
          canEdit ? (
            <>
              <Button variant="secondary" size="sm" onClick={handleReevaluate}>
                <Play size={13} strokeWidth={1.6} />
                <span>Re-evaluate</span>
              </Button>
              <Button variant="primary" size="sm" onClick={openNewRule}>
                <Plus size={14} strokeWidth={1.8} />
                <span>New Rule</span>
              </Button>
            </>
          ) : null
        }
      />

      {summary && (
        <MetricStrip
          items={[
            { label: 'Total Devices', value: summary.total_devices },
            {
              label: 'Compliant',
              value: summary.compliant_devices,
              tone: summary.compliant_devices > 0 ? 'ok' : 'default',
            },
            {
              label: 'Non-compliant',
              value: summary.non_compliant_devices,
              tone: summary.non_compliant_devices > 0 ? 'err' : 'default',
            },
            {
              label: 'Active Rules',
              value: summary.enabled_rules,
              sub: `${summary.total_rules} total`,
            },
            {
              label: 'High / Critical Open',
              value: openCritHigh,
              tone: openCritHigh > 0 ? 'err' : 'default',
            },
          ]}
        />
      )}

      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { id: 'violations', label: 'Violations', count: violations.length },
          { id: 'rules', label: 'Rules', count: rules.length },
          { id: 'toml', label: 'TOML Policy' },
        ]}
      />

      <div className="flex-1 space-y-3 p-5">
        {error && <ErrorBanner message={error} />}
        {notice && (
          <div className="rounded border border-[var(--border)] bg-[var(--bg-rail)] px-3 py-2 text-[12px] text-[var(--fg-secondary)]">
            {notice}
          </div>
        )}

        {tab === 'violations' && (
          <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
            {violations.length === 0 ? (
              <EmptyState message="No open compliance violations." />
            ) : (
              <div className="overflow-x-auto">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Device</th>
                      <th>Vendor</th>
                      <th>Rule</th>
                      <th>Severity</th>
                      <th>Citation</th>
                    </tr>
                  </thead>
                  <tbody>
                    {violations.map((v) => {
                      const first = v.result.details[0];
                      return (
                        <tr key={v.result.id}>
                          <td>
                            <Link
                              to={`/devices/${v.device_id}`}
                              className="font-medium text-[var(--fg)] hover:underline"
                            >
                              {v.device_name}
                            </Link>
                          </td>
                          <td className="text-[12px] text-[var(--fg-secondary)]">
                            {vendorLabel(v.vendor)}
                          </td>
                          <td>
                            <div>{v.result.rule_name}</div>
                            <div className="font-mono text-[11px] text-[var(--fg-muted)]">
                              {v.result.rule_key}
                            </div>
                          </td>
                          <td>
                            <SeverityTag severity={v.result.severity} />
                          </td>
                          <td className="font-mono text-[12px] text-[var(--fg-secondary)]">
                            {first
                              ? `${first.section ? `[${first.section}] ` : ''}${first.line ? `L${first.line}: ` : ''}${first.message}`
                              : 'Rule failed'}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}

        {tab === 'rules' && (
          <div className="overflow-hidden rounded border border-[var(--border)] bg-[var(--bg-surface)]">
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Rule</th>
                    <th>Severity</th>
                    <th>Vendors</th>
                    <th>Section Scope</th>
                    <th>Pattern</th>
                    <th>State</th>
                    {canEdit && <th className="text-right">Actions</th>}
                  </tr>
                </thead>
                <tbody>
                  {rules.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <div className="font-medium">{r.name}</div>
                        <div className="font-mono text-[11px] text-[var(--fg-muted)]">
                          {r.rule_key}
                        </div>
                      </td>
                      <td>
                        <SeverityTag severity={r.severity} />
                      </td>
                      <td className="text-[12px] text-[var(--fg-secondary)]">
                        {r.vendors.map(vendorLabel).join(', ')}
                      </td>
                      <td className="font-mono text-[12px] text-[var(--fg-secondary)]">
                        {r.section_regex || 'Global'}
                      </td>
                      <td className="max-w-[260px] truncate font-mono text-[12px] text-[var(--fg-secondary)]">
                        <span className="text-[var(--fg-muted)] mr-1">{r.match_type}:</span>
                        {r.pattern}
                      </td>
                      <td className="text-[12px]">
                        <span style={{ color: r.enabled ? 'var(--ok)' : 'var(--fg-muted)' }}>
                          {r.enabled ? 'Enabled' : 'Disabled'}
                        </span>
                      </td>
                      {canEdit && (
                        <td className="text-right">
                          <div className="inline-flex items-center gap-1">
                            <Button
                              variant="ghost"
                              size="xs"
                              onClick={() => openEditRule(r)}
                              title="Edit rule"
                            >
                              <Pencil size={12} strokeWidth={1.6} />
                            </Button>
                            {canDelete && (
                              <Button
                                variant="ghost"
                                size="xs"
                                onClick={() => handleDeleteRule(r)}
                                title="Delete rule"
                                className="hover:text-[var(--err)]"
                              >
                                <Trash2 size={12} strokeWidth={1.6} />
                              </Button>
                            )}
                          </div>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {tab === 'toml' && (
          <div className="space-y-3 rounded border border-[var(--border)] bg-[var(--bg-surface)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Button variant="secondary" size="sm" onClick={handleExportTOML}>
                  Load Current Policies
                </Button>
                {canEdit && (
                  <Button variant="primary" size="sm" onClick={handleImportTOML}>
                    Import TOML
                  </Button>
                )}
              </div>
              {canEdit && (
                <label className="inline-flex items-center gap-2 text-[12px] text-[var(--fg-secondary)]">
                  <input
                    type="checkbox"
                    checked={overwriteTOML}
                    onChange={(e) => setOverwriteTOML(e.target.checked)}
                  />
                  Overwrite existing keys
                </label>
              )}
            </div>
            <Textarea
              rows={15}
              className="font-mono"
              value={tomlText}
              onChange={(e) => setTomlText(e.target.value)}
              placeholder='[[rule]]\nrule_key = "ios-ssh-v2"\nname = "Require SSHv2"\n...'
            />
          </div>
        )}
      </div>

      {ruleModalOpen && (
        <Modal
          title={editingRule ? `Edit ${editingRule.name}` : 'New Compliance Rule'}
          onClose={() => setRuleModalOpen(false)}
          maxWidth="max-w-4xl"
        >
          <form onSubmit={handleSaveRule} className="grid grid-cols-1 gap-5 lg:grid-cols-2">
            <div className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <Field label="Rule Key">
                  <Input
                    required
                    className="font-mono"
                    value={ruleForm.rule_key}
                    onChange={(e) => setRuleForm({ ...ruleForm, rule_key: e.target.value })}
                    placeholder="ios-ssh-v2-only"
                  />
                </Field>
                <Field label="Severity">
                  <Select
                    className="w-full"
                    value={ruleForm.severity}
                    onChange={(e) =>
                      setRuleForm({ ...ruleForm, severity: e.target.value as Severity })
                    }
                  >
                    {SEVERITIES.map((s) => (
                      <option key={s} value={s}>
                        {s}
                      </option>
                    ))}
                  </Select>
                </Field>
              </div>

              <Field label="Name">
                <Input
                  required
                  value={ruleForm.name}
                  onChange={(e) => setRuleForm({ ...ruleForm, name: e.target.value })}
                  placeholder="Require SSHv2 on VTY lines"
                />
              </Field>

              <Field label="Description">
                <Input
                  value={ruleForm.description}
                  onChange={(e) => setRuleForm({ ...ruleForm, description: e.target.value })}
                />
              </Field>

              <div>
                <div className="mb-1 text-[12px] font-medium text-[var(--fg-secondary)]">
                  Target Vendors
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {ALL_VENDORS.map((v) => {
                    const checked = ruleForm.vendors.includes(v);
                    return (
                      <button
                        key={v}
                        type="button"
                        onClick={() => toggleVendor(v)}
                        className="rounded border px-2 py-1 text-[11px] font-medium transition-colors"
                        style={{
                          borderColor: checked ? 'var(--accent)' : 'var(--border)',
                          backgroundColor: checked ? 'var(--accent-tint)' : 'var(--bg-inset)',
                          color: checked ? 'var(--fg)' : 'var(--fg-secondary)',
                        }}
                      >
                        {vendorLabel(v)}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <Field label="Section Regex" hint="optional">
                  <Input
                    className="font-mono"
                    value={ruleForm.section_regex}
                    onChange={(e) =>
                      setRuleForm({ ...ruleForm, section_regex: e.target.value })
                    }
                    placeholder="^line vty"
                  />
                </Field>
                <Field label="Match Type">
                  <Select
                    className="w-full"
                    value={ruleForm.match_type}
                    onChange={(e) =>
                      setRuleForm({ ...ruleForm, match_type: e.target.value as MatchType })
                    }
                  >
                    <option value="must_contain">must_contain</option>
                    <option value="must_not_contain">must_not_contain</option>
                  </Select>
                </Field>
              </div>

              <Field label="RE2 Pattern">
                <Input
                  required
                  className="font-mono"
                  value={ruleForm.pattern}
                  onChange={(e) => setRuleForm({ ...ruleForm, pattern: e.target.value })}
                  placeholder="^\s*transport input ssh$"
                />
              </Field>

              <div className="flex flex-wrap gap-4 text-[12px] text-[var(--fg-secondary)]">
                <label className="inline-flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={ruleForm.require_section_match}
                    onChange={(e) =>
                      setRuleForm({ ...ruleForm, require_section_match: e.target.checked })
                    }
                  />
                  Require matching section
                </label>
                <label className="inline-flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={ruleForm.enabled ?? true}
                    onChange={(e) => setRuleForm({ ...ruleForm, enabled: e.target.checked })}
                  />
                  Enabled
                </label>
              </div>
            </div>

            <div className="flex flex-col space-y-3 border-t pt-4 lg:border-t-0 lg:border-l lg:border-[var(--border)] lg:pl-5 lg:pt-0">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold uppercase tracking-[0.04em] text-[var(--fg-secondary)]">
                  Live Rule Tester
                </span>
                <Select
                  value={testVendor}
                  onChange={(e) => setTestVendor(e.target.value as Vendor)}
                >
                  {ALL_VENDORS.map((v) => (
                    <option key={v} value={v}>
                      {vendorLabel(v)}
                    </option>
                  ))}
                </Select>
              </div>

              <Textarea
                rows={9}
                aria-label="Test config snippet"
                placeholder="hostname core-rtr-1&#10;line vty 0 4&#10; transport input ssh"
                className="flex-1 font-mono"
                value={testConfig}
                onChange={(e) => setTestConfig(e.target.value)}
              />

              <Button type="button" variant="secondary" onClick={handleTestRule}>
                Test Rule
              </Button>

              {testResult && (
                <div
                  className="rounded border p-2.5 text-[12px]"
                  style={{
                    borderColor: testResult.passed
                      ? 'color-mix(in srgb, var(--ok) 40%, transparent)'
                      : 'color-mix(in srgb, var(--err) 40%, transparent)',
                    backgroundColor: testResult.passed ? 'var(--ok-tint)' : 'var(--err-tint)',
                    color: testResult.passed ? 'var(--ok)' : 'var(--err)',
                  }}
                >
                  <div className="font-semibold">
                    {testResult.passed ? 'PASS' : 'FAIL'}
                  </div>
                  {testResult.citations.map((c, idx) => (
                    <div key={idx} className="mt-1 font-mono text-[11px] text-[var(--fg)]">
                      {c.section ? `[${c.section}] ` : ''}
                      {c.line ? `L${c.line}: ` : ''}
                      {c.message}
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="lg:col-span-2 flex justify-end gap-2 border-t border-[var(--border)] pt-3">
              <Button type="button" variant="secondary" onClick={() => setRuleModalOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary">
                Save Rule
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
