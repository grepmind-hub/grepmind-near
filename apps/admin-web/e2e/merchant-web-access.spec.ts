import { expect, test } from '@playwright/test';

test('manages Merchant Web access and shows the temporary password only after issuance', async ({ page }) => {
  const business = {
    id: 'merchant-1', name: 'Test Merchant', category_slug: 'grocery', status: 'approved',
    verification_status: 'verified', city: 'Cuttack', address_text: 'Fixture Lane',
    created_at: '2026-11-27T10:00:00Z', has_storefront_photo: false, hours: [],
    latitude: null, longitude: null,
  };
  const member = { user_id: 'owner-1', name: 'Fixture Owner', role: 'owner', username: '', status: 'unissued' };
  const temporaryPassword = 'isolated-browser-test-password';
  await page.addInitScript(() => sessionStorage.setItem('admin_access_token', 'browser-fixture'));
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname;
    let data: unknown = [];
    if (path.endsWith('/stats')) data = { active_listings: 1 };
    if (path.endsWith('/trends')) data = { series: [], categories: [] };
    if (path.endsWith('/capabilities')) data = { finance_read: false, finance_post: false };
    if (path.endsWith('/businesses')) data = [business];
    if (path.endsWith('/businesses/merchant-1')) data = business;
    if (path.endsWith('/businesses/merchant-1/web-access')) data = [member];
    if (path.endsWith('/businesses/merchant-1/web-access/owner-1')) {
      if (route.request().method() === 'DELETE') {
        member.status = 'revoked';
        data = { status: 'revoked' };
      } else {
        expect(route.request().method()).toBe('POST');
        member.username = 'merchant-browser-fixture';
        member.status = 'temporary';
        data = { username: member.username, temporary_password: temporaryPassword, expires_at: '2030-01-01T10:00:00Z' };
      }
    }
    await route.fulfill({ json: { data } });
  });
  await page.goto('/admin/dashboard');
  await page.getByRole('button', { name: 'Merchant Registry' }).click();
  await page.getByRole('button', { name: 'View details' }).click();
  await page.getByRole('button', { name: 'Merchant Web Access' }).click();
  await page.getByRole('button', { name: 'Issue credentials' }).click();
  await expect(page.getByText(temporaryPassword, { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Hide credentials' }).click();
  await expect(page.getByText(temporaryPassword, { exact: true })).toHaveCount(0);
  page.once('dialog', dialog => dialog.accept());
  await page.getByRole('button', { name: 'Revoke access' }).click();
  await expect(page.getByText('owner · revoked')).toBeVisible();
});
