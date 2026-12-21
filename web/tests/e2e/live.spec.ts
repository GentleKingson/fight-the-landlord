import { expect, test } from '@playwright/test';

test('closing the last tab and reopening restores a retained practice game using only the cookie', async ({ page, context }) => {
  const liveUrl = process.env.DDZ_LIVE_URL;
  test.skip(!liveUrl, 'Set DDZ_LIVE_URL to the running game server');
  if (!liveUrl) {
    return;
  }
  await page.goto(liveUrl);
  await expect(page.getByRole('button', { name: '账号管理' })).toBeVisible();
  await expect(page.getByText('正在连接服务器...')).toHaveCount(0);
  const cookie = (await context.cookies()).find((entry) => entry.name === 'ddz_session');
  if (!cookie) {
    throw new Error('Expected ddz_session cookie');
  }
  expect(cookie.httpOnly).toBe(true);
  expect(cookie.expires).toBeGreaterThan(Date.now() / 1000);
  await page.getByRole('button', { name: /人机练习/ }).click();
  await expect(page.getByLabel('斗地主牌桌')).toBeVisible();
  const room = page.getByText(/^房间号 \d{6}$/);
  await expect(room).toBeVisible();
  const roomLabel = await room.innerText();
  await page.close();
  const reopened = await context.newPage();
  await reopened.goto(liveUrl);
  await expect(reopened.getByLabel('斗地主牌桌')).toBeVisible();
  await expect(reopened.getByText(roomLabel, { exact: true })).toBeVisible();
  expect(await reopened.evaluate(() => sessionStorage.getItem('ddz_next_reconnect'))).toBeNull();
  expect(await reopened.evaluate(() => document.cookie)).not.toContain('ddz_session');
  expect((await context.cookies()).find((entry) => entry.name === 'ddz_session')?.value).toBe(cookie.value);
  await reopened.close();
});

test('three browser identities can refresh, settle a spring and read their signed balances', async ({ browser }) => {
  test.setTimeout(90_000);
  const liveUrl = process.env.DDZ_LIVE_URL;
  test.skip(!liveUrl, 'Set DDZ_LIVE_URL to the running game server');
  if (!liveUrl) return;

  const contexts = await Promise.all(Array.from({ length: 3 }, () => browser.newContext()));
  try {
    const pages = await Promise.all(contexts.map((context) => context.newPage()));
    await Promise.all(pages.map((page) => page.goto(liveUrl)));
    await pages[0].getByRole('button', { name: /创建房间/ }).click();
    const code = pages[0].locator('#waiting-room-code');
    await expect(code).toHaveText(/^\d{6}$/);
    const roomCode = await code.innerText();
    for (const page of pages.slice(1)) {
      await page.getByLabel('加入房间', { exact: true }).fill(roomCode);
      await page.getByRole('button', { name: '加入', exact: true }).click();
      await expect(page.locator('#waiting-room-code')).toHaveText(roomCode);
      await page.getByRole('button', { name: '准备开始', exact: true }).click();
      await expect(page.getByRole('button', { name: '取消准备', exact: true })).toBeVisible();
    }
    await pages[0].getByRole('button', { name: '开始游戏', exact: true }).click();
    await pages[0].getByRole('button', { name: '确认开始', exact: true }).click();
    for (const page of pages) await expect(page.getByLabel('斗地主牌桌')).toBeVisible();

    const cookies = await Promise.all(contexts.map((context) => context.cookies()));
    const identities = cookies.map((entries) => entries.find((entry) => entry.name === 'ddz_session'));
    expect(identities.every((cookie) => cookie?.httpOnly)).toBe(true);
    expect(new Set(identities.map((cookie) => cookie?.value)).size).toBe(3);
    await pages[1].reload();
    await expect(pages[1].getByLabel('斗地主牌桌')).toBeVisible();
    await expect(pages[1].getByText(`房间号 ${roomCode}`, { exact: true })).toBeVisible();

    const action = (seat: number, name: string) => pages[seat % 3].getByRole('button', { name, exact: true });
    const caller = await Promise.any(pages.map(async (_, seat) => {
      await action(seat, '叫地主').waitFor();
      return seat;
    }));
    const landlord = (caller + 1) % 3;
    await action(caller, '叫地主').click();
    await action(landlord, '抢地主').click();
    await action(landlord + 1, '不抢').click();
    await action(caller, '不抢').click();
    await expect(pages[landlord].getByText('倍数 x2', { exact: true })).toBeVisible();

    // Lead only singles and have both farmers pass: no shuffle can change the expected scores.
    for (let left = 20; left > 0; left--) {
      await expect(action(landlord, '提示')).toBeEnabled();
      const hand = pages[landlord].getByLabel('手牌', { exact: true }).getByRole('option');
      await expect(hand).toHaveCount(left);
      await hand.last().press('Enter');
      await action(landlord, '出牌').click();
      if (left > 1) {
        await action(landlord + 1, '不出').click();
        await action(landlord + 2, '不出').click();
      }
    }
    await Promise.all(pages.map(async (page, seat) => {
      await action(seat, '查看结算').click();
      await expect(page.getByLabel('计分明细')).toContainText('春天');
      await expect(page.getByLabel('计分明细')).toContainText('最终倍数 x4');
      const delta = seat === landlord ? '+8' : '-4';
      await expect(page.locator('.score-row.is-me strong')).toHaveText(delta);
      await expect(page.getByRole('status').filter({ hasText: '积分已到账' })).toBeVisible();
      await action(seat, '返回大厅').click();
      await action(seat, '跳过').click();
      await action(seat, '我的战绩').click();
      await expect(page.locator('.stats-kpi').filter({ hasText: '累计净积分' }).locator('strong')).toHaveText(delta);
      await action(seat, '战绩榜').click();
      for (const period of ['日榜', '周榜']) {
        await action(seat, period).click();
        await expect(page.locator('.ranking-row.is-me em')).toHaveText(`${Number(delta)} 分`);
      }
    }));
  } finally {
    await Promise.all(contexts.map((context) => context.close()));
  }
});
