const ports = require("../../tools/market-local/ports.cjs")(true);
// 仅供 tools/market-local/start.ps1 -Check 的隔离库使用。
const assert = require("node:assert/strict");
const { once } = require("node:events");
const { randomBytes } = require("node:crypto");
const WebSocket = require("node:module").createRequire(
  require.resolve("../../tools/market-local/package.json"),
)("ws");
const origin = `http://127.0.0.1:${ports.market}`;
const base = origin + "/api";
let count = 0;
const sockets = [];
async function http(
  user,
  path,
  body,
  status = 200,
  method = body ? "POST" : "GET",
) {
  const headers = { "Content-Type": "application/json" };
  if (user) headers.Authorization = "Bearer " + user.accessToken;
  const target = base;
  const res = await fetch(target + path, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });
  assert.equal(
    res.status,
    status,
    method + " " + path + " returned " + res.status,
  );
  count++;
  if (status === 200) return res.json();
}
async function login(name) {
  const body = {
    name,
    phone: "17" + String(Date.now()).slice(-9),
    password: randomBytes(16).toString("hex"),
  };
  await http(null, "/user/register", body);
  return http(null, "/user/login", body);
}
async function connect(user, scope = "") {
  const ws = new WebSocket(
    `ws://127.0.0.1:${ports.market}/ws` + scope,
    ["baiyun", user.accessToken],
    { origin, handshakeTimeout: 4000 },
  );
  sockets.push(ws);
  await once(ws, "open");
  const buffer = [],
    waiting = [];
  ws.on("message", (data) => {
    const value = JSON.parse(data);
    if (waiting.length) waiting.shift()(value);
    else buffer.push(value);
  });
  const read = () =>
    new Promise((resolve, reject) => {
      if (buffer.length) return resolve(buffer.shift());
      const timer = setTimeout(() => reject(Error("WS timeout")), 5000);
      waiting.push((value) => {
        clearTimeout(timer);
        resolve(value);
      });
    });
  return {
    read,
    async send(payload, type = "inquiry") {
      ws.send(JSON.stringify(payload));
      const v = await read();
      assert.equal(v.type, type, v.message || "unexpected WS frame");
      count++;
      return v;
    },
    close: async () => {
      ws.close();
      await once(ws, "close");
    },
  };
}
async function main() {
  const s = await login("卖家"),
    b = await login("买家"),
    x = await login("另一位买家");
  const seller = await connect(s),
    buyer = await connect(b),
    third = await connect(x);
  const product = {
    gameCategory: "HY06",
    accountDesc: "咨询测试",
    brights: ["限定"],
    price: "20.00",
  };
  const goods = "/game-account-info";
  const { id } = await http(s, goods, product);
  const { id: other } = await http(s, goods, product);
  const inbox = "/inquiries",
    hist = inbox + "/history?threadId=";
  const start = {
    inquiryAccountId: id,
    content: "  可以看图吗？  ",
    fromUserId: x.id,
  };
  await http(null, inbox, null, 401);
  await seller.send(start, "error");
  await buyer.send({ ...start, content: "  " }, "error");
  await buyer.send({ ...start, content: "x".repeat(1001) }, "error");
  await buyer.send({ ...start, toUserId: x.id }, "error");
  await buyer.send({ ...start, groupId: 4 }, "error");
  await buyer.send({ ...start, inquiryId: 2 }, "error");
  const reply = await buyer.send(start);
  const tid = reply.threadId;
  assert.equal(reply.delivery, "forwarded");
  const incoming = await seller.read();
  assert.equal(incoming.fromUserId, b.id);
  assert.equal(incoming.toUserId, s.id);
  assert.equal(incoming.content, "可以看图吗？");
  assert.equal(incoming.id, reply.id);
  const direct = await buyer.send(
    { toUserId: s.id, content: "普通私聊" },
    "error",
  );
  assert.match(direct.message, /好友/);
  const msg = { inquiryId: tid, content: "可以" };
  await third.send(msg, "error");
  await http(x, hist + tid, null, 404);
  await http(x, inbox + "/" + tid + "/block", { blocked: true }, 404, "PUT");
  assert.deepEqual(await http(x, inbox), []);
  assert.equal((await http(s, inbox))[0].buyerId, b.id);
  await seller.send(msg);
  assert.equal((await buyer.read()).fromUserId, s.id);
  await buyer.close();
  assert.equal((await seller.send(msg)).delivery, "stored");
  const log = await http(b, hist + tid);
  assert.equal(log.messages.length, 3);
  const before = await http(s, hist + tid + "&before=" + log.messages[1].id);
  assert.deepEqual(
    before.messages.map((m) => m.id),
    [reply.id],
  );
  assert.equal(
    (await http(b, inbox + "/history?accountId=" + id)).thread.id,
    tid,
  );
  const again = await connect(b);
  assert.equal((await again.send(start)).threadId, tid);
  await seller.read();
  const diff = (await again.send({ ...start, inquiryAccountId: other }))
    .threadId;
  await seller.read();
  assert.notEqual(diff, tid);
  const t2 = (await third.send(start)).threadId;
  await seller.read();
  assert.notEqual(t2, tid);
  assert.equal((await http(s, inbox)).length, 3);
  assert.equal((await http(x, hist + t2)).messages.length, 1);
  const block = (blocked) =>
    http(s, inbox + "/" + tid + "/block", { blocked }, 200, "PUT");
  assert.equal((await block(true)).active, false);
  await again.send(start, "error");
  await seller.send(msg, "error");
  await http(b, inbox + "/" + tid + "/block", { blocked: false }, 200, "PUT");
  await again.send(msg, "error");
  assert.equal((await block(false)).active, true);
  await again.send(msg);
  await seller.read();
  await http(s, goods + "/" + id, { ...product, status: 0 }, 200, "PUT");
  await again.send(start, "error");
  await seller.send(msg, "error");
  const frozen = await http(b, hist + tid);
  assert.equal(frozen.thread.active, false);
  assert.equal(frozen.messages.length, 5);
  await http(s, goods + "/" + other, null, 200, "DELETE");
  await again.send({ inquiryId: diff, content: "删除后" }, "error");
  assert.equal((await http(b, hist + diff)).thread.active, false);
  // 单用户跨连接的突发限流，避免瞬间产生大量垃圾咨询。
  const rateUser = await login("限流测试");
  const rateWS = await connect(rateUser);
  const newItem = await http(s, goods, product);
  for (let i = 0; i < 20; i++) {
    await rateWS.send({
      inquiryAccountId: newItem.id,
      content: "限流测试" + i,
    });
    await seller.read();
  }
  const parallel = await connect(rateUser, "?scope=inquiry");
  assert.match(
    (
      await parallel.send(
        { inquiryAccountId: newItem.id, content: "超限" },
        "error",
      )
    ).message,
    /过快/,
  );
  await http(s, goods + "/" + newItem.id, null, 200, "DELETE");
  if (process.env.MARKET_IM_API) {
    assert.deepEqual((await http(b, "/im/messages/" + s.id)).list, []);
    const relation = await http(b, "/social/friend/apply", {
      toUserId: s.id,
      message: "添加好友",
    });
    await http(s, "/social/friend/applications/" + relation.id, { status: 1 });
    const sent = await again.send(
      { toUserId: s.id, content: "普通好友私聊" },
      "chat",
    );
    assert.equal((await seller.read()).id, sent.id);
    const history = await http(s, "/im/messages/" + b.id);
    assert.deepEqual(
      history.list.map((m) => m.content),
      ["普通好友私聊"],
    );
    assert.equal((await http(b, hist + tid)).messages.length, 5);
    const group = (
      await http(s, "/social/groups", { name: "咨询回归", memberIds: [b.id] })
    ).group;
    const groupMessage = await seller.send(
      { groupId: group.id, content: "群聊回归" },
      "group_chat",
    );
    assert.equal((await again.read()).id, groupMessage.id);
    assert.equal(
      (await http(b, "/im/groups/" + group.id + "/messages")).list[0].content,
      "群聊回归",
    );
    await again.close();
    const marketWindow = await connect(b, "?scope=inquiry");
    await marketWindow.send(
      { toUserId: s.id, content: "不能从咨询窗口发普通消息" },
      "error",
    );
    const offline = await seller.send(
      { toUserId: b.id, content: "只有市场在线" },
      "chat",
    );
    assert.equal(offline.delivery, "stored");
    const rejoined = await connect(b);
    await http(s, "/social/friends/" + b.id, null, 200, "DELETE");
    assert.match(
      (await rejoined.send({ toUserId: s.id, content: "解除好友后" }, "error"))
        .message,
      /好友/,
    );
    console.log("Friend, group and isolated history checks passed");
  }
  console.log(count + " inquiry HTTP/WS checks passed");
}
main()
  .catch((e) => {
    console.error(e.message);
    process.exitCode = 1;
  })
  .finally(() => {
    for (const ws of sockets) ws.terminate();
  });
