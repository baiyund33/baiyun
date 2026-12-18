const ports = require("../../tools/market-local/ports.cjs")(true);
// 只在独立测试库运行，会创建测试用户和商品。
const assert = require("node:assert/strict");
const { randomBytes } = require("node:crypto");
const url = `http://127.0.0.1:${ports.account}/api`;
const users = `http://127.0.0.1:${ports.user}/api/user`;
const market = url + "/game-account-info";
let checks = 0;
async function call(
  path,
  token,
  data,
  code = 200,
  method = data ? "POST" : "GET",
) {
  const headers = { "Content-Type": "application/json" };
  if (token) headers.Authorization = "Bearer " + token;
  const res = await fetch(path, {
    headers,
    method,
    body: data ? JSON.stringify(data) : undefined,
  });
  assert.equal(res.status, code, method + " " + path);
  checks++;
  if (code === 200) return res.json();
}
async function login(name) {
  const form = {
    name,
    phone: "19" + String(Date.now()).slice(-9),
    password: randomBytes(18).toString("hex"),
  };
  await call(users + "/register", null, form);
  return call(users + "/login", null, form);
}
async function main() {
  const a = await login("卖家"),
    b = await login("买家");
  const A = a.accessToken,
    B = b.accessToken;
  const category = "RPG" + a.id;
  const body = {
    gameCategory: category,
    accountDesc: "60级角色",
    price: 199.01,
    brights: ["限定外观"],
    sellerId: b.id,
    status: 2,
    collectNum: 98,
  };
  await call(market, null, body, 401);
  await call(market, "invalid", body, 401);
  for (const price of [0, -1, 0.001, "1.000000000000001"])
    await call(market, A, { ...body, price }, 400);
  await call(market, A, { ...body, brights: [] }, 400);
  await call(market, A, { ...body, screenshots: ["javascript:alert(0)"] }, 400);
  const { id } = await call(market, A, body);
  const path = market + "/" + id;
  const detail = await call(path);
  assert.equal(detail.sellerId, a.id);
  assert.equal(detail.createUserInfo, "卖家");
  assert.equal(detail.price, 199.01);
  assert.equal(detail.status, 1);
  assert.equal(detail.collectNum, 0);
  const filter =
    "?gameCategory=" +
    category +
    "&accountDesc=60&beginPrice=199&endPrice=199.01";
  assert.equal((await call(market + "/list" + filter)).list[0].id, id);
  const empty = await call(market + "/page" + filter + "&pageNo=2");
  assert.deepEqual(empty, { total: 1, pages: 1, list: [] });
  await call(market + "/page?pageSize=101", null, null, 400);
  await call(market + "/list?sortBy=bad", null, null, 400);
  await call(path, B, { ...body, status: 0 }, 404, "PUT");
  await call(path, B, null, 404, "DELETE");
  await call(path, A, body, 400, "PUT");
  const save = (saved) => call(url + "/remark", B, { bizId: id, saved });
  await Promise.all([save(true), save(true), save(true)]);
  assert.equal((await call(path)).collectNum, 1);
  assert.deepEqual(await call(url + "/remark/list?bizIds=" + id, B), [id]);
  assert.equal((await call(url + "/remark/my", B))[0].id, id);
  await save(false);
  await save(false);
  assert.equal((await call(path)).collectNum, 0);
  await call(path, A, { ...body, status: 0 }, 200, "PUT");
  await call(path, null, null, 404);
  assert.equal((await call(market + "/my", A))[0].status, 0);
  assert.deepEqual(await call(market + "/my", B), []);
  await call(url + "/remark", B, { bizId: id, saved: true }, 404);
  await call(path, A, { ...body, status: 1, price: "0.01" }, 200, "PUT");
  assert.equal((await call(path)).price, 0.01);
  await call(path, A, null, 200, "DELETE");
  await call(path, null, null, 404);
  const priceIds = [];
  for (const price of [299.99, 9.99])
    priceIds.push((await call(market, A, { ...body, price })).id);
  const sorted = await call(
    market + "/list?gameCategory=" + category + "&sortBy=price&isAsc=true",
  );
  assert.deepEqual(
    sorted.list.map((x) => x.id),
    priceIds.slice().reverse(),
  );
  for (const key of priceIds)
    await call(market + "/" + key, A, null, 200, "DELETE");
  console.log(checks + " HTTP checks passed");
}
main().catch((e) => {
  console.error(e.message);
  process.exitCode = 1;
});
