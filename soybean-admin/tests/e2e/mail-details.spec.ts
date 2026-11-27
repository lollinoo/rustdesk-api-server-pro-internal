import type { Route } from '@playwright/test';
import { expect, test } from './fixtures/auth.fixture';

test('mail details belong to the open recipient across delayed and failed requests', async ({ loginAsAdmin, page }) => {
  await loginAsAdmin();
  const ids = ['first', 'delayed', 'current', 'failed'];
  const records = ids.map((uuid, index) => ({
    id: index + 1,
    uuid,
    username: 'fixture',
    from: 'admin@example.test',
    to: `${uuid}@example.test`,
    subject: uuid,
    status: 1,
    created_at: '2026-01-01 12:00:00'
  }));
  await page.route('**/mail/logs/list?*', (route) =>
    route.fulfill({
      json: { code: 200, data: { records, current: 1, size: 10, total: ids.length } }
    })
  );
  let delayed!: Route;
  await page.route('**/mail/logs/info?*', async (route) => {
    const uuid = new URL(route.request().url()).searchParams.get('uuid');
    if (uuid === 'delayed') {
      delayed = route;
    } else if (uuid === 'failed') {
      await route.fulfill({ json: { code: 500, message: 'DataError' } });
    } else {
      await route.fulfill({ json: { code: 200, data: { content: `Body for ${uuid}` } } });
    }
  });
  await page.goto('/#/system/mail/logs');
  const open = (uuid: string) =>
    page
      .locator('.n-data-table-tr')
      .filter({ hasText: `${uuid}@example.test` })
      .getByRole('button')
      .click();
  const close = () => page.getByRole('button', { name: /Cancel|取消/ }).click();
  const body = page.locator('.n-modal textarea');
  await open('first');
  await expect(body).toHaveValue('Body for first');
  await close();
  await open('delayed');
  await expect.poll(() => Boolean(delayed)).toBe(true);
  await expect(body).toHaveValue('');
  await close();
  await open('current');
  await expect(body).toHaveValue('Body for current');
  const done = page.waitForResponse((res) => res.url().includes('uuid=delayed'));
  await delayed.fulfill({ json: { code: 200, data: { content: 'Outdated body' } } });
  await (await done).finished();
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(body).toHaveValue('Body for current');
  await close();
  await open('failed');
  await expect(page.locator('.n-modal .n-alert')).toBeVisible();
  await expect(body).toHaveCount(0);
});
