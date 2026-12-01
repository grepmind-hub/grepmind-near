import { expect, test } from '@playwright/test';

test('labels a food product and replaces the storefront photo from the merchant drawer', async ({ page }) => {
  const image = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jYVQAAAAASUVORK5CYII=', 'base64');
  const business = {
    id: 'merchant-1', name: 'Chhatia QA Kitchen', category_slug: 'restaurant',
    status: 'approved', verification_status: 'verified', address_text: 'Test Lane',
    city: 'Jajpur', locality: 'Chhatia', created_at: '2026-11-27T10:00:00Z',
    has_storefront_photo: false, hours: [], latitude: null, longitude: null,
  };
  let product = {
    id: 'item-1', name: 'Veg Thali', description: 'Local meal', price: 120, currency: 'INR',
    stock_status: 'in_stock', inventory_mode: 'untracked', available_quantity: null,
    is_published: true, updated_at: '2026-11-27T10:00:00Z', dietary_type: '',
  };
  await page.addInitScript(() => sessionStorage.setItem('admin_access_token', 'browser-fixture'));
  await page.route('**/api/v1/**', async (route) => {
    const { pathname } = new URL(route.request().url());
    let data: unknown = [];
    if (pathname.endsWith('/stats')) data = { active_listings: 1 };
    if (pathname.endsWith('/trends')) data = { series: [], categories: [] };
    if (pathname.endsWith('/businesses')) data = [business];
    if (pathname.endsWith('/businesses/merchant-1')) data = business;
    if (pathname.endsWith('/storefront')) {
      if (route.request().method() === 'POST') {
        expect(route.request().postDataBuffer()?.toString()).toContain('filename="store.png"');
        business.has_storefront_photo = true;
        await route.fulfill({ status: 201, json: { data: {} } });
      } else {
        await route.fulfill({ contentType: 'image/png', body: image });
      }
      return;
    }
    if (pathname.endsWith('/businesses/merchant-1/products')) data = [product];
    if (pathname.endsWith('/businesses/merchant-1/products/item-1')) {
      expect(route.request().postDataJSON()).toMatchObject({ dietary_type: 'veg', updated_at: product.updated_at });
      product = { ...product, dietary_type: 'veg' };
      data = product;
    }
    await route.fulfill({ json: { data, meta: { has_more: false } } });
  });
  await page.goto('/admin/dashboard');
  await page.getByRole('button', { name: 'Merchant Registry' }).click();
  await page.getByRole('button', { name: 'View details' }).click();
  const drawer = page.getByRole('dialog');
  await drawer.getByLabel('Upload storefront photo').setInputFiles({ name: 'store.png', mimeType: 'image/png', buffer: image });
  await drawer.getByRole('button', { name: 'Save storefront photo' }).click();
  await expect(drawer.getByText('Storefront photo saved.')).toBeVisible();
  await expect(drawer.getByRole('button', { name: 'Replace storefront photo' })).toBeVisible();
  await drawer.getByRole('button', { name: 'Product Catalog' }).click();
  await drawer.getByRole('button', { name: 'Edit Veg Thali' }).click();
  await drawer.getByLabel('Dietary type', { exact: true }).selectOption('veg');
  await drawer.getByRole('button', { name: 'Save changes' }).click();
  await expect(drawer.getByRole('rowheader', { name: /Veg Thali.*Vegetarian/ })).toBeVisible();
});
