import { test, expect } from '@playwright/test';

test.use({ launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } });
test.setTimeout(90000);

test('model access switches persist, recover from save errors, and re-enable blocked IDs', async ({
  page,
}) => {
  let policy = { 'disabled-providers': [] as string[], 'disabled-models': [] as string[] };
  let failSave = false;
  await page.route('**/auth/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill({
      json:
        path === '/auth/status'
          ? { enabled: true, mode: 'local' }
          : path === '/auth/csrf'
            ? { csrf_token: 'csrf-test' }
            : { user: { id: 'admin', email: 'admin@example.com', role: 'admin' } },
    });
  });
  await page.route('**/v0/management/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith('/model-access')) {
      if (request.method() === 'PUT') {
        expect(request.headers().authorization).toBeUndefined();
        expect(request.headers()['x-csrf-token']).toBe('csrf-test');
        if (failSave) {
          await route.fulfill({ status: 500, json: { error: 'Save failed' } });
          return;
        }
        policy = request.postDataJSON();
        await route.fulfill({ json: { status: 'ok' } });
      } else
        await route.fulfill({
          json: { policy, catalog: { zai: ['start/glm-5.3'], codex: ['gpt-test'] } },
        });
    } else await route.fulfill({ json: path.endsWith('/auth-files') ? { files: [] } : {} });
  });
  await page.goto('/#/ai-providers', { waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('link', { name: /Model access/ })).toBeVisible();
  await expect(page.getByLabel('Additional model ID to block (exact ID)')).toHaveCount(0);
  await expect(page.getByRole('checkbox', { name: 'Enable model start/glm-5.3' })).toHaveCount(0);
  await page.locator('a[href="#/model-access"]').click();
  await expect(page).toHaveURL(/#\/model-access$/);
  await expect(page.getByRole('heading', { name: 'Model access', level: 1 })).toBeVisible();
  const provider = page.getByRole('checkbox', { name: 'Enable provider zai', exact: true });
  await expect(provider).toHaveCount(1);
  await expect(provider).toBeChecked();
  await provider.locator('..').click();
  await expect(provider).not.toBeChecked();
  expect(policy['disabled-providers']).toEqual(['zai']);
  const model = page.getByRole('checkbox', { name: 'Enable model start/glm-5.3', exact: true });
  await model.locator('..').click();
  await expect(model).not.toBeChecked();
  expect(policy['disabled-models']).toEqual(['start/glm-5.3']);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(model).not.toBeChecked();
  failSave = true;
  await model.locator('..').click();
  await expect(page.getByRole('alert').filter({ hasText: 'Save failed' })).toBeVisible();
  await expect(model).not.toBeChecked();
  failSave = false;
  await model.locator('..').click();
  await expect(model).toBeChecked();
  await provider.locator('..').click();
  await expect(provider).toBeChecked();
  await page.getByLabel('Additional model ID to block (exact ID)').fill('future-model');
  await page.getByRole('button', { name: 'Block model', exact: true }).click();
  const future = page.getByRole('checkbox', { name: 'Enable model future-model', exact: true });
  await expect(future).not.toBeChecked();
  await future.locator('..').click();
  await expect(future).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() =>
      page.locator('.sidebar').evaluate((element) => element.getBoundingClientRect().right)
    )
    .toBeLessThanOrEqual(0);
  await page.screenshot({ path: 'test-results/model-access-mobile.png', fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true
  );
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({ path: 'test-results/model-access-desktop.png', fullPage: true });
});
