import { test, expect } from '@playwright/test';

for (const role of ['user', 'admin']) {
  test(`${role} cookie login and route isolation`, async ({ page }) => {
    test.setTimeout(60000);
    let loggedIn = false;
    const requests: { path: string; method: string; auth?: string; csrf?: string }[] = [];
    await page.route('**/auth/**', async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      requests.push({
        path,
        method: request.method(),
        auth: request.headers().authorization,
        csrf: request.headers()['x-csrf-token'],
      });
      let body: unknown = {};
      let status = 200;
      if (path === '/auth/status') body = { enabled: true, mode: 'local' };
      else if (path === '/auth/csrf') body = { csrf_token: 'test-csrf' };
      else if (path === '/auth/login') {
        expect(request.postDataJSON()).toEqual({
          email: 'person@example.com',
          password: 'valid-password-123',
        });
        loggedIn = true;
      } else if (path === '/auth/me') {
        status = loggedIn ? 200 : 401;
        body = loggedIn
          ? { user: { id: 'one', email: 'person@example.com', name: 'Person', role } }
          : { error: 'authentication failed' };
      } else if (path === '/auth/sessions')
        body = { sessions: [{ id: 'current', current: true, persistent: true }] };
      else if (path === '/auth/logout') loggedIn = false;
      await route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify(body),
        headers: { 'Set-Cookie': 'mock-session=one; Path=/; HttpOnly' },
      });
    });
    await page.route('**/v0/management/**', async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      requests.push({
        path,
        method: request.method(),
        auth: request.headers().authorization,
        csrf: request.headers()['x-csrf-token'],
      });
      const body = path.endsWith('/users')
        ? { users: [], total: 0 }
        : path.endsWith('/auth-files')
          ? { files: [] }
          : {};
      await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
    });
    await page.goto('/#/login');
    await page.locator('input[type=email]').fill('person@example.com');
    await page.locator('input[type=password]').fill('valid-password-123');
    await page.getByRole('button', { name: 'Show password', exact: true }).click();
    await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'text');
    await page.getByRole('button', { name: 'Hide password', exact: true }).click();
    await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'password');
    await page.locator('button[type=submit]').click();
    await page.waitForURL(role === 'user' ? '**/#/account' : '**/#/');
    if (role === 'user') {
      await expect(page.getByText('Until signed out or revoked', { exact: false })).toBeVisible();
      await page.goto('/#/config');
      await page.waitForURL('**/#/account');
      await expect(page.locator('.header-identity')).toContainText('person@example.com');
      page.once('dialog', (dialog) => dialog.dismiss());
      await page.getByRole('button', { name: 'Revoke other sessions', exact: true }).click();
      expect(requests.some((request) => request.path === '/auth/sessions/revoke-others')).toBe(
        false
      );
      page.once('dialog', (dialog) => dialog.accept());
      await page.getByRole('button', { name: 'Revoke other sessions', exact: true }).click();
      await expect
        .poll(() => requests.some((request) => request.path === '/auth/sessions/revoke-others'))
        .toBe(true);
      expect(
        requests.find((request) => request.path === '/auth/sessions/revoke-others')?.csrf
      ).toBe('test-csrf');
      await expect(page.locator('.header-identity')).toBeVisible();
      await expect(page.locator('a[href="#/users"]')).toHaveCount(0);
      expect(requests.filter((request) => request.path.startsWith('/v0/management'))).toHaveLength(
        0
      );
    } else {
      await page.goto('/#/users');
      await expect(page.locator('input[type=email]')).toBeVisible();
      await page.locator('input[type=email]').fill('new@example.com');
      await page.locator('input[type=password]').fill('temporary-password-123');
      await page.getByRole('button', { name: 'Save', exact: true }).click();
      await expect
        .poll(() =>
          requests.some(
            (request) => request.path === '/v0/management/users' && request.method === 'POST'
          )
        )
        .toBe(true);
      expect(
        requests.find(
          (request) => request.path === '/v0/management/users' && request.method === 'POST'
        )?.csrf
      ).toBe('test-csrf');
    }
    expect(requests.every((request) => !request.auth)).toBe(true);
    expect(requests.find((request) => request.path === '/auth/login')?.csrf).toBe('test-csrf');
    expect(await page.evaluate(() => localStorage.getItem('managementKey'))).toBeNull();
    await page.screenshot({ path: `test-results/${role}.png`, fullPage: true });
  });
}

test('disabled local auth keeps Authentik gate', async ({ page }) => {
  await page.route('**/auth/status', (route) => route.fulfill({ json: { enabled: false } }));
  await page.route('**/auth/oidc/**', (route) =>
    route.fulfill({ json: { enabled: true, authenticated: false } })
  );
  await page.goto('/#/login');
  await expect(page.locator('#cpa-oidc-gate')).toBeVisible();
  await expect(page.locator('a[href="/auth/oidc/login"]')).toBeVisible();
});
