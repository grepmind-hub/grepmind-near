import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';

test('exports filtered operations data and jumps to Admin records', async ({ page }) => {
  const createdAt = '2026-11-27T10:00:00Z';
  const store = {
    id: 'fixture-store', name: '=Fixture Store', merchant_code: 'AM-1000', category_slug: 'grocery',
    status: 'pending', verification_status: 'pending', address_text: 'Fixture Lane', city: 'Cuttack',
    created_at: createdAt, has_storefront_photo: false, hours: [], latitude: null, longitude: null,
  };
  const rider = {
    id: 'fixture-rider', rider_code: 'AR-1000', display_name: 'Online Fixture Rider', phone_e164: '+919999000101',
    vehicle_type: 'two_wheeler', status: 'approved', is_online: true, last_heartbeat_at: createdAt,
    localities: [], documents: ['Aadhaar Card', 'Driving Licence', 'Rider Photo'].map((label, index) => ({
      id: `fixture-file-${index}`, code: `file_${index}`, label, content_type: 'image/png', review_status: 'pending',
    })),
  };
  const executive = {
    id: 'fixture-executive', executive_code: 'AFE-1000', display_name: 'Fixture Executive', is_active: true,
    merchants_pending: 2, merchants_approved: 4, riders_pending: 1, riders_approved: 3,
  };
  const order = { kind: 'order', id: 'fixture-order', reference: 'GN-C9F246DA', label: store.name, status: 'placed', created_at: createdAt };
  const receivedSearches: string[] = [];
  let onlineRequest = false;
  let filteredReport = false;
  await page.addInitScript(() => {
    sessionStorage.setItem('admin_access_token', 'browser-fixture');
    window.print = () => { document.body.dataset.printRequested = 'true'; };
  });
  await page.route('**/api/v1/**', async (route) => {
    const { pathname, searchParams } = new URL(route.request().url());
    let data: unknown = [];
    if (pathname.endsWith('/stats')) data = { active_listings: 0, pending_verifications: 1 };
    if (pathname.endsWith('/trends')) data = { series: [], categories: [] };
    if (pathname.endsWith('/capabilities')) data = { finance_read: false, finance_post: false };
    if (pathname.endsWith('/businesses')) data = [store, { ...store, id: 'other-store', merchant_code: 'AM-1001', name: 'Other Store' }];
    if (pathname.endsWith(`/businesses/${store.id}`)) data = store;
    if (pathname.endsWith('/field-executives/performance')) {
      filteredReport ||= searchParams.get('from') === '2026-11-27' && searchParams.get('to') === '2026-11-27';
      data = [executive, { ...executive, id: 'other-executive', executive_code: 'AFE-1001', display_name: 'Other Executive' }];
    }
    if (pathname.endsWith('/rider-applications')) {
      onlineRequest ||= searchParams.get('online') === 'true';
      data = onlineRequest ? [rider] : [];
    }
    if (pathname.endsWith(`/rider-applications/${rider.id}`)) data = rider;
    if (pathname.includes('/rider-documents/') && pathname.endsWith('/content')) {
      await route.fulfill({ contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jH1sAAAAASUVORK5CYII=', 'base64') });
      return;
    }
    if (pathname.endsWith('/delivery-operations/alerts')) data = [
      { id: 'lease-alert', alert_type: 'availability_lease_expiring', severity: 'high', reference_code: rider.rider_code, partner: rider.display_name, occurred_at: createdAt, recommended_action: 'Check rider availability' },
      { id: 'stalled-alert', alert_type: 'delivery_stalled', severity: 'high', reference_code: order.reference, partner: store.name, locality: 'Fixture', district: 'Cuttack', age_seconds: 1860, condition_state: 'en_route' },
    ];
    if (pathname.endsWith('/admin/search')) {
      const term = route.request().headers()['x-admin-search'];
      receivedSearches.push(term);
      const base = { created_at: createdAt, status: 'pending' };
      const records = {
        'AM-1000': { ...base, kind: 'merchant', id: store.id, reference: store.merchant_code, label: store.name },
        'AR-1000': { ...base, kind: 'rider', id: rider.id, reference: rider.rider_code, label: rider.display_name },
        'AFE-1000': { ...base, kind: 'executive', id: executive.id, reference: executive.executive_code, label: executive.display_name },
        'GN-C9F246DA': order,
        '+919999000102': order,
      };
      data = term in records ? [records[term as keyof typeof records]] : [];
    }
    await route.fulfill({ json: { data } });
  });

  const search = async (term: string, result: RegExp) => {
    const input = page.getByRole('searchbox', { name: 'Find an Admin record' });
    await input.fill(term);
    await input.press('Enter');
    await page.getByRole('region', { name: 'Search results' }).getByRole('button', { name: result }).click();
  };
  const downloadCsv = async () => {
    const event = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Export CSV' }).click();
    const download = await event;
    return readFile(await download.path(), 'utf8');
  };

  await Promise.all([page.waitForResponse((response) => new URL(response.url()).pathname.endsWith('/admin/stats')), page.goto('/admin/dashboard')]);
  await search('AFE-1000', /AFE-1000/);
  await expect(page.getByRole('heading', { name: 'Field Executive performance' })).toBeVisible();
  await page.getByLabel('From date').fill('2026-11-27');
  await page.getByLabel('To date').fill('2026-11-27');
  await page.getByRole('button', { name: 'Apply dates' }).click();
  await expect(page.getByRole('cell', { name: 'AFE-1000' })).toBeVisible();
  expect(filteredReport).toBe(true);
  const reportCsv = await downloadCsv();
  expect(reportCsv).toContain('"2","4","1","3","2026-11-27","2026-11-27","Unavailable"');
  expect(reportCsv).not.toContain('AFE-1001');
  await page.getByRole('button', { name: 'Print / Save PDF' }).click();
  await expect(page.locator('body')).toHaveAttribute('data-print-requested', 'true');
  await page.emulateMedia({ media: 'print' });
  await expect(page.getByRole('cell', { name: 'AFE-1000' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Merchant Registry' })).toBeHidden();
  expect((await page.pdf({ format: 'A4' })).subarray(0, 5).toString()).toBe('%PDF-');
  await page.emulateMedia({ media: 'screen' });

  await search('AM-1000', /AM-1000/);
  const merchantDialog = page.getByRole('dialog', { name: 'Merchant application' });
  await expect(merchantDialog.getByText('AM-1000')).toBeVisible();
  await merchantDialog.getByRole('button', { name: 'Close application' }).click();
  await page.getByPlaceholder(/Search by AM-1000/).fill('AM-1000');
  const merchantCsv = await downloadCsv();
  expect(merchantCsv).toContain('"AM-1000","\'=Fixture Store"');
  expect(merchantCsv).not.toContain('AM-1001');

  await search('AR-1000', /AR-1000/);
  const riderDialog = page.getByRole('dialog', { name: 'Rider application review' });
  await expect(riderDialog.getByRole('img', { name: 'Driving Licence' })).toBeVisible();
  await expect(riderDialog.getByRole('img', { name: 'Rider Photo' })).toBeVisible();
  const aadhaar = riderDialog.getByRole('img', { name: 'Aadhaar Card' });
  await expect.poll(() => aadhaar.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  const controls = riderDialog.getByRole('group', { name: 'Aadhaar Card preview controls' });
  await controls.getByRole('button', { name: 'Zoom in' }).click();
  await controls.getByRole('button', { name: 'Rotate' }).click();
  await expect(aadhaar).toHaveCSS('rotate', '90deg');
  await riderDialog.getByRole('button', { name: 'Close review' }).click();
  await page.getByRole('button', { name: 'Online Now' }).click();
  await expect(page.getByText('Last heartbeat')).toBeVisible();
  expect(onlineRequest).toBe(true);
  expect(await downloadCsv()).toContain('"AR-1000","Online Fixture Rider"');

  await page.getByRole('button', { name: 'Delivery Dispatch' }).click();
  await expect(page.getByText('Rider availability lease expiring')).toBeVisible();
  await expect(page.getByText(/delivery stalled/i)).toBeVisible();
  await search('GN-C9F246DA', /GN-C9F246DA/);
  const orderDialog = page.getByRole('dialog', { name: 'Order GN-C9F246DA' });
  await expect(orderDialog.getByText('placed', { exact: true })).toBeVisible();
  await expect(orderDialog.getByRole('button', { name: 'Open payment tracking' })).toHaveCount(0);
  await orderDialog.getByRole('button', { name: 'Close order' }).click();
  await search('+919999000102', /GN-C9F246DA/);
  await expect(orderDialog).toBeVisible();
  expect(receivedSearches).toEqual(['AFE-1000', 'AM-1000', 'AR-1000', 'GN-C9F246DA', '+919999000102']);
  await orderDialog.getByRole('button', { name: 'Close order' }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: 'Open global search' }).click();
  await search('GN-C9F246DA', /GN-C9F246DA/);
  await expect(orderDialog).toBeVisible();
});
