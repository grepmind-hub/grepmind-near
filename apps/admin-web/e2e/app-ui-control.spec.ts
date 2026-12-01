import { expect, test } from '@playwright/test';

test('uploads, previews, saves and publishes a scheduled Home slide', async ({ page }) => {
  const area = 'be679d46-5f35-4d9b-b660-19846f508cc5';
  const image = '/api/v1/home-banner-images/20261129_0123456789abcdef.png';
  const onePixel = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jYVQAAAAASUVORK5CYII=';
  const sections = ['slides', 'doctors', 'offers', 'new', 'open', 'services'].map((key) => ({ key, visible: true, limit: 10, hide_empty: false }));
  const draft = { sections, categories: [{ key: 'grocery', label: '' }], slides: [], autoplay_seconds: 0 };
  let revision = 0;
  const actions: string[] = [];
  await page.addInitScript(() => sessionStorage.setItem('admin_access_token', 'browser-fixture'));
  await page.route('**/api/v1/**', async (route) => {
    const { pathname } = new URL(route.request().url());
    let data: unknown = [];
    if (pathname.endsWith('/stats')) data = { active_listings: 1 };
    if (pathname.endsWith('/trends')) data = { series: [], categories: [] };
    if (pathname.endsWith('/service-locations')) data = [{
      id: area, name: 'Kuanpal', district_name: 'Cuttack', is_active: true, merchant_discovery_enabled: true,
    }];
    if (pathname.endsWith('/app-ui/home')) {
      if (route.request().method() === 'PUT') {
        const update = route.request().postDataJSON();
        expect(update.revision).toBe(revision);
        expect(update.config.slides).toMatchObject([{
          image_url: image, alt: 'Weekend groceries', size: 'compact', target_kind: 'category',
          target_id: 'grocery', locality_ids: [area], ends_at: '2099-12-31T12:30:00+05:30', sponsored: true,
        }]);
        actions.push(update.action);
        data = { revision: ++revision, draft: update.config, published: update.action === 'publish' ? update.config : null };
      } else {
        data = { revision, draft, published: null, previous: null };
      }
    }
    if (pathname.endsWith('/banner-images')) {
      expect(route.request().postDataBuffer()?.toString()).toContain('filename="weekend.png"');
      await route.fulfill({ status: 201, json: { data: { url: image } } });
      return;
    }
    if (pathname === image) {
      await route.fulfill({ contentType: 'image/png', body: Buffer.from(onePixel, 'base64') });
      return;
    }
    await route.fulfill({ json: { data } });
  });
  await page.goto('/admin/dashboard');
  await page.getByRole('button', { name: 'App UI Control' }).click();
  await page.getByRole('button', { name: 'Add slide' }).click();
  await page.getByLabel('Banner image').setInputFiles({ name: 'weekend.png', mimeType: 'image/png', buffer: Buffer.from(onePixel, 'base64') });
  await expect(page.getByText('Image uploaded')).toBeVisible();
  await page.getByLabel('Image description').fill('Weekend groceries');
  await page.getByLabel('Size', { exact: true }).selectOption('compact');
  await page.getByLabel('Starts (IST)', { exact: true }).fill('2020-01-01T12:30');
  await page.getByLabel('Ends (IST)', { exact: true }).fill('2099-12-31T12:30');
  await page.getByLabel('Tap action').selectOption('category');
  await page.getByLabel('Destination category').selectOption('grocery');
  await page.getByLabel('Service areas (empty means all)', { exact: true }).selectOption(area);
  await page.getByLabel('Sponsored', { exact: true }).check();
  await page.getByLabel('Service area', { exact: true }).selectOption(area);
  await expect(page.getByRole('img', { name: 'Weekend groceries' })).toBeVisible();
  await page.getByRole('button', { name: 'Save draft' }).click();
  await expect(page.getByRole('status')).toHaveText('Draft saved.');
  await page.getByRole('button', { name: 'Publish Home' }).click();
  await expect(page.getByRole('status')).toHaveText('Home configuration published.');
  expect(actions).toEqual(['save', 'publish']);
});
