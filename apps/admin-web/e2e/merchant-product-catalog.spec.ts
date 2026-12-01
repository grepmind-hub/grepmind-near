import { expect, test } from '@playwright/test';

test('edits the selected merchant catalog and reloads when the product has changed', async ({ page }) => {
  const business = {
    id: 'merchant-1', name: 'Kuanpal Test Merchant', merchant_code: 'AM-1000',
    category_slug: 'grocery', status: 'approved', verification_status: 'verified',
    address_text: 'Test Lane', city: 'Cuttack', created_at: '2026-11-27T10:00:00Z',
    has_storefront_photo: false, hours: [], latitude: null, longitude: null,
  };
  let product = {
    id: 'product-1', product_code: 'AM-1000-1', name: 'Rice', description: '1 kg', price: 120, currency: 'INR',
    stock_status: 'in_stock', inventory_mode: 'finite', available_quantity: 3,
    is_published: true, updated_at: '2026-11-27T10:00:00.123456Z',
  };
  const creationKeys: (string | undefined)[] = [];
  let imageUploads = 0;
  const imageUrl = '/api/v1/merchant-product-images/merchant-1/20261129_0000000000000001.png';
  let createdProduct: typeof product | undefined;
  const writes: unknown[] = [];
  await page.addInitScript(() => sessionStorage.setItem('admin_access_token', 'browser-fixture'));
  await page.route('**/api/v1/**', async (route) => {
    const { pathname } = new URL(route.request().url());
    let data: unknown = [];
    let meta = {};
    if (pathname.endsWith('/stats')) data = { active_listings: 1 };
    if (pathname.endsWith('/trends')) data = { series: [], categories: [] };
    if (pathname.endsWith('/capabilities')) data = { finance_read: false, finance_post: false };
    if (pathname.endsWith('/audit-logs') && writes.length) data = [{
      id: 'audit-1', action: 'merchant_catalog.product_updated', target_type: 'product',
      target_id: product.id, actor_phone: '+919999000100', created_at: product.updated_at,
      reason: JSON.stringify({ before: { price: 120, is_published: true }, after: { price: 135.25, is_published: false } }),
    }];
    if (pathname.endsWith('/businesses')) data = [business];
    if (pathname.endsWith(`/businesses/${business.id}`)) data = business;
    if (pathname.endsWith(`/businesses/${business.id}/product-image`)) {
      expect(route.request().method()).toBe('POST');
      expect(route.request().postDataBuffer()?.toString()).toContain('filename="test-product.png"');
      imageUploads++;
      await route.fulfill({ status: 201, json: { data: { url: imageUrl } } });
      return;
    }
    if (pathname.endsWith(`/businesses/${business.id}/products`)) {
      if (route.request().method() === 'POST') {
        const change = route.request().postDataJSON();
        expect(change).toEqual({
          name: 'New rice', description: '500 g', price: 75, inventory_mode: 'finite',
          available_quantity: 4, is_published: false, image_url: imageUrl,
        });
        creationKeys.push(route.request().headers()['idempotency-key']);
        createdProduct = { ...product, ...change, id: 'product-new', stock_status: 'in_stock' };
        if (creationKeys.length === 1) {
          await route.abort('connectionreset');
          return;
        }
        await route.fulfill({ json: { data: createdProduct } });
        return;
      }
      data = createdProduct ? [createdProduct, product] : [product];
      meta = { limit: 50, has_more: false };
    }
    if (pathname.endsWith(`/businesses/${business.id}/products/${product.id}`)) {
      expect(route.request().method()).toBe('PATCH');
      const change = route.request().postDataJSON();
      writes.push(change);
      if (writes.length === 2) {
        product = { ...product, name: 'Merchant-edited rice', updated_at: '2026-11-27T10:02:00Z' };
        await route.fulfill({ status: 409, json: { error: { code: 'PRODUCT_CHANGED' } } });
        return;
      }
      product = { ...product, ...change, stock_status: 'out_of_stock', updated_at: '2026-11-27T10:01:00Z' };
      data = product;
    }
    await route.fulfill({ json: { data, meta } });
  });

  await page.goto('/admin/dashboard');
  await page.getByRole('button', { name: 'Merchant Registry' }).click();
  await page.getByRole('button', { name: 'View details' }).click();
  const drawer = page.getByRole('dialog');
  await drawer.getByRole('button', { name: 'Product Catalog' }).click();
  await drawer.getByRole('button', { name: 'Edit Rice' }).click();
  await expect(drawer.getByText('Product code · AM-1000-1')).toBeVisible();
  await drawer.getByLabel('Price (INR)').fill('135.25');
  await drawer.getByLabel('Available quantity').fill('0');
  await drawer.getByLabel('Published in customer catalog').uncheck();
  await drawer.getByRole('button', { name: 'Save changes' }).click();
  await expect(drawer.getByRole('status')).toHaveText('Saved Rice.');
  expect(writes[0]).toEqual({
    updated_at: '2026-11-27T10:00:00.123456Z', price: 135.25, available_quantity: 0, is_published: false,
  });
  await expect(drawer.getByRole('cell', { name: 'Hidden' })).toBeVisible();
  await expect(drawer.getByRole('cell', { name: 'Out of stock · 0' })).toBeVisible();

  await drawer.getByRole('button', { name: 'Edit Rice' }).click();
  await drawer.getByLabel('Product name').fill('Stale product name');
  await drawer.getByRole('button', { name: 'Save changes' }).click();
  await expect(drawer.getByRole('alert')).toContainText('changed while you were editing');
  await drawer.getByRole('button', { name: 'Reload catalog' }).click();
  await expect(drawer.getByRole('rowheader', { name: 'Merchant-edited rice' })).toBeVisible();
  await drawer.getByRole('button', { name: 'Add product' }).click();
  const createForm = drawer.getByRole('form', { name: 'Add product' });
  await createForm.getByLabel('Product name').fill('New rice');
  await createForm.getByLabel('Description').fill('500 g');
  await createForm.getByLabel('Price (INR)').fill('75');
  await createForm.getByLabel('Product image').setInputFiles({
    name: 'test-product.png', mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jH1sAAAAASUVORK5CYII=', 'base64'),
  });
  await expect(createForm.getByRole('img', { name: 'Selected product image' })).toBeVisible();
  await createForm.getByLabel('Inventory tracking').selectOption('finite');
  await createForm.getByRole('spinbutton', { name: 'Available quantity' }).fill('4');
  await expect(createForm.getByLabel('Published in customer catalog')).not.toBeChecked();
  await createForm.getByRole('button', { name: 'Create product' }).click();
  await expect(createForm.getByRole('alert')).toContainText('could not be confirmed');
  await createForm.getByRole('button', { name: 'Retry creation' }).click();
  await expect(drawer.getByText('Added New rice.')).toBeVisible();
  await expect(drawer.getByRole('row', { name: /New rice/ })).toContainText('Hidden');
  expect(creationKeys[0]).toMatch(/^[0-9a-f-]{36}$/);
  expect(creationKeys[1]).toBe(creationKeys[0]);
  expect(imageUploads).toBe(1);
  await drawer.getByRole('button', { name: 'Close application' }).click();
  await page.getByRole('button', { name: 'Audit Trail' }).click();
  await expect(page.getByText('Price 120 → 135.25')).toBeVisible();
  await expect(page.getByText('Customer visibility Published → Hidden')).toBeVisible();
});
