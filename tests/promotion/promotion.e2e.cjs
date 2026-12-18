const assert = require("node:assert/strict");
const {
  admin,
  origin,
  http,
  login,
  fresh,
  now,
  wait,
  count,
} = require("../market-helper.cjs");
async function main() {
  const op = await login(admin);
  const { profile: buyer, user: b } = await fresh("领券买家");
  const { user: s } = await fresh("发券测试卖家");
  const other = (await fresh("普通用户")).user;
  const label = "优惠" + b.id;
  const draft = {
    name: label,
    discountType: 4,
    thresholdAmount: 10000,
    discountValue: 2000,
    maxDiscountAmount: 0,
    totalNum: 10,
    userLimit: 1,
    obtainWay: 1,
    scopes: ["RPG"],
  };
  const save = async (over = {}) =>
    (await http(op, "/coupons", { ...draft, ...over })).id;
  const view = (id) => http(op, "/coupons/" + id);
  const issue = (id, extra = {}, expect = 200) =>
    http(
      op,
      "/coupons/issue",
      { id, issueEndTime: now() + 3600, termDays: 2, ...extra },
      expect,
      "PUT",
    );
  const pause = (id) => http(op, "/coupons/" + id + "/pause", null, 200, "PUT");
  const claim = (u, id, status = 200) =>
    http(u, "/user-coupons/" + id + "/receive", null, status, "POST");
  const wallet = (u) => http(u, "/user-coupons/page?pageSize=100");
  const codes = (id) => http(op, "/codes/page?couponId=" + id);
  const exchange = (user, code, status = 200) =>
    http(user, "/user-coupons/exchange", { code }, status);
  const live = async (over, term) => {
    const id = await save(over);
    await issue(id, term);
    return id;
  };
  await http(null, "/coupons/list", null, 401);
  await http(b, "/coupons", { ...draft, actorId: op.id }, 403);
  await http(b, "/coupons/page", null, 403);
  await http(b, "/codes/page?couponId=1", null, 403);
  await http(
    op,
    "/coupons",
    { ...draft, discountType: 1, thresholdAmount: 0 },
    400,
  );
  await http(
    op,
    "/coupons",
    { ...draft, discountType: 2, discountValue: 100 },
    400,
  );
  await http(op, "/coupons", { ...draft, scopes: ["RPG", " RPG "] }, 400);
  const deleted = await save();
  await http(op, "/coupons/" + deleted, null, 200, "DELETE");
  await http(op, "/coupons/" + deleted, null, 404);
  const id = await save();
  assert.equal((await view(id)).status, 1);
  await claim(b, id, 409);
  await http(
    op,
    "/coupons/" + id,
    { ...draft, name: label + "编辑" },
    200,
    "PUT",
  );
  assert.equal((await view(id)).name, label + "编辑");
  await issue(id, { termDays: 0 }, 400);
  await issue(id, { issueEndTime: now() - 1 }, 409);
  await issue(id);
  await issue(id, {}, 409);
  await http(op, "/coupons/" + id, draft, 409, "PUT");
  await http(op, "/coupons/" + id, null, 409, "DELETE");
  await pause(id);
  assert.equal((await view(id)).status, 5);
  await claim(b, id, 409);
  await http(op, "/coupons/issue", { id, issueEndTime: 0 }, 200, "PUT");
  assert.equal((await view(id)).status, 3);
  const center = await http(b, "/coupons/list?pageSize=100");
  assert.equal(center.admin, false);
  assert.ok(center.list.some((row) => row.id === id));
  const one = (await claim(b, id)).id;
  await claim(b, id, 409);
  await pause(id);
  assert.equal((await wallet(b)).list[0].useStatus, 1);
  const rateId = await live({
    discountType: 2,
    discountValue: 80,
    thresholdAmount: 0,
    maxDiscountAmount: 5000,
    scopes: [],
  });
  const rate = (await claim(b, rateId)).id;
  const product = {
    gameCategory: "RPG",
    accountDesc: "优惠试算" + label,
    price: "199.99",
    brights: ["稀有"],
  };
  const { id: accountId } = await http(s, "/game-account-info", product);
  const { id: diff } = await http(s, "/game-account-info", {
    ...product,
    gameCategory: "FPS",
  });
  const options = (u) =>
    http(u, "/user-coupons/available", {
      accountId,
      price: 1,
      gameCategory: "FPS",
    });
  const quote = (u, ids, expected = 200) =>
    http(
      u,
      "/user-coupons/discount",
      { accountId, userCouponIds: ids },
      expected,
    );
  const auto = await options(b);
  assert.equal(auto.best.originalFen, 19999);
  assert.deepEqual(auto.best.userCouponIds, [rate, one]);
  assert.equal(auto.best.discountFen, 5999);
  assert.equal(auto.best.payableFen, 14000);
  assert.equal((await quote(b, [one, rate])).best.payableFen, 14400);
  assert.equal((await options(other)).best.discountFen, 0);
  await quote(other, [rate], 409);
  await quote(b, [one, one], 409);
  await quote(b, [one, rate, rate], 400);
  await http(
    b,
    "/user-coupons/discount",
    { accountId: diff, userCouponIds: [one] },
    409,
  );
  const per = await live({
    discountType: 1,
    discountValue: 500,
    thresholdAmount: 5000,
    maxDiscountAmount: 1200,
  });
  assert.equal(
    (await quote(b, [(await claim(b, per)).id])).best.discountFen,
    1200,
  );
  const direct = await live({
    discountType: 3,
    discountValue: 25000,
    thresholdAmount: 0,
  });
  assert.equal(
    (await quote(b, [(await claim(b, direct)).id])).best.payableFen,
    0,
  );
  await http(s, "/game-account-info/" + diff, null, 200, "DELETE");
  await http(b, "/user-coupons/available", { accountId: diff }, 404);
  const fixed = await live(
    {},
    { termBeginTime: now() + 100, termEndTime: now() + 5000, termDays: 0 },
  );
  const future = await claim(b, fixed);
  assert.equal((await wallet(b)).list[0].useStatus, 0);
  await quote(b, [future.id], 409);
  const later = await live({}, { issueBeginTime: now() + 300 });
  assert.equal((await view(later)).status, 2);
  await claim(b, later, 409);
  const coded = await live({ obtainWay: 2, totalNum: 3 });
  await claim(b, coded, 409);
  assert.equal(
    (await http(b, "/coupons/list?pageSize=100")).list.some(
      (c) => c.id === coded,
    ),
    false,
  );
  const batch = await codes(coded);
  assert.equal(batch.list.length, 3);
  const [c1, c2, c3] = batch.list.map((v) => v.code);
  await exchange(b, c1 + "A", 400);
  await http(b, "/user-coupons/check", { code: c1 });
  await pause(coded);
  await exchange(b, c1, 409);
  await http(op, "/coupons/issue", { id: coded, issueEndTime: 0 }, 200, "PUT");
  await exchange(b, c1.toLowerCase());
  await exchange(b, c2, 409);
  await exchange(other, c2);
  const duplicate = await Promise.all(
    Array.from({ length: 16 }, () => exchange(s, c3, [200, 409])),
  );
  assert.equal(duplicate.filter((v) => v.id).length, 1);
  assert.ok((await codes(coded)).list.every((v) => v.redeemed && !v.code));
  const limited = await live({ totalNum: 100, userLimit: 2 });
  const raced = await Promise.all(
    Array.from({ length: 24 }, () => claim(b, limited, [200, 409])),
  );
  assert.equal(raced.filter((v) => v.id).length, 2);
  assert.equal((await view(limited)).issueNum, 2);
  const scarce = await live({ totalNum: 3, userLimit: 1 });
  const group = [];
  for (let i = 0; i < 8; i++) group.push((await fresh("并发用户")).user);
  const claims = await Promise.all(
    group.map((user) => claim(user, scarce, [200, 409])),
  );
  assert.equal(claims.filter((v) => v.id).length, 3);
  const issued = await view(scarce);
  assert.equal(issued.issueNum, 3);
  assert.equal(issued.status, 4);
  const wallets = await Promise.all(group.map(wallet));
  assert.equal(
    wallets.flatMap((w) => w.list).filter((v) => v.id === scarce).length,
    3,
  );
  const start = now() + 2,
    end = start + 3;
  const timed = await live(
    {},
    {
      issueBeginTime: start,
      issueEndTime: end,
      termDays: 0,
      termBeginTime: start,
      termEndTime: end,
    },
  );
  await claim(b, timed, 409);
  await wait(start * 1000 - Date.now() + 100);
  const expiring = await claim(b, timed);
  await wait(end * 1000 - Date.now() + 100);
  assert.equal((await view(timed)).status, 4);
  await claim(other, timed, 409);
  assert.equal((await wallet(b)).list[0].useStatus, 3);
  await quote(b, [expiring.id], 409);
  console.log(
    count() +
      " promotion HTTP checks passed; stock 3/8, per-user 2/24, code 1/16",
  );
  if (process.argv.includes("--browser"))
    await require("./promotion.browser.cjs")({
      admin,
      buyer,
      origin,
      title: product.accountDesc,
    });
  await http(s, "/game-account-info/" + accountId, null, 200, "DELETE");
}
main().catch((e) => {
  console.error(
    e.message.slice(0, 280),
    e.stack?.split("\n").find((s) => s.includes("promotion.e2e.cjs:")),
  );
  process.exitCode = 1;
});
