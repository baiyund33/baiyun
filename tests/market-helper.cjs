const ports = require("../tools/market-local/ports.cjs")(true);
// 仅运行于启动器的隔离测试库，禁止读取体验或生产登录资料。
const assert = require("node:assert/strict");
const { randomBytes } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const folder = path.join(process.env.LOCALAPPDATA, "BaiyunMarket", "test");
const admin = JSON.parse(
  fs.readFileSync(path.join(folder, "promotion-admin.json"), "utf8"),
);
const origin = `http://127.0.0.1:${ports.market}`;
let checks = 0;
async function http(
  user,
  route,
  data,
  expected = 200,
  method = data ? "POST" : "GET",
) {
  const headers = { "Content-Type": "application/json" };
  if (user) headers.Authorization = "Bearer " + user.accessToken;
  const res = await fetch(origin + "/api" + route, {
    method,
    headers,
    body: data ? JSON.stringify(data) : undefined,
  });
  checks++;
  if (![expected].flat().includes(res.status)) {
    const msg = await res.json().catch(() => ({}));
    throw Error(
      method + " " + route + " HTTP " + res.status + " " + (msg.message || ""),
    );
  }
  if (res.status === 200) return res.json();
  return res.status;
}
const login = (profile) => http(null, "/user/login", profile);
async function fresh(name) {
  const p = {
    name,
    phone:
      "13" +
      randomBytes(4).readUInt32BE().toString().padStart(10, "0").slice(-9),
    password: randomBytes(16).toString("hex"),
  };
  await http(null, "/user/register", p);
  return { profile: p, user: await login(p) };
}
const now = () => Math.floor(Date.now() / 1000);
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
module.exports = {
  admin,
  origin,
  http,
  login,
  fresh,
  now,
  wait,
  count: () => checks,
};
