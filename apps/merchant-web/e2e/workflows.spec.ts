import { expect, test } from '@playwright/test';

test('submits an ownership claim, updates custom categories, and reschedules to an open slot', async ({ page }) => {
  const storeId = 'test-store';
  const store = {
    id: storeId, name: 'Fixture Store', city: 'Jajpur', locality: 'Chhatia',
    category_slug: 'restaurant', status: 'approved', can_edit_profile: true,
  };
  let submittedClaim = false;
  let requestStatus = 'accepted';
  let categories: { id: string; name: string }[] = [];
  let exceptions: { opens_at: string; closes_at: string; is_closed: boolean }[] = [];
  await page.addInitScript(() => {
    localStorage.setItem('grepmind_merchant_token', 'fixture-browser-token');
    localStorage.setItem('grepmind_merchant_web_session', JSON.stringify({
      userId: 'owner', name: 'Fixture Owner', phone: '+919900000001', role: 'owner',
    }));
  });
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url());
    const path = url.pathname.replace('/api/v1', '');
    const method = route.request().method();
    let data: unknown = [];
    if (path === '/events') return route.abort();
    if (path === '/merchant/businesses') data = [store];
    if (path === '/merchant/profile') data = store;
    if (path === '/merchant/coverage') data = { accepts_requests: true };
    if (path.endsWith('/members')) data = { members: [] };
    if (path === '/merchant/requests') data = { requests: [{
      id: 'booking', customer_name: 'Fixture Customer', service_name: 'Consultation',
      status: requestStatus, slot_id: 'old-slot', created_at: '2026-10-01T08:00:00Z',
    }] };
    if (path === '/merchant/business-claims') data = submittedClaim
      ? [{ id: 'claim', business_name: 'Fixture Branch', status: 'pending', created_at: '2026-10-01T08:00:00Z' }] : [];
    if (path === '/merchant/claimable-businesses') data = [{ id: 'branch', name: 'Fixture Branch', city: 'Jajpur', category: 'Food' }];
    if (path === '/merchant/businesses/branch/claim') {
      expect(route.request().postDataJSON().message).toBe('I operate this branch.');
      submittedClaim = true;
    }
    if (path === '/merchant/catalog-categories') {
      if (method === 'POST') categories = [{ id: 'category', name: route.request().postDataJSON().name }];
      data = categories;
    }
    if (path === '/merchant/catalog-categories/category' && method === 'PATCH') {
      categories = [{ id: 'category', name: route.request().postDataJSON().name }];
    }
    if (path.endsWith('/availability')) data = {
      time_zone: 'Asia/Kolkata', exceptions,
      slots: [
        { id: 'old-slot', starts_at: '2030-01-02T04:00:00Z', local_starts_at: '09:30', local_ends_at: '10:00', remaining_capacity: 1, status: 'open' },
        { id: 'new-slot', starts_at: '2030-01-02T05:00:00Z', local_starts_at: '10:30', local_ends_at: '11:00', remaining_capacity: 1, status: 'open' },
      ],
    };
    if (path.endsWith('/availability-exceptions')) {
      expect(method).toBe('PUT');
      const change = route.request().postDataJSON();
      expect(change).toMatchObject({ opens_at: '09:00', closes_at: '17:00', is_closed: false });
      exceptions = [change];
    }
    if (path.endsWith('/reschedule')) {
      expect(route.request().postDataJSON().slot_id).toBe('new-slot');
      requestStatus = 'rescheduled';
    }
    await route.fulfill({ json: { data } });
  });
  await page.goto('');
  await page.getByRole('button', { name: 'Stores & Claims' }).click();
  await page.getByLabel('Find an existing listing').fill('Fixture Branch');
  await page.getByRole('button', { name: 'Search listings' }).click();
  await page.getByRole('button', { name: 'Claim listing', exact: true }).click();
  await page.getByLabel('How are you connected to this business?').fill('I operate this branch.');
  await page.getByRole('button', { name: 'Submit claim' }).click();
  await expect(page.getByText(/Fixture Branch · pending/)).toBeVisible();

  await page.getByRole('button', { name: 'Catalog & Inventory' }).click();
  await page.getByLabel('Category name').fill('Lunch');
  await page.getByRole('button', { name: 'Add category' }).click();
  await expect(page.getByText('Lunch', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Rename' }).click();
  await page.getByLabel('Category name').fill('Lunch Specials');
  await page.getByRole('button', { name: 'Save category' }).click();
  await expect(page.getByText('Lunch Specials', { exact: true })).toBeVisible();

  await page.getByRole('button', { name: 'Service Requests' }).click();
  await page.getByRole('button', { name: 'Reschedule appointment' }).click();
  const slots = page.getByLabel('Replacement slot');
  await expect(slots.locator('option[value="old-slot"]')).toHaveCount(0);
  await slots.selectOption('new-slot');
  await page.getByRole('button', { name: 'Send replacement time' }).click();
  await expect(page.getByText('Replacement time sent to the customer.')).toBeVisible();

  await page.getByRole('button', { name: 'Hours & Coverage' }).click();
  await page.getByLabel('Schedule for this date').selectOption('custom');
  await page.getByLabel('Opens', { exact: true }).fill('09:00');
  await page.getByLabel('Closes', { exact: true }).fill('17:00');
  await page.getByRole('button', { name: 'Save date-specific hours' }).click();
  await expect(page.getByText(/Special hours 09:00–17:00/)).toBeVisible();
});
