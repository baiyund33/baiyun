const ports = require("../../tools/market-local/ports.cjs")(true);
const chooseMarketSection = require("../market-navigation.cjs");
// 由本地启动器 -Browser 调用，仅访问隔离端口。
const { chromium } = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("playwright-core");
const { randomBytes } = require("node:crypto");
const assert = require("node:assert/strict");
const market = `http://127.0.0.1:${ports.market}`;

const click = (p, name) =>
  p.getByRole("button", { name, exact: true }).first().click();
const fill = (p, name, value) => p.getByPlaceholder(name).last().fill(value);
const user = (name) => ({
  name,
  phone:
    "16" + randomBytes(4).readUInt32BE().toString().padStart(10, "0").slice(-9),
  password: randomBytes(12).toString("hex"),
});
async function register(page, u) {
  await page.goto(market);
  await click(page, "登录");
  await click(page, "注册新账号");
  await page.locator("#reg-name").fill(u.name);
  await page.locator("#reg-phone").fill(u.phone);
  await page.locator("#reg-password").fill(u.password);
  await page.locator("#reg-confirm").fill(u.password);
  await page.getByRole("tabpanel", { name: "注册" }).locator("form button[type=submit]").click();
  const loginPanel = page.getByRole("tabpanel", { name: "登录" });
  await loginPanel.getByLabel("手机号", { exact: true }).fill(u.phone);
  await loginPanel.getByLabel("密码", { exact: true }).fill(u.password);
  await loginPanel.getByRole("button", { name: "登录", exact: true }).click();
  await page.getByText(u.name + " · 退出").waitFor();
}
async function send(page, text) {
  await page.getByLabel("咨询消息").fill(text);
  await click(page, "发送");
  await page.locator(".bubble").filter({ hasText: text }).waitFor();
}
async function main() {
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    const seller = await browser.newContext();
    const goods = await seller.newPage(),
      desktop = await seller.newPage();
    const buyer = await browser.newPage({
      viewport: { width: 390, height: 844 },
    });
    const errors = [];
    for (const page of [goods, desktop, buyer]) {
      page.setDefaultTimeout(8500);
      page.on("pageerror", (e) => errors.push(e.name));
      await page.route("**/*", (route) => {
        const url = new URL(route.request().url());
        if (url.hostname === "127.0.0.1" || url.protocol === "data:")
          return route.continue();
        return route.abort();
      });
    }
    const a = user("卖家"),
      b = user("买家");
    const title = "浏览器咨询" + Date.now();
    await register(goods, a);
    await click(goods, "＋ 发布账号");
    await fill(goods, "游戏分类", "RPG");
    await fill(goods, "账号描述", title);
    await fill(goods, "售价", "88.88");
    await fill(goods, "个亮点", "飞行、稀有");
    await click(goods, "保存");
    await goods.getByText(title, { exact: true }).waitFor();
    await desktop.goto(market);
    await desktop.locator(".market-header").getByRole("button", { name: "消息", exact: true }).click();
    await click(desktop, "群聊");
    await desktop.getByLabel("群聊工作区").waitFor();
    await click(desktop, "联系人");
    await desktop.getByLabel("好友管理").waitFor();
    const entry = desktop.getByRole("button", {
      name: "商品咨询",
      exact: true,
    });
    await entry.waitFor();
    await register(buyer, b);
    await buyer.getByRole("link", { name: "浏览在售账号", exact: true }).click();
    await buyer.getByLabel("关键词").fill(title);
    await click(buyer, "应用筛选");
    await buyer.getByText(title, { exact: true }).first().waitFor();
    await click(buyer, "查看详情 →");
    await click(buyer, "联系卖家");
    await buyer.locator(".inquiry-workspace").waitFor();
    assert.equal(await buyer.locator("dialog.by-inquiry").count(), 0);
    await send(buyer, "你好，还在吗？");
    await entry.locator(".chat-unread").waitFor();
    await entry.click();
    await desktop.locator(".thread").filter({ hasText: title }).click();
    await desktop
      .locator(".bubble")
      .filter({ hasText: "你好，还在吗？" })
      .waitFor();
    await send(desktop, "在的，可以咨询");
    await buyer
      .locator(".bubble")
      .filter({ hasText: "在的，可以咨询" })
      .waitFor();
    assert.ok(
      await buyer
        .locator(".by-inquiry")
        .evaluate((el) => el.scrollWidth <= el.clientWidth),
    );
    await click(desktop, "屏蔽此咨询");
    await desktop.getByText("你已屏蔽此咨询").waitFor();
    await click(desktop, "解除屏蔽");
    await desktop.getByText("屏蔽此咨询", { exact: true }).waitFor();
    await buyer.reload();
    await chooseMarketSection(buyer, "消息");
    await click(buyer, "商品咨询");
    await buyer.locator(".thread").filter({ hasText: title }).click();
    await buyer
      .locator(".bubble")
      .filter({ hasText: "在的，可以咨询" })
      .waitFor();
    await click(goods, "编辑");
    await goods.locator("dialog select").selectOption("0");
    await click(goods, "保存");
    const listing = goods.locator(".account-card").filter({ hasText: title });
    await listing.getByText("RPG", { exact: true }).first().waitFor();
    await listing.getByText("已下架", { exact: true }).waitFor();
    await click(buyer, "刷新");
    await buyer.getByText("商品已下架或会话不可发送").waitFor();
    assert.ok(await buyer.getByLabel("咨询消息").isDisabled());
    assert.deepEqual(errors, []);
    console.log(
      "Chrome: single-site messages, contacts, groups, buyer and seller, block, reload, read-only and mobile checks passed",
    );
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e.message.slice(0, 450));
  process.exitCode = 1;
});
