import { expect, test, type Page } from '@playwright/test';

function button(page: Page, name: string) {
  return page.getByRole('button', { name, exact: true });
}

test('手机授权电脑接管，原设备仍可接回同一账号', async ({ browser }) => {
  const url = process.env.DDZ_LIVE_URL;
  test.skip(!url, 'Set DDZ_LIVE_URL to the running game server');
  if (!url) return;
  const phone = await browser.newPage({ viewport: { width: 390, height: 844 } });
  const desktop = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  try {
    await Promise.all([phone.goto(url), desktop.goto(url)]);
    for (const page of [phone, desktop]) {
      await button(page, '账号管理').click();
      await expect(page.getByText('已登录设备 1/5')).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (process.env.DDZ_SHOTS)
        await page.screenshot({ path: process.env.DDZ_SHOTS + '/' + page.viewportSize()?.width + '.png' });
    }
    await button(phone, '编辑昵称').click();
    await phone.getByLabel('昵称（1–20 个字符）').fill('跨设备玩家');
    await button(phone, '保存昵称').click();
    await button(phone, '连接新设备').click();
    await button(phone, '生成六位配对码').click();
    const code = await phone.locator('.account-digits').innerText();
    await button(desktop, '登录已有账号').click();
    await button(desktop, '继续切换').click();
    await desktop.getByLabel('已登录设备上的六位配对码').fill(code);
    await button(desktop, '申请登录').click();
    await button(phone, '允许').click();
    await button(phone, '关闭账号面板').click();
    await expect(desktop.getByText(/跨设备玩家 · UID/)).toBeVisible();
    await button(desktop, '登录并接管').click();
    await expect(desktop.getByText('跨设备玩家，准备开局')).toBeVisible();
    await button(phone, '取消').click();
    await expect(desktop.getByText('跨设备玩家，准备开局')).toBeVisible();
    await button(phone, '返回游戏').click();
    await button(phone, '接管游戏').click();
    await expect(phone.getByText('跨设备玩家，准备开局')).toBeVisible();
    await expect(button(desktop, '接管游戏')).toBeVisible();
    await button(phone, '账号管理').click();
    await expect(button(phone, '已登录设备 2/5')).toBeVisible();
  } finally {
    await Promise.all([phone.close(), desktop.close()]);
  }
});

test('扫描二维码只打开授权页，找回账号后旧设备退出', async ({ browser }) => {
  test.setTimeout(60000);
  const url = process.env.DDZ_LIVE_URL;
  test.skip(!url, 'Set DDZ_LIVE_URL to the running game server');
  if (!url) return;
  const mobile = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const phone = await mobile.newPage();
  const laptop = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  try {
    await Promise.all([phone.goto(url), laptop.goto(url)]);
    await button(phone, '账号管理').click();
    const uid = await phone.locator('.account-identity .account-note').innerText();
    await button(phone, '账号恢复码').click();
    await button(phone, '生成并保存').click();
    const recovery = await phone.locator('.account-secret').innerText();
    await button(phone, '我已保存，启用新码').click();
    await expect(phone.getByText(/已设置恢复码/)).toBeVisible();
    await button(phone, '关闭账号面板').click();

    await button(laptop, '账号管理').click();
    await button(laptop, '登录已有账号').click();
    await button(laptop, '继续切换').click();
    await laptop.getByLabel('记住此设备').uncheck();
    await button(laptop, '扫码登录').click();
    const pixels = await laptop.getByLabel('设备登录二维码').evaluate(async (svg) => {
      const image = new Image();
      image.src =
        'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(new XMLSerializer().serializeToString(svg));
      await image.decode();
      const canvas = document.createElement('canvas');
      canvas.width = canvas.height = 360;
      const ctx = canvas.getContext('2d')!;
      ctx.drawImage(image, 0, 0, 360, 360);
      return Array.from(ctx.getImageData(0, 0, 360, 360).data);
    });
    const { default: decode } = await import('jsqr');
    const link = decode(new Uint8ClampedArray(pixels), 360, 360)?.data;
    if (!link || !link.startsWith(new URL(url).origin + '/#/pair/')) throw Error('无法解析本站二维码');
    const scan = await phone.context().newPage();
    let sockets = 0;
    scan.on('websocket', () => sockets++);
    await scan.goto(link);
    await button(scan, '允许').click();
    expect(sockets).toBe(0);
    await expect(button(phone, '账号管理')).toBeVisible();
    await button(laptop, '登录并接管').click();
    await expect(button(phone, '接管游戏')).toBeVisible();
    await button(laptop, '账号管理').click();
    await expect(laptop.locator('.account-identity .account-note')).toHaveText(uid);
    expect((await laptop.context().cookies()).find((cookie) => cookie.name === 'ddz_session')?.expires).toBe(
      -1
    );

    await button(phone, '账号管理').click();
    await button(phone, '登录已有账号').click();
    await button(phone, '继续切换').click();
    await button(phone, '使用恢复码找回').click();
    await phone.getByLabel('原恢复码').fill(recovery);
    await button(phone, '验证恢复码').click();
    expect(await phone.locator('.account-secret').innerText()).not.toBe(recovery);
    await button(phone, '已保存，确认找回').click();
    await button(phone, '账号管理').click();
    await expect(button(phone, '已登录设备 1/5')).toBeVisible();
    await expect(phone.locator('.account-identity .account-note')).toHaveText(uid);
    await expect(laptop.getByRole('dialog')).toHaveCount(0);
    await expect(button(laptop, '游客开玩')).toBeVisible();
  } finally {
    await Promise.all([mobile.close(), laptop.close()]);
  }
});
