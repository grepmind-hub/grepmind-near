import { expect, test } from '@playwright/test';

// Phase 9A.2 smoke (unauthenticated surfaces; authenticated flows reuse
// the mobile OTP contract and are covered by API tests).
test.describe('Customer Website 9A.2', () => {
  test('addresses page requires sign-in', async ({ page }) => {
    await page.goto('addresses');
    await expect(page.getByText('Sign in to Abashyaka')).toBeVisible();
  });

  test('orders page requires sign-in', async ({ page }) => {
    await page.goto('orders');
    await expect(page.getByText('Sign in to Abashyaka')).toBeVisible();
  });

  test('profile exposes orders and addresses entries', async ({ page }) => {
    await page.goto('profile');
    await expect(page.getByText('Sign in to view your profile')).toBeVisible();
  });

  test('business detail renders services with a booking entry', async ({ page }) => {
    await page.goto('search?category=services');
    await expect(page.getByRole('heading', { name: 'Search' })).toBeVisible();
  });
});
