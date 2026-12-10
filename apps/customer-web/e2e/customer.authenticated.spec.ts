import { expect, test } from '@playwright/test';
import { readQaOtp } from './qa-otp';

// Phase 9A.2 Option A authenticated pass: real OTP login through the
// normal UI (code retrieved once via the scoped QA reader, never via
// API responses or app logs), then address create + orders + activity.
const PHONE = process.env.E2E_CUSTOMER_PHONE_E164 || '+919990000171';
const READER_READY = Boolean(
  process.env.QA_OTP_READER_URL && process.env.QA_OTP_RUN_ID && process.env.QA_OTP_RUNNER_ID && process.env.QA_OTP_RUNNER_SECRET,
);

test.describe('Customer Website authenticated flows (9A.2)', () => {
  test.skip(!READER_READY, 'Scoped QA OTP reader not configured in this environment');

  test('OTP login → address create → orders entry renders', async ({ page }) => {
    await page.goto('login');
    await page.getByLabel('Mobile number').fill(PHONE);

    // The verify form appears only after a successful request; capture
    // the challenge metadata from the network response (no code in it).
    const [requestResponse] = await Promise.all([
      page.waitForResponse((r) => r.url().includes('/auth/otp/request') && r.request().method() === 'POST'),
      page.getByRole('button', { name: 'Send code' }).click(),
    ]);
    const requestBody = (await requestResponse.json()) as {
      data?: { challenge_id?: string; expires_at?: string };
    };
    const challengeId = requestBody.data?.challenge_id;
    const expiresAt = requestBody.data?.expires_at;
    expect(challengeId, 'OTP request must return a challenge_id').toBeTruthy();
    expect(expiresAt, 'OTP request must return expires_at').toBeTruthy();
    expect(JSON.stringify(requestBody)).not.toMatch(/\b\d{6}\b/);

    await expect(page.getByLabel(/One-time code/)).toBeVisible();
    const code = await readQaOtp(challengeId!, PHONE, expiresAt!);
    await page.getByLabel(/One-time code/).fill(code);
    await page.getByRole('button', { name: 'Verify & sign in' }).click();

    await expect(page.getByText('My Profile')).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Privacy & personalization')).toBeVisible();

    // Address create through the real form.
    await page.goto('addresses');
    await page.getByRole('button', { name: 'Add address' }).click();
    await page.getByLabel('Recipient name').fill('QA Customer');
    await page.getByLabel('Address line 1').fill('Plot 9, Main Road');
    await page.getByRole('textbox', { name: 'Locality' }).fill('Chhatia');
    await page.getByLabel('PIN code').fill('754023');
    await page.getByLabel('Contact phone').fill(PHONE);
    await page.getByRole('button', { name: 'Save address' }).click();
    await expect(page.getByText('Plot 9, Main Road').first()).toBeVisible({ timeout: 15000 });

    // Orders list renders (empty state is acceptable for a fresh user).
    await page.goto('orders');
    await expect(page.getByRole('heading', { name: 'My Orders' })).toBeVisible();

    // My Activity renders its sections.
    await page.goto('activity');
    await expect(page.getByRole('heading', { name: 'My Activity' })).toBeVisible();
  });
});
