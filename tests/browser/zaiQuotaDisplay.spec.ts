import { test, expect } from '@playwright/test';

test.use({
  launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE },
  reducedMotion: 'reduce',
});
test.setTimeout(90000);

test('quota page merges Z.ai sources into eleven named and refreshable accounts', async ({
  page,
}) => {
  const accounts = Array.from({ length: 11 }, (_, i) => ({
    id: `2:${i}`,
    auth_file_id: `zai-account-${String(i + 1).padStart(2, '0')}`,
    name: `Z.ai · ${i + 1}`,
    identity: `identity-${i}`,
    disabled: false,
  }));
  const files = [
    { name: 'codex-example.json', type: 'codex', auth_index: 'codex-example' },
    { name: 'xai-example.json', type: 'xai', auth_index: 'xai-example' },
    { name: 'commandcode-example.json', type: 'commandcode' },
    { name: 'opencode-example.json', type: 'opencode-free' },
    ...accounts.map((account) => ({
      name: account.auth_file_id,
      label: account.name,
      type: 'zai',
      config_backed: true,
      account_group: true,
      runtime_only: true,
      plans: [
        { type: 'start', enabled: true },
        { type: 'coding', enabled: true },
      ],
    })),
  ];
  const queries: string[] = [];
  await page.route('**/auth/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill({
      json:
        path === '/auth/status'
          ? { enabled: true, mode: 'local' }
          : path === '/auth/csrf'
            ? { csrf_token: 'quota-csrf' }
            : { user: { id: 'admin', email: 'admin@example.com', role: 'admin' } },
    });
  });
  await page.route('**/v0/management/**', async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/auth-files')) await route.fulfill({ json: { files } });
    else if (url.pathname.endsWith('/zai-quota')) {
      const id = url.searchParams.get('id');
      if (!id) {
        await route.fulfill({ json: { accounts } });
        return;
      }
      queries.push(id);
      expect(accounts.some((account) => account.auth_file_id === id)).toBe(true);
      if (url.searchParams.get('plan') !== 'start') {
        await route.fulfill({
          status: 502,
          json: { error: 'Z.ai account has no active Coding Plan' },
        });
        return;
      }
      if (id === accounts[0].auth_file_id) {
        await route.fulfill({ json: { plans: [], balances: [] } });
        return;
      }
      const now = Math.floor(Date.now() / 1000);
      await route.fulfill({
        json: {
          plans: [
            {
              user_plan_id: 'start-plan',
              name: 'ZCode Start Plan',
              status: 'active',
              starts_at: now - 86400,
              ends_at: now + 3 * 86400,
              entitlements: [{ entitlement_id: 'daily', period: 'daily' }],
            },
          ],
          balances: [
            {
              bucket_id: 'glm',
              user_plan_id: 'start-plan',
              entitlement_id: 'daily',
              show_name: 'GLM-5.3',
              unit_type: 'token',
              total_units: 3000000,
              available_units: 2432531,
              remaining_units: 2432531,
              period_start: now - 3600,
              period_end: now + 3600,
              expires_at: now + 3600,
            },
            {
              bucket_id: 'flash',
              user_plan_id: 'start-plan',
              entitlement_id: 'daily',
              show_name: 'GLM-5.3-Flash',
              unit_type: 'token',
              total_units: 5000000,
              available_units: 4997933,
              remaining_units: 4997933,
              period_start: now - 3600,
              period_end: now + 3600,
              expires_at: now + 3600,
            },
          ],
        },
      });
    } else await route.fulfill({ json: {} });
  });
  await page.goto('/#/quota', { waitUntil: 'domcontentloaded' });
  await expect(page.getByText('13 credentials', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Z\.ai\s*11$/ })).toBeVisible();
  await expect(page.locator('article')).toHaveCount(13);
  await page.getByRole('button', { name: /^Z\.ai\s*11$/ }).click();
  await expect(page.locator('article')).toHaveCount(11);
  await page.getByRole('button', { name: 'Refresh all credentials', exact: true }).click();
  await expect(page.getByText('11 loaded', { exact: true })).toBeVisible();
  expect(queries).toHaveLength(22);
  expect(new Set(queries).size).toBe(11);
  const text = await page.locator('body').innerText();
  expect(text).not.toContain('Missing Z.ai account ID');
  expect(text).not.toContain('zai-account-');
  expect(text).not.toContain('need attention');
  expect(text).not.toContain('81.084366');
  expect(text).not.toContain('99.95866');
  await expect(page.getByText('81.1%', { exact: true }).first()).toBeVisible();
  await page.getByRole('searchbox').fill('Z.ai · 4');
  await expect(page.locator('article')).toHaveCount(1);
  await expect(page.locator('article').getByText('Z.ai · 4', { exact: true })).toBeVisible();
  await page.getByRole('searchbox').fill('');
  await expect(page.locator('article')).toHaveCount(11);
  await page.screenshot({
    path: 'test-results/zai-quota-deduplicated-desktop.png',
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.locator('.sidebar').evaluate((e) => e.getBoundingClientRect().right))
    .toBeLessThanOrEqual(0);
  await page.screenshot({ path: 'test-results/zai-quota-deduplicated-mobile.png', fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
