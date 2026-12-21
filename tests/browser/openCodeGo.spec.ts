import { expect, test } from '@playwright/test';

test('OpenCode Go starts device authorization and cancels without a callback', async ({ page }) => {
  await page.route('**/auth/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    const json =
      path === '/auth/me'
        ? { user: { id: 'test', email: 'admin@example.com', role: 'admin' } }
        : { enabled: true, mode: 'local', csrf_token: 'test-csrf' };
    return route.fulfill({ json });
  });
  await page.route('**/v0/management/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    const json = path.endsWith('/oauth-session') ? { cancelled: true } : { status: 'wait' };
    return route.fulfill({ json });
  });
  await page.route('**/v8/management/oauth/auth-url?provider=opencode-go', (route) =>
    route.fulfill({
      json: {
        url: 'https://opencode.ai/console/device',
        user_code: 'TEST-1001',
        state: 'go-test',
        flow: 'device_code',
      },
    })
  );
  test.setTimeout(90000);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto('/#/oauth');
  const login = page.getByRole('button', { name: 'Log in to OpenCode Go' });
  await login.click();
  await expect(page.getByText('TEST-1001')).toBeVisible();
  await page.getByRole('button', { name: 'Cancel OpenCode Go Login' }).click();
  await expect(page.getByText('TEST-1001')).toHaveCount(0);
  await expect(login).toBeEnabled();
});
