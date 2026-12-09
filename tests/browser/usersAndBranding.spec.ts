import { test, expect } from '@playwright/test';

async function mockAdmin(page: import('@playwright/test').Page) {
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
}

test('user identity editing and server search/pagination', async ({ page }) => {
  await mockAdmin(page);
  const queries: URLSearchParams[] = [];
  let edited: unknown;
  await page.route('**/v0/management/**', async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === '/v0/management/users') {
      queries.push(url.searchParams);
      const offset = Number(url.searchParams.get('offset'));
      const filtered = url.searchParams.get('query') === 'target';
      await route.fulfill({
        json: {
          total: filtered ? 1 : 21,
          users: [
            {
              id: 'target',
              email: 'target@example.com',
              name: offset ? 'Last User' : 'Target User',
              role: 'user',
            },
          ],
        },
      });
    } else if (url.pathname === '/v0/management/users/target') {
      edited = request.postDataJSON();
      expect(request.headers().authorization).toBeUndefined();
      expect(request.headers()['x-csrf-token']).toBe('csrf-test');
      await route.fulfill({ status: 204 });
    } else await route.fulfill({ json: url.pathname.endsWith('/auth-files') ? { files: [] } : {} });
  });
  await page.goto('/#/users');
  await expect(page.getByText('Target User', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByText('Last User', { exact: true })).toBeVisible();
  expect(queries.at(-1)?.get('offset')).toBe('20');
  expect(queries.at(-1)?.get('limit')).toBe('20');
  const searchHeight = await page
    .getByRole('searchbox')
    .evaluate((element) => element.getBoundingClientRect().height);
  const buttonHeight = await page
    .getByRole('button', { name: 'Search', exact: true })
    .evaluate((element) => element.getBoundingClientRect().height);
  expect(buttonHeight).toBeLessThanOrEqual(searchHeight + 4);
  await page.getByRole('searchbox').fill('target');
  await page.getByRole('button', { name: 'Search', exact: true }).click();
  await expect(page.getByText('Target User', { exact: true })).toBeVisible();
  expect(queries.at(-1)?.get('query')).toBe('target');
  expect(queries.at(-1)?.get('offset')).toBe('0');
  await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeDisabled();
  await page.getByRole('button', { name: 'Edit user', exact: true }).click();
  await page.getByLabel('Email', { exact: true }).fill('changed@example.com');
  await page.getByLabel('Display name', { exact: true }).fill('Changed Name');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect
    .poll(() => edited)
    .toEqual({ role: 'user', disabled: false, email: 'changed@example.com', name: 'Changed Name' });
});

test('deployed provider logos and CSRF-protected model refresh with retry', async ({ page }) => {
  await mockAdmin(page);
  const providers = ['commandcode', 'opencode-free'].map((name) => ({
    name,
    'base-url': 'https://example.com/v1',
    'api-key-entries': [{ 'api-key': 'mock-key' }],
    models: [{ name: 'model-one' }],
  }));
  const refreshed: string[] = [];
  await page.route('**/v0/management/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith('/refresh-models')) {
      refreshed.push(request.postDataJSON().name);
      expect(request.headers().authorization).toBeUndefined();
      expect(request.headers()['x-csrf-token']).toBe('csrf-test');
      await route.fulfill({ status: refreshed.length === 1 ? 500 : 200, json: {} });
    } else {
      await route.fulfill({
        json: path.endsWith('/config')
          ? { 'openai-compatibility': providers }
          : path.endsWith('/openai-compatibility')
            ? { 'openai-compatibility': providers }
            : path.endsWith('/auth-files')
              ? { files: [] }
              : {},
      });
    }
  });
  await page.goto('/#/ai-providers');
  await page.getByRole('button', { name: /OpenAI Compatible/ }).click();
  await expect(page.getByAltText('commandcode', { exact: true })).toBeVisible();
  await expect(page.getByAltText('opencode-free', { exact: true })).toBeVisible();
  const commandRow = page
    .getByRole('row')
    .filter({ has: page.getByAltText('commandcode', { exact: true }) });
  await commandRow.getByRole('button', { name: 'Refresh models', exact: true }).click();
  await commandRow.getByRole('button', { name: 'Retry refresh', exact: true }).click();
  await expect(commandRow.getByRole('button', { name: 'Refreshed', exact: true })).toBeVisible();
  const openRow = page
    .getByRole('row')
    .filter({ has: page.getByAltText('opencode-free', { exact: true }) });
  await openRow.getByRole('button', { name: 'Refresh models', exact: true }).click();
  await expect.poll(() => refreshed).toEqual(['commandcode', 'commandcode', 'opencode-free']);
  await page.screenshot({ path: 'test-results/provider-branding.png', fullPage: true });
});
