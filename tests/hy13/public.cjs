// 公网只读验收。登录表单只触发浏览器内的必填校验。
const assert = require("node:assert/strict");
const { chromium } = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("playwright-core");
const chooseMarketSection = require("../market-navigation.cjs");
const origin = new URL(process.env.HY13_TEST_ORIGIN || "https://im.heiyao.icu").origin;
const home = origin + "/";
const market = home + "?view=market";

async function response(path, status) {
  const result = await fetch(origin + path, {
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  assert.equal(result.status, status, path);
  return result;
}

async function verifyPage(browser, width) {
  const page = await browser.newPage({ viewport: { width, height: 844 }, reducedMotion: "no-preference" });
  const errors = [];
  const authWrites = [];
  let catalogCalls = 0;
  page.setDefaultTimeout(15000);
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/*", (intercept) => {
    const request = intercept.request();
    const url = new URL(request.url());
    if (url.origin !== origin) return intercept.abort();
    if (url.pathname === "/api/game-account-info/list") catalogCalls++;
    if (request.method() !== "GET" && url.pathname.startsWith("/api/user/")) {
      authWrites.push(url.pathname);
      return intercept.abort();
    }
    return intercept.continue();
  });
  const button = (name) => page.getByRole("button", { name, exact: true });
  try {
    assert.equal((await page.goto(home)).status(), 200);
    const hero = page.locator(".yun-hero");
    await hero.locator("img").evaluate((image) => image.decode());
    assert.equal(await page.locator(".market-content").count(), 0);
    assert.equal(catalogCalls, 0);
    assert(await page.evaluate(() => document.documentElement.scrollHeight <= innerHeight + 1));

    const ray = hero.locator(".ambient-ray").first();
    assert.equal(await ray.evaluate((el) => getComputedStyle(el).animationIterationCount), "infinite");
    await button("暂停流光动效").click();
    assert.equal(await ray.evaluate((el) => getComputedStyle(el).animationPlayState), "paused");
    await page.reload();
    await button("恢复流光动效").click();
    assert.equal(await ray.evaluate((el) => getComputedStyle(el).animationPlayState), "running");

    const catalog = page.waitForResponse((res) => new URL(res.url()).pathname === "/api/game-account-info/list");
    await page.getByRole("link", { name: "浏览在售账号", exact: true }).click();
    await page.waitForURL(market);
    assert.equal((await catalog).status(), 200);
    await page.getByRole("heading", { name: "账号市场", exact: true }).waitFor();
    assert.equal(await hero.count(), 0);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
    await page.goBack();
    await hero.waitFor();
    await page.goForward();
    await page.waitForURL(market);

    for (const name of ["登录", "消息", "我的订单", "优惠券"]) {
      if (name === "登录") {
        await button(name).click();
      } else {
        await chooseMarketSection(page, name);
      }
      await page.waitForURL(home + "?view=login&return=market");
      await page.getByRole("heading", { name: "登录账号", exact: true }).waitFor();
      assert.equal(await page.locator(".auth-stage").isVisible(), width === 1366);
      if (name === "登录") {
        await button("登录").click();
        await page.getByRole("alert").getByText("请输入注册手机号").waitFor();
        await button("注册新账号").click();
        await page.locator("#reg-phone").waitFor();
      }
      await page.getByRole("link", { name: "返回黑曜", exact: true }).click();
      await page.waitForURL(market);
    }
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto(home);
    assert.equal(await ray.evaluate((el) => getComputedStyle(el).animationName), "none");
    assert.deepEqual(errors, []);
    assert.deepEqual(authWrites, []);
    console.log("Chrome", width, "fullscreen, market navigation, lighting and original login passed");
  } finally {
    await page.close();
  }
}

async function main() {
  const protectedPaths = [
    "/api/social/friends", "/api/im/conversations", "/api/orders", "/api/orders/notices",
    "/api/remark/my", "/api/user-coupons/page", "/api/inquiries", "/api/coupons/list", "/ws",
  ];
  await Promise.all(protectedPaths.map(async (path) => {
    const result = await response(path, 401);
    await result.body?.cancel();
  }));
  const listing = await (await response("/api/game-account-info/page", 200)).json();
  assert(Array.isArray(listing.list));
  console.log("catalog products", listing.total, "protected routes", protectedPaths.length);

  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    await verifyPage(browser, 390);
    await verifyPage(browser, 1366);
  } finally {
    await browser.close();
  }
}

main().catch((error) => {
  console.error(error.name, error.message.slice(0, 420));
  process.exitCode = 1;
});
