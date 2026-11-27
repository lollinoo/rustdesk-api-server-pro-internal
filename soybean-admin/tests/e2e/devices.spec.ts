import process from 'node:process';
import { expect, test } from './fixtures/auth.fixture';

test.describe('devices e2e', () => {
  test('设备列表加载与筛选', async ({ loginAsAdmin, page }) => {
    await loginAsAdmin();
    await page.goto('/#/devices', { waitUntil: 'domcontentloaded' });

    const marker = process.env.E2E_FILTER_MARKER!;
    const matching = page.locator('.n-data-table-tr').filter({ hasText: `${marker}-match` });
    const other = page.locator('.n-data-table-tr').filter({ hasText: `${marker}-other` });
    await page.getByText(/Search|搜索/).first().click();
    const filter = page.locator('.n-collapse input').first();
    const submit = page.getByRole('button', { name: /Search|搜索/ });
    await filter.fill(marker);
    await submit.click();
    await expect(matching).toBeVisible();
    await expect(other).toBeVisible();
    await filter.fill(`${marker}-match`);
    const response = page.waitForResponse(res => new URL(res.url()).searchParams.get('hostname') === `${marker}-match`);
    await submit.click();
    await response;
    await expect(matching).toBeVisible();
    await expect(other).toHaveCount(0);
  });
});
