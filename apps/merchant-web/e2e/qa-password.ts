import { expect, test, type Page } from '@playwright/test';

export async function signInMerchantQA(page: Page) {
  const username = process.env.MERCHANT_WEB_QA_USERNAME;
  const password = process.env.MERCHANT_WEB_QA_PASSWORD;
  const host = new URL(process.env.PLAYWRIGHT_BASE_URL || 'http://localhost/merchant/').hostname;
  test.skip(!username || !password || !['localhost', '127.0.0.1', '[::1]'].includes(host),
    'Use an isolated loopback QA portal and a provisioned Merchant Web QA account.');
  await page.goto('');
  await page.getByLabel('Username', { exact: true }).fill(username!);
  await page.getByLabel('Password', { exact: true }).fill(password!);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Workspace overview' })).toBeVisible();
}
