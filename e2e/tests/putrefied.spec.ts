import { expect, test } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';

const CISCO_CFG_PATH = path.resolve(__dirname, '../../testdata/configs/cisco_ios.cfg');
const ADMIN_USER = process.env.INITIAL_ADMIN_USER || 'admin';
const ADMIN_PASS = process.env.INITIAL_ADMIN_PASS || 'ChangeMeNow123!';

test.describe('Putrefied Tier-1 Browser E2E', () => {
  let originalCiscoCfg = '';

  test.beforeAll(() => {
    originalCiscoCfg = fs.readFileSync(CISCO_CFG_PATH, 'utf8');
  });

  test.afterAll(() => {
    if (originalCiscoCfg) {
      fs.writeFileSync(CISCO_CFG_PATH, originalCiscoCfg, 'utf8');
    }
  });

  test('full admin workflow, config mutation diff, compliance live tester, and auditor redaction', async ({ page, request }) => {
    const suffix = Date.now().toString().slice(-6);
    const credName = `pw-cred-${suffix}`;
    const devName = `pw-ios-${suffix}`;
    const auditorName = `pw-auditor-${suffix}`;

    // Clean any leftover mock-routers device from prior runs via API before UI walkthrough
    await request.post('/api/v1/auth/login', {
      data: { username: ADMIN_USER, password: ADMIN_PASS },
    });
    const listRes = await request.get('/api/v1/devices?limit=200');
    if (listRes.ok()) {
      const listJson = (await listRes.json()) as { items: Array<{ id: string; host: string }> };
      for (const d of listJson.items || []) {
        if (d.host === 'mock-routers') {
          await request.delete(`/api/v1/devices/${d.id}`);
        }
      }
    }
    await request.post('/api/v1/auth/logout');

    // 1. Login as Admin
    await page.goto('/login');
    await page.locator('#login-username').fill(ADMIN_USER);
    await page.locator('#login-password').fill(ADMIN_PASS);
    await page.getByRole('button', { name: /sign in/i }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByText('Total Devices')).toBeVisible();

    // 2. Create Credential Profile
    await page.getByRole('link', { name: 'Credentials' }).click();
    await page.getByRole('button', { name: /add credential/i }).click();
    await page.getByPlaceholder('cisco-readonly-prod').fill(credName);
    await page.getByPlaceholder('netops_ro').fill('admin');
    await page.getByPlaceholder('Enter SSH password').fill('admin123');
    await page.getByPlaceholder('Optional enable/privileged password').fill('enable123');
    await page.getByRole('button', { name: 'Create Profile' }).click();
    await expect(page.getByRole('cell', { name: credName })).toBeVisible();

    // 3. Add mock Cisco IOS device, Test SSH, and trigger Backup #1
    await page.getByRole('link', { name: 'Devices' }).click();
    await page.getByRole('button', { name: /add device/i }).click();
    await page.getByPlaceholder('core-rtr-01').fill(devName);
    await page.getByPlaceholder('10.0.0.1').fill('mock-routers');
    const portInput = page.locator('form input[type="number"]').first();
    await portInput.fill('2201');
    const selects = page.locator('form select');
    await selects.nth(0).selectOption('cisco_ios');
    await selects.nth(1).selectOption({ label: `${credName} (admin)` });
    await page.getByRole('button', { name: 'Create Device' }).click();

    const devRow = page.locator('tr', { hasText: devName });
    await expect(devRow).toBeVisible();

    // Test SSH inline
    await devRow.getByRole('button', { name: 'Test SSH' }).click();
    await expect(devRow.getByText(/SSH OK/i)).toBeVisible({ timeout: 15_000 });

    // Trigger Backup #1
    await devRow.getByRole('button', { name: 'Backup Now' }).click();
    await expect(page.getByText(/queued/i).first()).toBeVisible();

    // Open Device Detail and wait for Snapshot #1
    await devRow.getByRole('link', { name: devName }).click();
    await expect(page).toHaveURL(/\/devices\//);
    await expect
      .poll(
        async () => {
          await page.reload();
          return page.locator('table tbody tr').count();
        },
        { timeout: 20_000, intervals: [1000] },
      )
      .toBeGreaterThanOrEqual(1);
    await expect(page.getByText('hostname mock-ios')).toBeVisible();

    // 4. Mutate bind-mounted cisco_ios.cfg -> Backup #2 -> verify Diff Viewer & Compliance Flip
    const mutated = originalCiscoCfg
      .replace('line vty 5 15\n login local\n transport input ssh', 'line vty 5 15\n login local\n transport input telnet')
      .replace('line vty 5 15\r\n login local\r\n transport input ssh', 'line vty 5 15\r\n login local\r\n transport input telnet');
    fs.writeFileSync(CISCO_CFG_PATH, mutated, 'utf8');

    await page.getByRole('button', { name: 'Backup Now' }).click();
    await expect
      .poll(
        async () => {
          await page.reload();
          return page.locator('table tbody tr').count();
        },
        { timeout: 20_000, intervals: [1000] },
      )
      .toBeGreaterThanOrEqual(2);

    // Open Diff Viewer from latest snapshot row
    await page.getByRole('link', { name: 'Compare' }).first().click();
    await expect(page).toHaveURL(/\/diff/);
    await expect(page.getByText(/transport input telnet/).first()).toBeVisible();
    // Toggle Unified / Split view
    await page.getByRole('button', { name: /unified/i }).click();
    await page.getByRole('button', { name: /split/i }).click();

    // 5. Compliance Center: verify violation citation & Live Rule Tester
    await page.getByRole('link', { name: 'Compliance' }).click();
    await expect(page.getByText('line vty 5 15').first()).toBeVisible();

    await page.getByRole('button', { name: /new rule/i }).click();
    await page.getByPlaceholder('ios-ssh-v2-only').fill(`pw-live-test-${suffix}`);
    await page.getByPlaceholder('Require SSHv2 on VTY lines').fill('Live Test No Telnet');
    await page.getByPlaceholder('^line vty').fill('^line vty');
    await page.getByPlaceholder('^\\s*transport input ssh$').fill('transport input.*telnet');
    await page.locator('form select').nth(1).selectOption('must_not_contain');
    await page.getByLabel('Test config snippet').fill('line vty 5 15\n transport input telnet\n');
    await page.getByRole('button', { name: 'Test Rule' }).click();
    await expect(page.getByText('FAIL').first()).toBeVisible();
    await page.getByRole('button', { name: 'Cancel' }).click();

    // 6. Create Auditor user -> log out -> log in as Auditor -> verify redaction & hidden download
    await page.getByRole('link', { name: 'Admin' }).click();
    await page.getByRole('button', { name: /create user/i }).click();
    await page.getByPlaceholder('netops-alice').fill(auditorName);
    await page.getByPlaceholder('••••••••').fill('AuditorPass123!');
    await page.locator('form select').selectOption('auditor');
    await page.locator('form button[type="submit"]').click();
    await expect(page.getByRole('cell', { name: auditorName })).toBeVisible();

    // Logout & login as Auditor
    await page.getByTitle('Sign out').click();
    await expect(page).toHaveURL(/\/login/);
    await page.locator('#login-username').fill(auditorName);
    await page.locator('#login-password').fill('AuditorPass123!');
    await page.getByRole('button', { name: /sign in/i }).click();
    await expect(page).toHaveURL(/\/$/);

    // Auditor should not see Credentials or Admin nav links
    await expect(page.getByRole('link', { name: 'Credentials' })).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Admin' })).toHaveCount(0);

    await page.getByRole('link', { name: 'Devices' }).click();
    await expect(page).toHaveURL(/\/devices$/);
    await page.getByRole('link', { name: devName }).first().click();
    await expect(page.getByText(/redacted view/i)).toBeVisible();
    await expect(page.getByText('[REDACTED]').first()).toBeVisible();
    await expect(page.getByRole('link', { name: /download \.cfg/i })).toHaveCount(0);

    // 7. Settings theme switcher & persistence
    await page.getByRole('link', { name: 'Settings' }).click();
    await expect(page).toHaveURL(/\/settings$/);
    await page.locator('[data-theme-option="catppuccin-mocha"]').click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'catppuccin-mocha');
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'catppuccin-mocha');
    await page.locator('[data-theme-option="gruvbox-light"]').click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'gruvbox-light');
    await page.locator('[data-theme-option="system"]').click();
  });
});
