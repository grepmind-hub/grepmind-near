import { expect, test } from '@playwright/test';

test('Customer Hub filters registered accounts and opens their stored activity', async ({ page }) => {
  const id = '00000000-0000-0000-0000-000000000001';
  const orderId = '00000000-0000-0000-0000-000000000004';
  const at = '2026-11-27T10:00:00Z';
  const customer = { id, name: 'ଅଜୟ', phone: '+919999000111', email: 'fixture@example.test', status: 'active', language: 'or', created_at: at, updated_at: at };
  let searchedFor = '';
  let openReportsRequested = false;
  let openOrdersRequested = false;
  let dispatchAllowed = false;
  const activityQueries: Record<string, URLSearchParams> = {};
  await page.addInitScript(() => sessionStorage.setItem('admin_access_token', 'browser-fixture'));
  await page.route('**/api/v1/**', async (route) => {
    const { pathname, searchParams } = new URL(route.request().url());
    let data: unknown = [];
    const offset = Number(searchParams.get('offset') ?? 0);
    let hasMore = false;
    if (pathname.endsWith('/admin/stats')) data = { active_listings: 1, pending_verifications: 0 };
    if (pathname.endsWith('/admin/trends')) data = { series: [], categories: [] };
    if (pathname.endsWith('/admin/finance/capabilities')) data = { finance_read: true, finance_post: false };
    if (pathname.endsWith('/admin/search') && route.request().headers()['x-admin-search'] === customer.email) data = [
      { id, kind: 'customer', reference: '', label: customer.name, status: customer.status, created_at: at },
    ];
    if (pathname.endsWith('/admin/customer-hub')) {
      searchedFor = decodeURIComponent(route.request().headers()['x-admin-customer-search'] ?? '');
      const second = { ...customer, id: '00000000-0000-0000-0000-000000000002', name: 'Second Fixture' };
      data = searchedFor ? [customer] : [offset ? second : customer];
      hasMore = !searchedFor && offset === 0;
    }
    if (pathname.endsWith(`/customer-hub/${id}`)) data = {
      ...customer, active_orders: 1, open_service_requests: 1, open_reports: 1,
      latest_activity: { section: 'orders', at },
    };
    if (pathname.endsWith(`/${id}/orders`)) {
      activityQueries.orders = searchParams;
      openOrdersRequested ||= searchParams.get('filter') === 'open';
      data = [{ id: orderId, reference: 'GN-CUSTOMER', business: 'Fixture shop', total: 150, currency: 'INR',
        status: 'placed', payment_status: 'not_collected', fulfillment: 'delivery', created_at: at,
        items: [{ name: 'Rice', quantity: 1, unit_price: 150 }] }];
    }
    if (pathname.endsWith(`/orders/${orderId}`)) {
      data = pathname.includes('/payments/')
        ? { order: { id: orderId, reference_code: 'GN-CUSTOMER', status: 'placed', payment_status: 'not_collected', amount_minor: 15000, currency: 'INR' }, intent: null, attempts: [], refunds: [], reconciliation: [] }
        : { reference: 'GN-CUSTOMER', status: 'placed', events: [{ id: 'event', event_kind: 'history_snapshot', status: 'placed', created_at: at }] };
    }
    if (pathname.endsWith(`/orders/${orderId}/delivery`)) {
      if (!dispatchAllowed) {
        await route.fulfill({ status: 403, json: { error: { code: 'FORBIDDEN' } } });
        return;
      }
      data = {
        state: 'assigned', execution_state: 'returned',
        events: [{ id: 'delivery-event', event_type: 'return_received', to_state: 'returned', created_at: at }],
        exceptions: [{ id: 'exception', exception_type: 'customer_unreachable', state: 'open', created_at: at }],
        return_receipt: { received_at: at, inventory_disposition: 'restockable', finalized_at: at },
      };
    }
    if (pathname.endsWith(`/${id}/reports`)) {
      activityQueries.reports = searchParams;
      openReportsRequested ||= searchParams.get('filter') === 'open';
      data = [{ id: 'report', reason: 'Fixture issue', status: 'open', created_at: at }];
    }
    if (pathname.endsWith(`/${id}/saved-businesses`)) data = [{ id: 'business', business: 'Bookmarked shop', created_at: at }];
    if (pathname.endsWith(`/${id}/service-requests`)) {
      activityQueries.services = searchParams;
      data = [{ id: 'request', business: 'Fixture provider', service: 'Plumbing visit', created_at: at }];
    }
    if (pathname.endsWith(`/${id}/searches`)) data = [{ id: 'search', query: 'Plumber', locality: 'Kuanpal', created_at: at }];
    if (pathname.endsWith(`/${id}/notifications`)) {
      expect(route.request().method()).toBe('GET');
      data = [
        { id: 'order-notice', title: 'Order status updated', event_type: 'order.status', is_read: true, order_reference: 'GN-CUSTOMER', created_at: at },
        { id: 'service-notice', title: 'Service request updated', event_type: 'service_request.status_updated', is_read: false, service_request_id: 'request-id', created_at: at },
      ];
    }
    if (pathname.endsWith(`/${id}/addresses`)) data = [{ id: 'address', label: 'Home', city: 'Cuttack', postal_code: '754204', is_default: true, updated_at: at }];
    await route.fulfill({ json: { data, meta: { offset, limit: 25, has_more: hasMore } } });
  });

  await Promise.all([page.waitForResponse((response) => new URL(response.url()).pathname.endsWith('/admin/stats')), page.goto('/admin/dashboard')]);
  await page.getByRole('button', { name: 'Customer Hub' }).click();
  await expect(page.getByRole('table', { name: 'Registered customers' })).toBeVisible();
  await page.getByRole('navigation', { name: 'Registered customers pages' }).getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByRole('cell', { name: 'Second Fixture' })).toBeVisible();
  const input = page.getByRole('searchbox', { name: 'Search by name, phone, email or ID' });
  await input.fill('ଅଜୟ');
  await input.press('Enter');
  await expect(page.getByRole('cell', { name: 'ଅଜୟ' })).toBeVisible();
  expect(searchedFor).toBe('ଅଜୟ');
  await page.getByRole('button', { name: 'View customer' }).click();
  await expect(page.getByRole('cell', { name: 'GN-CUSTOMER' })).toBeVisible();
  await expect(page.getByText('Rice × 1', { exact: false })).toBeVisible();
  const filters = page.getByRole('form', { name: 'Activity filters' });
  await filters.getByLabel('Status').selectOption('placed');
  await filters.getByLabel('From (IST)').fill('2026-11-27');
  await filters.getByLabel('To (IST)').fill('2026-11-27');
  await filters.getByRole('button', { name: 'Apply filters' }).click();
  await expect.poll(() => activityQueries.orders?.get('status')).toBe('placed');
  expect(activityQueries.orders.get('from')).toBe('2026-11-27');
  expect(activityQueries.orders.get('to')).toBe('2026-11-27');
  expect(activityQueries.orders.get('offset')).toBe('0');
  await filters.getByRole('button', { name: 'Clear filters' }).click();
  await expect.poll(() => activityQueries.orders?.has('from')).toBe(false);
  await page.getByRole('button', { name: 'Saved businesses' }).click();
  await expect(page.getByRole('cell', { name: 'Bookmarked shop' })).toBeVisible();
  await expect(page.getByText(/Product-level saves are unavailable/)).toBeVisible();
  await page.getByRole('button', { name: 'Service requests', exact: true }).click();
  await expect(page.getByRole('cell', { name: 'Plumbing visit' })).toBeVisible();
  await filters.getByLabel('Status').selectOption('completed');
  await filters.getByLabel('To (IST)').fill('2026-11-28');
  await filters.getByRole('button', { name: 'Apply filters' }).click();
  await expect.poll(() => activityQueries.services?.get('status')).toBe('completed');
  expect(activityQueries.services.get('to')).toBe('2026-11-28');
  await page.getByRole('button', { name: 'Recorded searches' }).click();
  await expect(page.getByRole('cell', { name: 'Plumber' })).toBeVisible();
  await expect(page.getByText(/General search history is unavailable/)).toBeVisible();
  await page.getByRole('button', { name: 'Notification history', exact: true }).click();
  const notifications = page.getByRole('table', { name: 'Notification history' });
  await expect(notifications.getByRole('row').filter({ hasText: 'Order status updated' })).toContainText('Order GN-CUSTOMER');
  await expect(notifications.getByRole('cell', { name: 'Read', exact: true })).toBeVisible();
  await expect(notifications.getByRole('row').filter({ hasText: 'Service request updated' })).toContainText('Service request request-id');
  await expect(notifications.getByRole('cell', { name: 'Unread', exact: true })).toBeVisible();
  await expect(page.getByText('Push delivery is unverified.', { exact: false })).toBeVisible();
  await expect(filters).toHaveCount(0);
  await page.getByRole('button', { name: 'Saved address areas' }).click();
  await expect(page.getByRole('cell', { name: '754204' })).toBeVisible();
  await page.getByRole('button', { name: 'Back to customers' }).click();
  await expect(input).toHaveValue('ଅଜୟ');
  const globalSearch = page.getByRole('searchbox', { name: 'Find an Admin record' });
  await globalSearch.fill(customer.email);
  await globalSearch.press('Enter');
  await page.getByRole('region', { name: 'Search results' }).getByRole('button', { name: /Customer · ଅଜୟ/ }).click();
  const summary = page.getByRole('group', { name: 'Customer summary' });
  await expect(summary.getByText(/Latest recorded activity/)).toBeVisible();
  await summary.getByRole('button', { name: /Unresolved reports/ }).click();
  await expect(page.getByRole('cell', { name: 'Fixture issue' })).toBeVisible();
  expect(openReportsRequested).toBe(true);
  await filters.getByLabel('Status').selectOption('dismissed');
  await filters.getByLabel('From (IST)').fill('2026-11-27');
  await filters.getByRole('button', { name: 'Apply filters' }).click();
  await expect.poll(() => activityQueries.reports?.get('status')).toBe('dismissed');
  expect(activityQueries.reports.get('from')).toBe('2026-11-27');
  expect(activityQueries.reports.has('filter')).toBe(false);
  await summary.getByRole('button', { name: /Active orders/ }).click();
  await page.getByRole('button', { name: 'View order' }).click();
  expect(openOrdersRequested).toBe(true);
  const dialog = page.getByRole('dialog', { name: 'Order GN-CUSTOMER' });
  await expect(dialog.getByText(/recorded snapshot/)).toBeVisible();
  await expect(dialog.getByText('Delivery operator access is required.')).toBeVisible();
  await dialog.getByRole('button', { name: 'Close order details' }).click();
  dispatchAllowed = true;
  await page.getByRole('button', { name: 'View order' }).click();
  await expect(dialog.getByText(/customer unreachable/)).toBeVisible();
  await expect(dialog.getByText(/restockable/)).toBeVisible();
  await dialog.getByRole('button', { name: 'Open payment and refund tracking' }).click();
  await expect(page.getByRole('region', { name: 'Order payment summary' })).toBeVisible();
  await page.getByRole('button', { name: 'Back to customer profile' }).click();
  await expect(summary).toBeVisible();
});
