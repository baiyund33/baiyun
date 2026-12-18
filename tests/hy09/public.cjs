// 公网验收不登录真实用户、不创建交易数据。
const assert = require("node:assert/strict");
const { chromium } = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("playwright-core");
const origin = "https://im.heiyao.icu";
async function main() {
  const paths = [
    "/api/social/friends",
    "/api/im/conversations",
    "/api/orders",
    "/api/orders/notices",
    "/api/remark/my",
    "/api/user-coupons/page",
    "/api/inquiries",
    "/api/coupons/list",
    "/ws",
  ];
  for (const path of paths) {
    const res = await fetch(origin + path, {
      redirect: "error",
      signal: AbortSignal.timeout(10000),
    });
    assert.equal(res.status, 401, path);
    await res.body?.cancel();
  }
  const response = await fetch(origin + "/api/game-account-info/page", {
    redirect: "error",
    signal: AbortSignal.timeout(10000),
  });
  assert.equal(response.status, 200);
  const page = await response.json();
  assert(Array.isArray(page.list));
  console.log("public catalog", page.total, "protected routes", paths.length);
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    for (const width of [390, 1366]) {
      const p = await browser.newPage({ viewport: { width, height: 844 } });
      p.setDefaultTimeout(10000);
      const errors = [];
      p.on("pageerror", (e) => errors.push(e.name));
      await p.route("**/*", (route) =>
        new URL(route.request().url()).origin === origin
          ? route.continue()
          : route.abort(),
      );
      const res = await p.goto(origin);
      assert.equal(res.status(), 200);
      assert((await p.title()).includes("黑曜"));
      await p.getByRole("heading", { name: "账号市场", exact: true }).waitFor();
      await p.locator(".brand img").evaluate((img) => img.decode());
      await p.locator(".market-banner img").evaluate((img) => img.decode());
      if (page.total === 0)
        await p.getByText("暂无匹配的账号", { exact: true }).waitFor();
      const button = (name) => p.getByRole("button", { name, exact: true }).first();
      const categoryResponse = p.waitForResponse((res) =>
        new URL(res.url()).searchParams.get("gameCategory") === "王者荣耀",
      );
      await button("王者荣耀").click();
      assert.equal((await categoryResponse).status(), 200);
      assert.equal(await button("王者荣耀").getAttribute("aria-pressed"), "true");
      for (const name of ["登录", "消息", "我的订单", "优惠券"]) {
        await button(name).click();
        await p.getByRole("heading", { name: "登录账号", exact: true }).waitFor();
        assert.equal(p.url(), origin + "/?view=login");
        assert.equal(await p.locator(".auth-stage").isVisible(), width === 1366);
        if (name === "登录") {
          await p.reload();
          await button("登录").click();
          await p.getByRole("alert").getByText("请输入注册手机号").waitFor();
          await button("注册新账号").click();
          await p.locator("#reg-phone").waitFor();
        }
        await p.getByRole("link", { name: "返回黑曜", exact: true }).click();
        await p.getByRole("heading", { name: "账号市场", exact: true }).waitFor();
      }
      assert.equal(p.url(), origin + "/");
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth + 1,
        ),
      );
      assert.deepEqual(errors, []);
      console.log(
        "Chrome",
        width,
        "home, login gates and responsive layout OK",
      );
      await p.close();
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e.name, e.message.slice(0, 240));
  process.exitCode = 1;
});
