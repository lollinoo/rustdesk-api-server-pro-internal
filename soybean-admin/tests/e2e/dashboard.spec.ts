import { expect, test } from './fixtures/auth.fixture';

for (const early of [true, false]) {
  test(`dashboard renders results received ${early ? 'before' : 'after'} layout`, async ({ loginAsAdmin, page }) => {
    await loginAsAdmin();
    await page.addInitScript((hidden) => {
      // Record the labels ECharts actually draws, including labels on lazily initialized canvases.
      const draw = CanvasRenderingContext2D.prototype.fillText;
      CanvasRenderingContext2D.prototype.fillText = function drawLabel(text, ...args) {
        if (text === 'fixture-date') this.canvas.dataset.fixtureLabel = text;
        return draw.call(this, text, ...args);
      };
      if (hidden) {
        document.addEventListener('DOMContentLoaded', () => {
          const style = document.createElement('style');
          style.id = 'hide-test-chart';
          style.textContent = '.h-360px { width:0 !important; height:0 !important; }';
          document.head.append(style);
        });
      }
    }, early);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/dashboard/line/charts', async (route) => {
      await gate;
      await route.fulfill({ json: { code: 200, data: { xAxis: ['fixture-date'], users: [7], peer: [9] } } });
    });
    const response = page.waitForResponse((res) => res.url().endsWith('/dashboard/line/charts'));
    await page.reload({ waitUntil: 'domcontentloaded' });
    if (!early) await page.locator('.h-360px canvas').first().waitFor();
    release();
    await (await response).finished();
    if (early) {
      await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      await expect(page.locator('.h-360px canvas')).toHaveCount(0);
      await page.locator('#hide-test-chart').evaluate((style) => style.remove());
    }
    await expect(page.locator('canvas[data-fixture-label="fixture-date"]')).toBeVisible();
  });
}
