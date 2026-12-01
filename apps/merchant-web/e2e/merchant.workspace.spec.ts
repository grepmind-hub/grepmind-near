import { test, expect } from '@playwright/test';

test.describe('Merchant Portal entry and authentication', () => {
  test('renders Merchant Web password sign-in', async ({ page }) => {
    await page.goto('');

    await expect(page.getByRole('heading', { name: 'Sign in to Merchant Web' })).toBeVisible();
    await expect(page.getByRole('img', { name: 'Abashyaka' })).toBeVisible();
    await expect(page.locator('link[rel="icon"]')).toHaveAttribute('href', '/merchant/abashyaka_logo.png');
    await expect(page.getByLabel('Username', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Password', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
  });

  test('does not expose the merchant workspace without a valid session', async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.removeItem('grepmind_merchant_session');
      localStorage.removeItem('grepmind_merchant_token');
      localStorage.removeItem('grepmind_merchant_refresh_token');
    });
    await page.goto('');

    await expect(page.getByRole('heading', { name: 'Sign in to Merchant Web' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Workspace overview' })).toHaveCount(0);
  });

  test('requires a new password before using a temporary credential', async ({ page }) => {
    const username = 'hotel-chandan-am-1001';
    const password = 'isolated browser mock temporary password';
    const newPassword = 'Local123';
    let submissions = 0;
    await page.route('**/api/v1/auth/merchant-web/login', async route => {
      const data = route.request().postDataJSON();
      expect(data.username).toBe(username);
      expect(data.password).toBe(password);
      submissions++;
      if (submissions === 1) {
        expect(data.new_password).toBeUndefined();
        await route.fulfill({ json: { data: { password_change_required: true } } });
        return;
      }
      expect(data.new_password).toBe(newPassword);
      await route.fulfill({ json: { data: {
        access_token: 'fixture-access-token', refresh_token: 'fixture-refresh-token',
        user: { id: 'fixture-owner', display_name: 'Fixture Owner', phone_e164: '+919900000001' },
      } } });
    });
    await page.route('**/api/v1/merchant/businesses', route => route.fulfill({ json: { data: [] } }));
    await page.goto('');
    await page.getByLabel('Username', { exact: true }).fill(username);
    await page.getByLabel('Password', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Set your password' })).toBeVisible();
    expect(await page.evaluate(() => localStorage.getItem('grepmind_merchant_token'))).toBeNull();
    await page.getByLabel('New password', { exact: true }).fill(newPassword);
    await page.getByLabel('Confirm new password', { exact: true }).fill(newPassword);
    await page.getByRole('button', { name: 'Save password and sign in' }).click();
    await expect.poll(() => page.evaluate(() => localStorage.getItem('grepmind_merchant_token'))).toBe('fixture-access-token');
    expect(submissions).toBe(2);
  });

  test('API proxy requires authentication for the merchant business directory', async ({ page }) => {
    await page.goto('');
    const status = await page.evaluate(async () => {
      const response = await fetch('/api/v1/merchant/businesses');
      return response.status;
    });
    expect(status).toBe(401);
  });
});
