import { expect, test } from '@playwright/test';

test.describe('Customer Website Phase 8G Acceptance', () => {
  test('home layout renders cleanly without horizontal overflow across desktop, tablet, and mobile', async ({
    page,
  }) => {
    const viewports = [
      { name: 'desktop', width: 1440, height: 900 },
      { name: 'tablet', width: 768, height: 1024 },
      { name: 'mobile', width: 390, height: 844 },
    ];

    for (const vp of viewports) {
      await page.setViewportSize({ width: vp.width, height: vp.height });
      await page.goto('');
      await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth + 1,
      );
      expect(overflow, `${vp.name} viewport should not overflow horizontally`).toBe(false);
    }
  });

  test('language toggle (EN/OR) and theme toggle (light/dark) update the UI', async ({ page }) => {
    await page.goto('');
    await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });

    const langBtn = page.getByRole('button', { name: 'Switch language' });
    await expect(langBtn).toContainText('ଓଡ଼ିଆ');
    await langBtn.click();
    await expect(langBtn).toContainText('EN');
    await langBtn.click();
    await expect(langBtn).toContainText('ଓଡ଼ିଆ');

    const themeBtn = page.getByRole('button', { name: /Switch to (dark|light) mode/i });
    const wasDark = await page.evaluate(() => document.documentElement.classList.contains('dark'));
    await themeBtn.click();
    const isDark = await page.evaluate(() => document.documentElement.classList.contains('dark'));
    expect(isDark).toBe(!wasDark);
  });

  test('location modal supports unserviced PIN (Notify Me), Escape close, and active PIN selection', async ({
    page,
  }) => {
    await page.goto('');
    await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });

    const locationTrigger = page.getByRole('button', { name: /Chhatia|Change location|754023/i }).first();
    await locationTrigger.click();

    const modal = page.getByRole('dialog');
    await expect(modal).toBeVisible();

    const pinInput = modal.getByPlaceholder(/Enter 6-digit PIN code|୬-ଅଙ୍କ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ/);
    await pinInput.fill('751001');
    await modal.getByRole('button', { name: /Verify PIN|ଯାଞ୍ଚ କରନ୍ତୁ/ }).click();
    await expect(modal.getByRole('heading', { name: /We're on our way!|ଆମେ ଶୀଘ୍ର ଆସୁଛୁ!/ })).toBeVisible({
      timeout: 10000,
    });
    await expect(modal.getByRole('button', { name: /Notify Me at Launch|ଆରମ୍ଭ ହେଲେ ଜଣାନ୍ତୁ/ })).toBeVisible();

    await page.keyboard.press('Escape');
    await expect(modal).toBeHidden();

    await locationTrigger.click();
    await expect(modal).toBeVisible();
    await pinInput.fill('754023');
    await modal.getByRole('button', { name: /Verify PIN|ଯାଞ୍ଚ କରନ୍ତୁ/ }).click();
    await expect(modal).toBeHidden({ timeout: 10000 });
  });

  test('unauthenticated users cannot open merchant/doctor details or add to cart without login', async ({
    page,
  }) => {
    await page.goto('businesses/00000000-0000-0000-0000-000000000001');
    await expect(page).toHaveURL(/\/customer\/login/);

    await page.goto('doctors/00000000-0000-0000-0000-000000000001');
    await expect(page).toHaveURL(/\/customer\/login/);

    await page.goto('');
    await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });
    const addBtn = page.getByRole('button', { name: 'Add' }).first();
    if ((await addBtn.count()) > 0) {
      await addBtn.click();
      await expect(page).toHaveURL(/\/customer\/login/);
    }
  });

  test('pre-login serviceability gate blocks unsupported PIN and unlocks OTP + Google on active PIN', async ({
    page,
  }) => {
    await page.goto('login');
    await expect(page.getByRole('heading', { name: /Sign in to Abashyaka/i })).toBeVisible();

    const pinInput = page.getByPlaceholder(/Enter 6-digit PIN code|୬-ଅଙ୍କ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ/);
    await pinInput.fill('751001');
    await page.getByRole('button', { name: /^Check$|^ଯାଞ୍ଚ$/ }).click();
    await expect(page.getByRole('heading', { name: /We're on our way!|ଆମେ ଶୀଘ୍ର ଆସୁଛୁ!/ })).toBeVisible({
      timeout: 10000,
    });

    await page.getByRole('button', { name: /Change location \/ Try another PIN/i }).click();
    await pinInput.fill('754023');
    await page.getByRole('button', { name: /^Check$|^ଯାଞ୍ଚ$/ }).click();

    await expect(page.getByLabel(/Mobile number/i)).toBeVisible({ timeout: 10000 });
    await expect(page.getByRole('button', { name: /Send OTP|OTP ପଠାନ୍ତୁ/i })).toBeVisible();
    await expect(page.getByRole('button', { name: /Google/i })).toBeVisible();
  });

  test('transport discovery page loads nearby vehicles without 400 error', async ({ page }) => {
    const nearbyStatuses: number[] = [];
    page.on('response', (res) => {
      if (res.url().includes('/transport/vehicles/nearby')) {
        nearbyStatuses.push(res.status());
      }
    });

    await page.goto('transport');
    await expect(page.getByRole('heading').first()).toBeVisible({ timeout: 15000 });
    await page.waitForTimeout(1500);
    for (const status of nearbyStatuses) {
      expect(status, '/transport/vehicles/nearby should not return 400').not.toBe(400);
    }
  });
});
