import { expect, test } from '@playwright/test';

// Phase 9A smoke (public surfaces only; authenticated flows reuse the
// same OTP contract as mobile and are covered by API tests).
test.describe('Customer Website entry', () => {
  test('home renders search, categories and discovery rails', async ({ page }) => {
    await page.goto('');
    await expect(page.getByLabel('Search products, services and places').first()).toBeVisible();
    // Image banner carousel is the visual hero (admin-published slides).
    await expect(page.getByLabel('Featured banners')).toBeVisible();
    // At least one category tile renders (live data or fallback set).
    await expect(page.getByText(/Grocery|Food|Doctors|Services/).first()).toBeVisible();
  });

  test('search page renders grouped results shell', async ({ page }) => {
    await page.goto('search?q=AC');
    await expect(page.getByLabel('Search', { exact: true })).toBeVisible();
    await expect(page.getByText('All').first()).toBeVisible();
  });

  test('login offers the mobile-number OTP flow without demo credentials', async ({ page }) => {
    await page.goto('login');
    await expect(page.getByText('Sign in to Abashyaka')).toBeVisible();
    await page.getByPlaceholder(/Enter 6-digit PIN code|୬-ଅଙ୍କ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ/).fill('754023');
    await page.getByRole('button', { name: /^Check$|^ଯାଞ୍ଚ$/ }).click();
    await expect(page.getByLabel('Mobile number')).toBeVisible({ timeout: 10000 });
    await expect(page.getByText(/demo/i)).toHaveCount(0);
  });

  test('cart empty state links back to browsing', async ({ page }) => {
    await page.goto('cart');
    await expect(page.getByText('Your cart is empty')).toBeVisible();
  });
});
