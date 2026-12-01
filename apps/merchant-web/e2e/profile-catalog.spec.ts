import { expect, test } from '@playwright/test';

test('updates the selected store profile and submits grocery pack prices', async ({ page }) => {
  const businessId = 'fixture-store';
  const business = {
    id: businessId, name: 'Fixture Grocery', status: 'approved', verification_status: 'verified',
    description: 'Fixture description', category_slug: 'grocery', locality: 'Chhatia', city: 'Jajpur',
    address_text: 'Market Lane', phone_e164: '+919900000001', accepts_requests: true,
    can_edit_profile: true,
  };
  const products: unknown[] = [];
  await page.addInitScript(() => {
    localStorage.setItem('grepmind_merchant_token', 'fixture-browser-token');
    localStorage.setItem('grepmind_merchant_web_session', JSON.stringify({
      userId: 'fixture-owner', name: 'Fixture Owner', phone: '+919900000001', role: 'merchant',
    }));
  });
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url());
    const endpoint = url.pathname.replace('/api/v1', '');
    let data: unknown = [];
    if (endpoint === '/events') return route.abort();
    if (endpoint === '/merchant/businesses') data = [business];
    if (endpoint === '/merchant/profile') {
      expect(url.searchParams.get('business_id')).toBe(businessId);
      if (route.request().method() === 'PATCH') {
        const change = route.request().postDataJSON();
        expect(change.name).toBe('Market Grocery');
        Object.assign(business, change);
      }
      data = business;
    }
    if (endpoint === '/merchant/coverage') data = { accepts_requests: true, service_radius_m: 5000 };
    if (endpoint === '/merchant/requests') data = { requests: [] };
    if (endpoint.endsWith('/members')) data = { members: [] };
    if (endpoint === '/merchant/products') {
      if (route.request().method() === 'POST') {
        expect(url.searchParams.get('business_id')).toBe(businessId);
        const change = route.request().postDataJSON();
        expect(change.unit_label).toBeUndefined();
        expect(change).toMatchObject({
          name: 'Basmati Rice', price: 115.5, inventory_mode: 'finite', available_quantity: 5,
          is_published: false, packs: [{ unit_label: '1 kg', price: 115.5, mrp: 130 }],
        });
        products.push({ ...change, id: 'rice', business_id: businessId, product_code: 'AM-2000-1' });
      }
      data = products;
    }
    return route.fulfill({ json: { data } });
  });
  await page.goto('');
  await page.getByRole('button', { name: 'Store Profile' }).click();
  await page.getByLabel('Store name').fill('Market Grocery');
  await page.getByRole('button', { name: 'Save store profile' }).click();
  await expect(page.getByRole('status').filter({ hasText: 'Store profile saved.' })).toBeVisible();
  await page.getByRole('button', { name: 'Catalog & Inventory' }).click();
  await page.getByRole('button', { name: 'Add Product', exact: true }).click();
  await page.getByPlaceholder('e.g. Havells 12W LED Recessed Panel Light').fill('Basmati Rice');
  await page.getByPlaceholder('250').fill('115.50');
  await page.getByLabel('Track stock quantity').check();
  await page.getByLabel('Available quantity').fill('5');
  await page.getByLabel('Published', { exact: true }).uncheck();
  await page.getByRole('button', { name: 'Add a pack size' }).click();
  await page.getByLabel('Pack size', { exact: true }).fill('1 kg');
  await page.getByLabel('Pack price (₹)').fill('115.50');
  await page.getByLabel('Pack MRP (₹)').fill('130');
  const savingProduct = page.waitForResponse(response =>
    new URL(response.url()).pathname === '/api/v1/merchant/products' && response.request().method() === 'POST');
  await page.getByRole('button', { name: 'Save product', exact: true }).click();
  expect((await savingProduct).status()).toBe(200);
  expect(products).toHaveLength(1);
  await expect(page.getByText('Basmati Rice', { exact: true })).toBeVisible();
});
