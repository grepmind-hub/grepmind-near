import { expect, test } from '@playwright/test';
import { signInMerchantQA } from './qa-password';

test.use({ trace: 'off' });

const orderReference = process.env.PHASE3GC_ORDER_REFERENCE!;


test('merchant accepts and starts preparing the exact Phase 3G-C QA order', async ({ page }) => {
  test.skip(!orderReference, 'Set PHASE3GC_ORDER_REFERENCE for the disposable QA run.');
  await signInMerchantQA(page);
  await expect(page.getByRole('button', { name: 'Platform Orders' })).toBeVisible({ timeout: 30000 });
  await page.getByRole('button', { name: 'Platform Orders' }).click();
  await expect(page.getByRole('heading', { name: 'Platform order fulfillment' })).toBeVisible({ timeout: 15000 });
  const order = page.locator('article').filter({ hasText: orderReference });
  await expect(order).toBeVisible({ timeout: 30000 });
  await order.locator('button').first().click();
  await expect(order.getByRole('button', { name: 'Accept order' })).toBeVisible();
  const acceptResponse = page.waitForResponse(response =>
    response.url().includes('/platform-orders/') && response.request().method() === 'POST' && response.status() === 200);
  await order.getByRole('button', { name: 'Accept order' }).click();
  await acceptResponse;
  await expect(order.getByRole('button', { name: 'Start preparation' })).toBeVisible({ timeout: 15000 });
  const prepareResponse = page.waitForResponse(response =>
    response.url().includes('/platform-orders/') && response.request().method() === 'POST' && response.status() === 200);
  await order.getByRole('button', { name: 'Start preparation' }).click();
  await prepareResponse;
  await expect(order).toContainText('Preparing', { timeout: 15000 });
  await page.screenshot({ path: 'D:/grepmind-near/docs/phases/evidence/phase3gc_final/merchant-order-preparing.png', fullPage: true });
});
