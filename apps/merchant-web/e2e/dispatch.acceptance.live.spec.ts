import { expect, test } from '@playwright/test';
import { signInMerchantQA } from './qa-password';

test.use({ trace: 'off' });

const orderReference = process.env.PHASE3C_QA_ORDER_REFERENCE;


test('live QA delivery assignment appears only in the assigned Merchant workspace', async ({ page }) => {
  test.skip(!orderReference, 'Set PHASE3C_QA_ORDER_REFERENCE for the disposable QA run.');
  await signInMerchantQA(page);
  await page.getByRole('button', { name: 'Platform Orders' }).click();
  await expect(page.getByRole('heading', { name: 'Platform order fulfillment' })).toBeVisible();
  const order = page.locator('article').filter({ hasText: orderReference! });
  await expect(order).toContainText(/preparing/i);
  await expect(order).toContainText(/Delivery dispatch · assigned · rider assigned/i);
  await page.screenshot({ path: 'test-results/phase3c-merchant-dispatch.png', fullPage: true });
});
