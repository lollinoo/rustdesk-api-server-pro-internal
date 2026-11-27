import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';

async function mockLogin(page: Page) {
  let challenges = 0;
  await page.route('**/auth/captcha', route => {
    challenges += 1;
    return route.fulfill({
      json: {
        code: 200,
        data: {
          id: String(challenges),
          img: 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=='
        }
      }
    });
  });
  await page.route('**/auth/login', route => {
    const data = route.request().postDataJSON();
    const success = data.password === 'correct' && data.code === String(challenges);
    return route.fulfill({
      json: success
        ? { code: 200, data: { token: 'fixture-session' } }
        : { code: 500, message: 'UsernameOrPasswordError' }
    });
  });
  await page.route('**/userinfo', route =>
    route.fulfill({
      json: {
        code: 200,
        data: { userName: 'operator', roles: [], buttons: [] }
      }
    })
  );
  await page.route('**/auth/logout', route => route.fulfill({ json: { code: 200 } }));
  await page.route('**/dashboard/**', route => route.fulfill({ json: { code: 200, data: {} } }));
}

for (const remember of [false, true]) {
  test(`session persistence and CAPTCHA renewal (remember=${remember})`, async ({ page, browser }) => {
    await mockLogin(page);
    await page.goto('/#/login/pwd-login');
    const fields = page.locator('form input:not([type=checkbox])');
    await fields.nth(0).fill('operator');
    await fields.nth(1).fill('incorrect');
    await fields.nth(2).fill('1');
    await page.locator('button[type=submit]').click();
    await expect(fields.nth(2)).toHaveValue('');
    await fields.nth(1).fill('correct');
    await fields.nth(2).fill('2');
    if (remember) await page.getByRole('checkbox').check();
    await page.locator('button[type=submit]').click();
    await expect(page).toHaveURL(/\/home/);
    await page.reload();
    await expect(page.getByText('operator', { exact: true })).toBeVisible();

    const state = await page.context().storageState();
    const restarted = await browser.newContext({ storageState: state });
    const fresh = await restarted.newPage();
    await mockLogin(fresh);
    await fresh.goto(new URL('/#/home', page.url()).href);
    await expect(fresh).toHaveURL(remember ? /\/home/ : /\/login/);
    await restarted.close();
    await page.getByText('operator', { exact: true }).click();
    await page.getByText(/^(Logout|退出登录|Log out)$/i).click();
    const logout = page.waitForRequest('**/auth/logout');
    await page.locator('.n-dialog').getByRole('button').last().click();
    expect((await logout).headers().authorization).toBe('fixture-session');
    await expect(page).toHaveURL(/\/login/);
    const tokens = await page.evaluate(() => [localStorage.getItem('SOY_token'), sessionStorage.getItem('SOY_token')]);
    expect(tokens).toEqual([null, null]);
  });
}

async function startSession(page: Page) {
  await mockLogin(page);
  await page.goto('/#/login/pwd-login');
  const fields = page.locator('form input:not([type=checkbox])');
  await fields.nth(0).fill('operator');
  await fields.nth(1).fill('correct');
  await fields.nth(2).fill('1');
  await page.locator('button[type=submit]').click();
  await expect(page).toHaveURL(/\/home/);
}

for (const status of [401, 406]) {
  test(`HTTP ${status} clears a session and HTTP 500 preserves it`, async ({ page }) => {
    await startSession(page);
    await page.route(/\/(?:proxy-default|admin)\/users\/list(?:\?|$)/, route => route.fulfill({ status: 500 }));
    const failure = page.waitForResponse(
      response => response.status() === 500 && response.url().includes('/users/list')
    );
    await page.goto('/#/user/list');
    await failure;
    await expect(page.getByText('operator', { exact: true })).toBeVisible();
    await page.route(/\/(?:proxy-default|admin)\/users\/list(?:\?|$)/, route => route.fulfill({ status }));
    await page.reload();
    await expect(page).toHaveURL(/\/login/);
  });
}

test('the admin form completes an enrolled second factor before storing a token', async ({ page }) => {
  await mockLogin(page);
  await page.route('**/auth/login', route => {
    const data = route.request().postDataJSON();
    if (data.password)
      return route.fulfill({
        json: {
          code: 200,
          data: { secret: 'fixture-challenge', tfa_type: 'tfa_check' }
        }
      });
    expect(data).toEqual({
      secret: 'fixture-challenge',
      factor: 'tfa_check',
      verificationCode: '123456'
    });
    return route.fulfill({
      json: { code: 200, data: { token: 'fixture-session' } }
    });
  });
  await page.goto('/#/login/pwd-login');
  const fields = page.locator('form input:not([type=checkbox])');
  await fields.nth(0).fill('operator');
  await fields.nth(1).fill('correct');
  await fields.nth(2).fill('1');
  await page.locator('button[type=submit]').click();
  await expect(fields).toHaveCount(1);
  expect(await page.evaluate(() => sessionStorage.getItem('SOY_token'))).toBeNull();
  await fields.fill('123456');
  await page.locator('button[type=submit]').click();
  await expect(page).toHaveURL(/\/home/);
});

test('account editor discards superseded enrollment and masks create and reset passwords', async ({ page }) => {
  await startSession(page);
  const records = ['alpha', 'beta'].map((username, index) => ({
    id: index + 2,
    username,
    name: username,
    login_verify: 'tfa_check',
    tfa_enrolled: true,
    status: 1,
    licensed_devices: 0
  }));
  await page.route(/\/(?:proxy-default|admin)\/users\/list(?:\?|$)/, route =>
    route.fulfill({
      json: { code: 200, data: { records, total: 2, current: 1, size: 10 } }
    })
  );
  let releaseAlpha: () => void = () => {};
  const alphaResponse = new Promise<void>(resolve => {
    releaseAlpha = resolve;
  });
  await page.route('**/users/totp', async route => {
    const { username } = route.request().postDataJSON();
    if (username === 'alpha') await alphaResponse;
    await route.fulfill({
      json: {
        code: 200,
        data: { url: `otpauth://totp/${username}`, key: `fixture-${username}` }
      }
    });
  });
  await page.goto('/#/user/list');
  await page.getByRole('button', { name: /^(Add|新增|添加)$/ }).click();
  const drawer = page.locator('.n-drawer');
  await expect(drawer.locator('[autocomplete=new-password]')).toHaveAttribute('type', 'password');
  const cancel = drawer.getByRole('button', { name: /^(Cancel|取消)$/ });
  await cancel.click();
  const edit = async (name: string) => {
    await page
      .getByRole('row')
      .filter({ hasText: name })
      .getByRole('button', { name: /^(Edit|编辑)$/ })
      .click();
  };
  await edit('alpha');
  await expect(drawer.locator('[autocomplete=new-password]')).toHaveAttribute('type', 'password');
  await expect(drawer.locator('textarea')).toHaveCount(0);
  const pending = page.waitForRequest('**/users/totp');
  await drawer.getByRole('button', { name: /2FA|双重认证/ }).click();
  await pending;
  await cancel.click();
  await edit('beta');
  await drawer.getByRole('button', { name: /2FA|双重认证/ }).click();
  await expect(drawer.locator('textarea')).toHaveValue('fixture-beta');
  const late = page.waitForResponse('**/users/totp');
  releaseAlpha();
  await late;
  await expect(drawer.locator('textarea')).toHaveValue('fixture-beta');
});
