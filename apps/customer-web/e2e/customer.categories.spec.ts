import { expect, test } from '@playwright/test';

// Phase 9A.4: category browsing must reflect live supply — curated tiles
// link to category landing pages; empty categories recover gracefully.
test.describe('Customer Website categories (9A.4)', () => {
  test('home shows data-backed category tiles with counts', async ({ page }) => {
    await page.goto('');
    await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });
    // Inline-expansion flow: no separate Shop/Book sections anymore.
    await expect(page.getByText('Shop by category')).toHaveCount(0);
    await expect(page.getByText('Book a professional')).toHaveCount(0);
    // At least one curated tile with a live count renders.
    await expect(page.getByText(/products|places|stores|services/).first()).toBeVisible();
  });

  test('category landing renders products, services or recovery state', async ({ page }) => {
    await page.goto('categories/grocery');
    await expect(page.getByRole('heading', { name: 'Grocery' })).toBeVisible();
    // Either real supply (products/places) or the recovery empty state.
    await expect(
      page.getByText(/Products you can order now|Places in|Nothing here in/).first(),
    ).toBeVisible({ timeout: 15000 });
  });

  test('empty category offers recovery instead of a dead end', async ({ page }) => {
    await page.goto('categories/electronics');
    await expect(page.getByRole('heading', { name: 'Electronics & Mobile' })).toBeVisible();
    await expect(page.getByText(/Nothing here in|Products you can order now|Places in/)).toBeVisible({
      timeout: 15000,
    });
  });

  test('popular products rail is present when supply exists', async ({ page }) => {
    await page.goto('');
    const rail = page.getByText('Popular products');
    // Rail is data-gated: assert either the rail or graceful absence.
    const count = await rail.count();
    if (count > 0) {
      await expect(rail).toBeVisible();
      await expect(page.getByRole('button', { name: 'Add' }).first()).toBeVisible();
    }
  });

  test('clicking a category expands its listing inline without navigation', async ({ page }) => {
    await page.goto('');
    await expect(page.getByText('All categories')).toBeVisible({ timeout: 15000 });
    const tile = page.getByRole('button', { name: /Grocery/ }).first();
    const urlBefore = page.url();
    await tile.click();
    await expect(page).toHaveURL(urlBefore);
    // Inline panel appears on the same page with products or recovery state.
    await expect(page.getByLabel(/Grocery listings/)).toBeVisible({ timeout: 15000 });
    await expect(
      page.getByText(/Products you can order now|Places in|Nothing here in/).first(),
    ).toBeVisible();
    // Toggling again (or Close) collapses it back.
    await page.getByRole('button', { name: 'Close category' }).click();
    await expect(page.getByLabel(/Grocery listings/)).toBeHidden();
  });
});
