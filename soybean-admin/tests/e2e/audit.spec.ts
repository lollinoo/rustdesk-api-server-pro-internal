import process from 'node:process';
import { expect, test } from './fixtures/auth.fixture';

test.describe('audit e2e', () => {
  test('日志页面加载并可执行筛选', async ({ loginAsAdmin, page }) => {
    await loginAsAdmin();
    await page.goto('/#/audit/baselogs', { waitUntil: 'domcontentloaded' });

    const marker = process.env.E2E_FILTER_MARKER!;
    const matching = page.locator('.n-data-table-tr').filter({ hasText: `${marker}-match` });
    const other = page.locator('.n-data-table-tr').filter({ hasText: `${marker}-other` });
    await page.getByText(/Search|搜索/).first().click();
    const filter = page.locator('.n-form-item').filter({ has: page.locator('label', { hasText: /RustDesk *ID|设备ID|远程ID/i }) }).locator('input');
    const submit = page.getByRole('button', { name: /Search|搜索/ });
    await expect(matching).toBeVisible();
    await expect(other).toBeVisible();
    await filter.fill(`${marker}-match`);
    const response = page.waitForResponse(res => new URL(res.url()).searchParams.get('rustdesk_id') === `${marker}-match`);
    await submit.click();
    await response;
    await expect(matching).toBeVisible();
    await expect(other).toHaveCount(0);
  });
});
