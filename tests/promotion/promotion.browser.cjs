const { chromium } = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("playwright-core");
const assert = require("node:assert/strict");
const chooseMarketSection = require("../market-navigation.cjs");
const button = (page, name) => page.getByRole("button", { name, exact: true });
const click = (page, name) => button(page, name).first().click();
async function login(page, origin, user) {
  await page.goto(origin);
  await click(page, "登录");
  await page.getByRole("heading", { name: "登录账号" }).waitFor();
  assert.equal(page.url(), origin + "/?view=login");
  await page.getByLabel("手机号", { exact: true }).fill(user.phone);
  await page.getByLabel("密码", { exact: true }).fill(user.password);
  await click(page, "登录");
  await page.getByText(user.name + " · 退出").waitFor();
  assert.equal(page.url(), origin + "/");
  await chooseMarketSection(page, "优惠券");
}
module.exports = async ({ origin, admin, buyer, title }) => {
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    const seller = await browser.newPage();
    const customer = await browser.newPage({
      viewport: { width: 390, height: 844 },
    });
    const errors = [];
    for (const p of [seller, customer]) {
      p.setDefaultTimeout(7500);
      p.on("pageerror", (e) => errors.push(e.stack?.slice(0, 200) || e.name));
    }
    await login(seller, origin, admin);
    await click(seller, "活动管理");
    const create = async (name, way) => {
      await click(seller, "新建优惠券");
      await seller.getByLabel("券名").fill(name);
      await seller.getByLabel("领取方式").selectOption(way);
      await seller.getByLabel("发放总量").fill("2");
      await click(seller, "保存草稿");
      const row = seller.locator("section.ticket").filter({ hasText: name });
      await click(row, "发放");
      await click(seller, "确认发放");
      await row.getByText("发放中", { exact: true }).waitFor();
      return row;
    };
    const pub = "浏览器公开券" + Date.now(),
      coded = "浏览器兑换券" + Date.now();
    const publicRow = await create(pub, "1");
    await click(publicRow, "暂停");
    await click(publicRow, "恢复");
    await publicRow.getByText("发放中", { exact: true }).waitFor();
    const codedRow = await create(coded, "2");
    await click(codedRow, "查看兑换码");
    const code = await seller.locator(".ticket code").first().innerText();
    await login(customer, origin, buyer);
    const ticket = customer.locator("section.ticket").filter({ hasText: pub });
    await click(ticket, "立即领取");
    await customer.getByText("已领取 · " + pub).waitFor();
    await customer.getByLabel("兑换码", { exact: true }).fill(code);
    await click(customer, "检查");
    await customer.getByText("目前可兑换，尚未占用库存").waitFor();
    await click(customer, "兑换");
    await customer.getByText("兑换成功，已放入券包").waitFor();
    await customer
      .locator("section.ticket")
      .filter({ hasText: coded })
      .waitFor();
    assert.equal(await button(customer, "活动管理").count(), 0);
    assert.ok(
      await customer
        .locator(".promo")
        .evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
    );
    await click(customer, "关闭优惠券");
    await customer.getByRole("link", { name: "浏览在售账号", exact: true }).click();
    await customer.getByLabel("关键词").fill(title);
    await click(customer, "搜索");
    await customer.getByText(title, { exact: true }).first().waitFor();
    await click(customer, "查看详情 →");
    await click(customer, "领券与优惠试算");
    await customer.getByText("预计支付 ¥0.00", { exact: true }).waitFor();
    await customer
      .locator("label.choice")
      .filter({ hasText: pub })
      .locator("input")
      .check();
    await click(customer, "按选择试算");
    await customer.getByText("预计支付 ¥189.99", { exact: true }).waitFor();
    await click(customer, "不用券");
    await customer.getByText("预计支付 ¥199.99", { exact: true }).waitFor();
    await click(customer, "恢复最优方案");
    await customer.getByText("预计支付 ¥0.00", { exact: true }).waitFor();
    await click(customer, "关闭优惠券");
    await customer.getByText("账号详情", { exact: true }).waitFor();
    assert.deepEqual(errors, []);
    console.log(
      "Chrome promotion: issue, pause, resume, claim, exchange, wallet, mobile and quote passed",
    );
  } finally {
    await browser.close();
  }
};
