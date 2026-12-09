import { test, expect } from '@playwright/test';

test.use({ launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } });
test.setTimeout(90000);

test('one card per Z.ai account and compact routing dialog', async ({ page }) => {
  let settings = {
    strategy: 'round-robin',
    batch_size: 1,
    max_credentials: 0,
    retry_rounds: 0,
    cooldown_wait_seconds: 0,
    zai_concurrency: 1,
    session_affinity: false,
  };
  let routingReads = 0;
  let synced = false;
  let disabled = false;
  await page.route('**/auth/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill({
      json:
        path === '/auth/status'
          ? { enabled: true, mode: 'local' }
          : path === '/auth/csrf'
            ? { csrf_token: 'routing-csrf' }
            : { user: { id: 'admin', email: 'admin@example.com', role: 'admin' } },
    });
  });
  await page.route('**/v0/management/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() !== 'GET') {
      expect(request.headers().authorization).toBeUndefined();
      expect(request.headers()['x-csrf-token']).toBe('routing-csrf');
    }
    if (path.endsWith('/account-routing')) {
      if (request.method() === 'PUT') settings = request.postDataJSON();
      else routingReads++;
      await route.fulfill({ json: request.method() === 'GET' ? settings : { status: 'ok' } });
    } else if (path.endsWith('/zai-start-routing/sync')) {
      synced = true;
      await route.fulfill({ json: { total: 11, active: 10 } });
    } else if (path.endsWith('/auth-files/status')) {
      expect(request.postDataJSON().name).toBe('zai-account-01');
      disabled = request.postDataJSON().disabled;
      await route.fulfill({ json: { status: 'ok', disabled } });
    } else if (path.endsWith('/auth-files')) {
      await route.fulfill({
        json: {
          files: Array.from({ length: 11 }, (_, i) => ({
            name: `zai-account-${String(i + 1).padStart(2, '0')}`,
            type: 'zai',
            label: `Z.ai · ${i + 1}`,
            account_group: true,
            config_backed: true,
            runtime_only: true,
            auth_index: `account-${i + 1}`,
            disabled: i === 0 && disabled,
            plans: [
              ...(i < 10 ? [{ type: 'start', enabled: !(i === 0 && disabled) }] : []),
              { type: 'coding', enabled: !(i === 0 && disabled) },
            ],
          })),
        },
      });
    } else if (path.endsWith('/auth-files/models')) {
      await route.fulfill({ json: { models: [{ id: 'start/glm-5.3' }, { id: 'glm-5.3' }] } });
    } else await route.fulfill({ json: {} });
  });
  await page.goto('/#/auth-files', { waitUntil: 'domcontentloaded' });
  const card = page.locator('article').filter({ has: page.getByText('Z.ai · 1', { exact: true }) });
  await expect(card).toBeVisible();
  await expect(card.getByText('Start Plan', { exact: true })).toBeVisible();
  await expect(card.getByText('Coding Plan', { exact: true })).toBeVisible();
  await expect(card.getByRole('button', { name: 'Download', exact: true })).toHaveCount(0);
  await expect(page.getByLabel('Requests before switching', { exact: true })).toHaveCount(0);
  expect(routingReads).toBe(0);
  const toggle = card.getByRole('checkbox', { name: 'Enable credential Z.ai · 1', exact: true });
  await toggle.locator('..').click();
  await expect(toggle).not.toBeChecked();
  await expect(card.getByText('Start Plan · Off', { exact: true })).toBeVisible();
  await expect(card.getByText('Coding Plan · Off', { exact: true })).toBeVisible();
  await toggle.locator('..').click();
  await expect(toggle).toBeChecked();
  await expect(card.getByText('Start Plan', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Account rotation', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Account rotation', exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel('Concurrent Z.ai requests', { exact: true })).toBeHidden();
  await expect(dialog.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
  await dialog.getByLabel('Requests before switching', { exact: true }).fill('3');
  const allAccounts = dialog.getByRole('checkbox', {
    name: 'Try every available account',
    exact: true,
  });
  await expect(allAccounts).toBeChecked();
  await allAccounts.locator('..').click();
  await dialog.getByLabel('Account limit', { exact: true }).fill('4');
  await dialog.getByText('Advanced settings', { exact: true }).click();
  await dialog.getByLabel('Concurrent Z.ai requests', { exact: true }).fill('2');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog).toBeHidden();
  expect(settings.batch_size).toBe(3);
  expect(settings.max_credentials).toBe(4);
  expect(settings.zai_concurrency).toBe(2);
  await page.getByRole('button', { name: 'Account rotation', exact: true }).click();
  await expect(dialog.getByLabel('Requests before switching', { exact: true })).toHaveValue('3');
  await dialog.getByLabel('Requests before switching', { exact: true }).fill('9');
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole('button', { name: 'Account rotation', exact: true }).click();
  await expect(dialog.getByLabel('Requests before switching', { exact: true })).toHaveValue('3');
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole('button', { name: /^Z\.ai\s*11$/ }).click();
  await page.getByRole('button', { name: 'Sync Z.ai accounts', exact: true }).click();
  await expect.poll(() => synced).toBe(true);
  await expect(
    page.getByText('10 of 11 Z.ai accounts have active Start quota', { exact: true })
  ).toBeVisible();
  expect(synced).toBe(true);
  await page.screenshot({ path: 'test-results/zai-accounts-desktop.png', fullPage: true });
  await page.getByRole('button', { name: 'Account rotation', exact: true }).click();
  await expect(dialog).toBeVisible();
  await page.screenshot({
    path: 'test-results/account-routing-dialog-desktop.png',
    fullPage: false,
    animations: 'disabled',
  });
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(dialog).toBeHidden();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.locator('.sidebar').evaluate((e) => e.getBoundingClientRect().right))
    .toBeLessThanOrEqual(0);
  await page.screenshot({ path: 'test-results/zai-accounts-mobile.png', fullPage: true });
  await page.getByRole('button', { name: 'Account rotation', exact: true }).click();
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate((e) => e.getBoundingClientRect().right)).toBeLessThanOrEqual(390);
  await page.screenshot({
    path: 'test-results/account-routing-dialog-mobile.png',
    fullPage: false,
    animations: 'disabled',
  });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true
  );
});
