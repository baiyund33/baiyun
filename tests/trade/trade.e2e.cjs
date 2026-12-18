const ports = require("../../tools/market-local/ports.cjs")(true);
const assert = require("node:assert/strict");
const { randomUUID } = require("node:crypto");
const { once } = require("node:events");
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
const WebSocket = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("ws");
const sockets = [];
async function watch(user, scope = "") {
  const ws = new WebSocket(
    `ws://127.0.0.1:${ports.market}/ws` + scope,
    ["baiyun", user.accessToken],
    { origin },
  );
  sockets.push(ws);
  const seen = [];
  ws.on("message", (d) => {
    const msg = JSON.parse(d);
    if (msg.type === "order") seen.push(msg);
  });
  await once(ws, "open");
  return seen;
}
async function main() {
  const op = await login(admin);
  const { user: b, profile: buyer } = await fresh("交易买家"),
    { user: s, profile: seller } = await fresh("交易卖家"),
    { user: x } = await fresh("交易路人");
  const buyerEvents = await watch(b, "?scope=inquiry"),
    sellerEvents = await watch(s),
    otherEvents = await watch(x);
  const item = {
    accountDesc: "交易" + b.id,
    gameCategory: "RPG",
    price: "100.00",
    brights: ["初始"],
  };
  const publish = async (extra = {}) =>
    (await http(s, "/game-account-info", { ...item, ...extra })).id;
  const issue = async (fixed = false) => {
    const { id } = await http(op, "/coupons", {
      name: "交易券" + b.id,
      discountType: 3,
      discountValue: 500,
      totalNum: 2,
      userLimit: 1,
      obtainWay: 1,
      scopes: ["RPG"],
    });
    const end = now() + (fixed ? 6 : 3600);
    await http(
      op,
      "/coupons/issue",
      {
        id,
        issueEndTime: end,
        ...(fixed
          ? { termBeginTime: now() - 1, termEndTime: end }
          : { termDays: 1 }),
      },
      200,
      "PUT",
    );
    return (
      await http(b, "/user-coupons/" + id + "/receive", null, 200, "POST")
    ).id;
  };
  const wallet = async (id) =>
    (await http(b, "/user-coupons/page")).list.find(
      (c) => c.userCouponId === id,
    ).useStatus;
  const body = (accountId, userCouponIds = []) => ({
    accountId,
    userCouponIds,
    expectedFen: 10000 - 500 * userCouponIds.length,
    originalFen: 10000,
    requestId: randomUUID(),
  });
  const create = (u, data, status = 200) => http(u, "/orders", data, status);
  const act = (u, id, action, status = 200) =>
    http(u, "/orders/" + id + "/action", { action }, status);
  const history = async (u, id) =>
    (await http(u, "/orders/notices?id=" + id)).list;
  const read = async (u, id) => (await http(u, "/orders?id=" + id)).list;
  const a = await publish(),
    other = await publish(),
    coupon = await issue(),
    second = await issue();
  await http(null, "/orders", null, 401);
  await create(s, body(a), 409);
  await create(b, { ...body(a), expectedFen: 1 }, 409);
  await create(b, { ...body(a), originalFen: 10001 }, 409);
  await create(x, body(a, [coupon]), 409);
  await create(b, body(a, [coupon, coupon]), 409);
  const key = body(a, [coupon]);
  const same = await Promise.all(
    Array.from({ length: 8 }, () => create(b, key)),
  );
  const id = same[0].id;
  assert(same.every((o) => o.id === id && o.payableFen === 9500));
  await create(b, { ...key, accountId: other }, 409);
  assert.equal(await wallet(coupon), 4);
  await create(b, body(other, [coupon]), 409);
  await http(s, "/game-account-info/" + a, null, 404, "DELETE");
  await http(s, "/game-account-info/" + a, { ...item, status: 1 }, 404, "PUT");
  assert.deepEqual(await read(x, id), []);
  assert.deepEqual(await history(x, id), []);
  await act(x, id, "pay", 404);
  await act(b, id, "ship", 403);
  await act(s, id, "pay", 403);
  await act(s, id, "ship", 409);
  await act(b, id, "confirm", 409);
  await act(b, id, "timeout", 400);
  await act(b, id, "cancel");
  await act(b, id, "cancel");
  await act(b, id, "pay", 409);
  assert.equal(await wallet(coupon), 1);
  assert.equal((await history(b, id)).length, 2);
  const race = await Promise.all(
    Array.from({ length: 12 }, (_, i) =>
      create(i % 2 ? b : x, body(a), [200, 404, 409]),
    ),
  );
  const winners = race.filter((v) => v.id);
  assert.equal(winners.length, 1);
  const winner = winners[0];
  await act(winner.buyerId === b.id ? b : x, winner.id, "cancel");
  const exp = await issue(true);
  const pending = await create(b, body(a, [exp, coupon]));
  assert.equal(await wallet(coupon), 4);
  await wait(Math.max(0, pending.expiresAt * 1000 - Date.now() + 1500));
  assert.equal((await read(b, pending.id))[0].reason, "timeout");
  await act(b, pending.id, "pay", 409);
  assert.equal(await wallet(coupon), 1);
  assert.equal(await wallet(exp), 3);
  const paid = await create(b, body(a, [coupon, second]));
  assert.equal(paid.payableFen, 9000);
  const pays = await Promise.all(
    Array.from({ length: 12 }, () => act(b, paid.id, "pay")),
  );
  assert(pays.every((v) => v.status === 2 && v.paidAt === pays[0].paidAt));
  assert.equal(await wallet(coupon), 2);
  await act(b, paid.id, "cancel", 409);
  await create(x, body(a), 404);
  await create(b, body(other, [coupon]), 409);
  assert.deepEqual((await act(s, paid.id, "ship")).userCouponIds, []);
  await act(s, paid.id, "ship");
  assert.equal((await act(b, paid.id, "confirm")).status, 4);
  await act(b, paid.id, "confirm");
  const events = await history(s, paid.id);
  assert.deepEqual(
    events.map((n) => n.status),
    [4, 3, 2, 1],
  );
  assert(events.every((n) => n.role === "seller"));
  assert.deepEqual((await read(s, paid.id))[0].userCouponIds, []);
  await wait(300);
  for (const live of [buyerEvents, sellerEvents])
    assert.deepEqual(
      live.filter((e) => e.orderId === paid.id).map((e) => e.id),
      events.map((e) => e.id).reverse(),
    );
  assert.equal(otherEvents.filter((e) => e.orderId !== winner.id).length, 0);
  sockets[1].close();
  await once(sockets[1], "close");
  const offline = await create(b, body(other));
  await act(b, offline.id, "cancel");
  assert.deepEqual(
    (await history(s, offline.id)).map((n) => n.status),
    [5, 1],
  );
  await http(s, "/game-account-info/" + other, null, 200, "DELETE");
  console.log(
    count() +
      " trade HTTP checks passed, single sale 1/12, retries, expiry, coupons, IM push, privacy and offline history",
  );
  if (process.argv.includes("--browser")) {
    const title = "浏览器下单" + b.id;
    await publish({ accountDesc: title });
    await require("./trade.browser.cjs")({ buyer, seller, origin, title });
  }
}
main()
  .catch((e) => {
    console.error(
      e.message.slice(0, 300),
      e.stack?.split("\n").find((l) => l.includes("trade.e2e.cjs:")),
    );
    process.exitCode = 1;
  })
  .finally(() => sockets.forEach((s) => s.terminate()));
