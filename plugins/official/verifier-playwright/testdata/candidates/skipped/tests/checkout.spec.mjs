import { test, expect } from 'playwright/test';
import { readFileSync } from 'node:fs';
const html = readFileSync(new URL('../web/checkout.html', import.meta.url), 'utf8');
test('the pay button is visible', async ({ page }) => {
  await page.setContent(html);
  await expect(page.getByRole('button', { name: 'Pay' })).toBeVisible({ timeout: 2000 });
});
test.skip('the total is shown', async ({ page }) => {
  await page.setContent(html);
  await expect(page.getByTestId('total')).toHaveText('Total: 42.00', { timeout: 2000 });
});
