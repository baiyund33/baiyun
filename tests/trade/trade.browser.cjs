const { chromium } = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("playwright-core");
const assert = require("node:assert/strict");
const chooseMarketSection = require("../market-navigation.cjs");

const button = (p, name) =>
  p.getByRole("button", { name, exact: true }).first();
const click = (p, name) => button(p, name).click();
module.exports = async ({ buyer, seller, origin, title }) => {
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    const b = await browser.newPage({ viewport: { width: 390, height: 844 } });
    const s = await browser.newPage();
    const errors = [];
    for (const p of [s, b]) {
      p.setDefaultTimeout(9000);
      p.on("pageerror", (e) => errors.push(e.name));
      await p.route("**/*", (r) =>
        new URL(r.request().url()).hostname === "127.0.0.1"
          ? r.continue()
          : r.abort(),
      );
    }
    await s.goto(origin);
    await click(s, "登录");
    await s.getByLabel("手机号", { exact: true }).fill(seller.phone);
    await s.getByLabel("密码", { exact: true }).fill(seller.password);
    await click(s, "登录");
    await s.getByText(seller.name + " · 退出").waitFor();
    await chooseMarketSection(s, "消息");
    assert.equal(s.url(), origin + "/");
    const entry = button(s, "订单通知");
    await entry.click();
    await s.locator(".by-orders article").first().waitFor();
    await click(s, "关闭订单");
    await entry.locator(".chat-unread").waitFor({ state: "hidden" });
    await b.goto(origin);
    await click(b, "登录");
    await b.getByLabel("手机号", { exact: true }).fill(buyer.phone);
    await b.getByLabel("密码", { exact: true }).fill(buyer.password);
    await click(b, "登录");
    await b.getByText(buyer.name + " · 退出").waitFor();
    await b.getByRole("link", { name: "浏览在售账号", exact: true }).click();
    await b.getByLabel("关键词").fill(title);
    await click(b, "搜索");
    await b.getByText(title, { exact: true }).first().waitFor();
    await click(b, "查看详情 →");
    await click(b, "立即购买");
    await click(b, "提交模拟订单 · ¥100.00");
    await entry.locator(".chat-unread").waitFor();
    const card = (p) =>
      p.locator(".by-orders article").filter({ hasText: title }).first();
    await click(card(b), "模拟付款");
    await card(b).getByText("已付款，待交付").waitFor();
    await entry.click();
    await card(s).getByText("已付款，待交付").waitFor();
    await click(card(s), "查看订单");
    await click(card(s), "模拟交付");
    await click(card(b), "确认收货");
    for (const p of [s, b]) await card(p).getByText("交易完成").waitFor();
    assert(
      await b
        .locator(".by-orders")
        .evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
    );
    await click(s, "关闭订单");
    await s.reload();
    await chooseMarketSection(s, "消息");
    await button(s, "订单通知").click();
    await card(s).getByText("交易完成").waitFor();
    assert.equal(
      await s.locator(".by-orders article").filter({ hasText: title }).count(),
      4,
    );
    await click(s, "关闭订单");
    await click(s, "退出登录");
    await button(s, "登录").waitFor();
    assert.equal(await s.locator(".desktop-workspace").count(), 0);
    await click(s, "登录");
    await click(s, "注册新账号");
    const phone = "19" + String(Date.now()).slice(-9);
    const password = require("node:crypto").randomBytes(15).toString("hex");
    await s.locator("#reg-name").fill("无关访客");
    await s.locator("#reg-phone").fill(phone);
    await s.locator("#reg-password").fill(password);
    await s.locator("#reg-confirm").fill(password);
    await s.locator("form button[type=submit]").click();
    await s.getByLabel("手机号", { exact: true }).fill(phone);
    await s.getByLabel("密码", { exact: true }).fill(password);
    await click(s, "登录");
    await s.getByText("无关访客 · 退出").waitFor();
    await chooseMarketSection(s, "消息");
    await button(s, "订单通知").click();
    await s.getByText("暂无订单通知", { exact: true }).waitFor();
    assert.equal(await card(s).count(), 0);
    assert.deepEqual(errors, []);
    console.log(
      "Chrome trade: mobile checkout, IM push, delivery, receipt and history passed",
    );
  } finally {
    await browser.close();
  }
};
