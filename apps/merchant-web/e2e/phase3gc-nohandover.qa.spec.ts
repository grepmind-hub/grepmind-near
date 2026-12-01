import { expect, test } from '@playwright/test';
import { signInMerchantQA } from './qa-password';

test.use({ trace: 'off' });

const orderReference = 'GN-EE01AA8C';


test('merchant records no-handover for the exact Phase 3G-C QA order', async ({ page }) => {
  await signInMerchantQA(page);
  await page.getByRole('button', { name: 'Platform Orders' }).click();
  await expect(page.getByRole('heading', { name: 'Platform order fulfillment' })).toBeVisible({ timeout: 30000 });
  const order = page.locator('article').filter({ hasText: orderReference });
  await expect(order).toBeVisible({ timeout: 30000 });
  await order.locator('button').first().click();
  const reason = order.getByPlaceholder('Confirm the goods were not handed to the rider (10–500 characters).');
  await expect(reason).toBeVisible({ timeout: 15000 });
  await reason.fill('Isolated QA confirms no goods were handed to the rider before pickup.');
  const response = page.waitForResponse(result =>
    result.url().includes('/recovery/no-handover') && result.request().method() === 'POST');
  await order.getByRole('button', { name: 'Record partner evidence' }).click();
  expect((await response).status()).toBe(200);
  await expect(order).toContainText('No-handover evidence is recorded for this assignment.', { timeout: 15000 });
  await page.screenshot({ path: '/mnt/d/grepmind-near/docs/phases/evidence/phase3gc_final/merchant-no-handover.png', fullPage: true });
});

test('merchant marks the same Phase 3G-C QA order ready for pickup', async ({ page }) => {
  await signInMerchantQA(page);
  await page.getByRole('button', { name: 'Platform Orders' }).click();
  await expect(page.getByRole('heading', { name: 'Platform order fulfillment' })).toBeVisible({ timeout: 30000 });
  const order = page.locator('article').filter({ hasText: orderReference });
  await expect(order).toBeVisible({ timeout: 30000 });
  await order.locator('button').first().click();
  const ready = order.getByRole('button', { name: 'Mark ready for pickup' });
  await expect(ready).toBeVisible({ timeout: 15000 });
  const response = page.waitForResponse(result =>
    result.url().includes('/platform-orders/') && result.request().method() === 'POST' && result.status() === 200);
  await ready.click();
  await response;
  await expect(order).toContainText('Ready for pickup', { timeout: 15000 });
  await page.screenshot({ path: '/mnt/d/grepmind-near/docs/phases/evidence/phase3gc_final/merchant-ready-for-pickup.png', fullPage: true });
});
