import { test, expect } from '@playwright/test';

test.use({
  launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE },
  reducedMotion: 'reduce',
});
test.setTimeout(90000);

test('Z.ai account deletion confirms scope, handles failure and refreshes the list', async ({
  page,
}) => {
  let deleted = false;
  let fail = true;
  let deletes = 0;
  let csrf = 0;
  let rotatedCsrf = true;
  await page.route('**/auth/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/auth/csrf') {
      csrf++;
      await route.fulfill({
        json: { csrf_token: `csrf-${csrf}` },
        headers: { 'Set-Cookie': `cpa_local_csrf=csrf-${csrf}; Path=/; SameSite=Strict` },
      });
    } else
      await route.fulfill({
        json:
          path === '/auth/status'
            ? { enabled: true, mode: 'local' }
            : { user: { id: 'admin', email: 'admin@example.com', role: 'admin' } },
      });
  });
  await page.route('**/v0/management/**', async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname.endsWith('/auth-files') && request.method() === 'DELETE') {
      deletes++;
      expect(request.headers().authorization).toBeUndefined();
      expect(request.headers()['x-csrf-token']).toBe(`csrf-${csrf}`);
      expect(request.postDataJSON()).toEqual({ names: ['zai-account-target'] });
      if (rotatedCsrf) {
        rotatedCsrf = false;
        await route.fulfill({
          status: 403,
          json: { error: 'invalid request origin or CSRF token' },
        });
        return;
      }
      if (fail)
        await route.fulfill({ status: 500, json: { error: 'Could not save configuration' } });
      else {
        deleted = true;
        await route.fulfill({ json: { status: 'ok', deleted: 1, files: ['zai-account-target'] } });
      }
    } else if (url.pathname.endsWith('/auth-files')) {
      await route.fulfill({
        json: {
          files: [
            ...(!deleted
              ? [
                  {
                    name: 'zai-account-target',
                    label: 'Z.ai · 1',
                    type: 'zai',
                    account_group: true,
                    config_backed: true,
                    runtime_only: true,
                    plans: [
                      { type: 'start', enabled: true },
                      { type: 'coding', enabled: true },
                    ],
                  },
                ]
              : []),
            { name: 'codex-example.json', type: 'codex' },
          ],
        },
      });
    } else await route.fulfill({ json: {} });
  });
  await page.goto('/#/auth-files');
  const card = page.locator('article').filter({ has: page.getByText('Z.ai · 1', { exact: true }) });
  await expect(card).toBeVisible();
  const remove = card.getByRole('button', { name: 'Delete Z.ai account', exact: true });
  await expect(remove).toBeVisible();
  await page.screenshot({ path: 'test-results/zai-delete-desktop.png', fullPage: true });
  await remove.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('Both Start and Coding credentials');
  await expect(dialog).toContainText('Z.ai · 1');
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  expect(deletes).toBe(0);
  await remove.click();
  await dialog.getByRole('button', { name: 'Confirm', exact: true }).click();
  await expect(page.getByText(/Could not save configuration/)).toBeVisible();
  await expect(card).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await remove.click();
  await expect(dialog).toBeVisible();
  await page.screenshot({ path: 'test-results/zai-delete-confirm-mobile.png', fullPage: true });
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  // A second tab can change the CSRF cookie while this page remains open.
  await page
    .context()
    .addCookies([{ name: 'cpa_local_csrf', value: 'other-tab', url: 'http://127.0.0.1:5174' }]);
  fail = false;
  await remove.click();
  await dialog.getByRole('button', { name: 'Confirm', exact: true }).click();
  await expect(card).toHaveCount(0);
  await expect(
    page.getByRole('checkbox', { name: 'Select credential codex-example.json', exact: true })
  ).toBeVisible();
  expect(deletes).toBe(3);
  expect(csrf).toBe(3);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.reload();
  await expect(card).toHaveCount(0);
  await expect(page.locator('.header-identity')).toContainText('admin@example.com');
});

test('local session survives upstream 401 and an unavailable session check, but honors revocation', async ({
  page,
}) => {
  let sessionStatus = 200;
  let checks = 0;
  await page.route('**/auth/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/auth/status') return route.fulfill({ json: { enabled: true, mode: 'local' } });
    if (path === '/auth/me') {
      checks++;
      return route.fulfill({
        status: sessionStatus,
        json:
          sessionStatus === 200
            ? { user: { id: 'admin', email: 'admin@example.com', role: 'admin' } }
            : { error: 'authentication unavailable' },
      });
    }
    return route.fulfill({ json: { csrf_token: 'csrf' } });
  });
  await page.route('**/v0/management/**', (route) => route.fulfill({ json: { files: [] } }));
  await page.goto('/#/auth-files');
  await expect(page.locator('.header-identity')).toContainText('admin@example.com');
  const initialChecks = checks;
  await page.evaluate(() => window.dispatchEvent(new Event('unauthorized')));
  await expect.poll(() => checks).toBe(initialChecks + 1);
  await expect(page.locator('.header-identity')).toContainText('admin@example.com');
  sessionStatus = 503;
  await page.evaluate(() => window.dispatchEvent(new Event('unauthorized')));
  await expect.poll(() => checks).toBe(initialChecks + 2);
  await expect(page.locator('.header-identity')).toContainText('admin@example.com');
  sessionStatus = 401;
  await page.evaluate(() => window.dispatchEvent(new Event('unauthorized')));
  await page.waitForURL('**/#/login');
  await expect(page.locator('input[type=email]')).toBeVisible();
});
