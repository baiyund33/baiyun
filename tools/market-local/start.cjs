// Windows x64 本机体验环境。独立用户、数据库和签名密钥，不加载生产配置。
const { Client } = require("pg");
const fs = require("node:fs");
const path = require("node:path");
const net = require("node:net");
const cp = require("node:child_process");
const { randomBytes } = require("node:crypto");
const { pathToFileURL } = require("node:url");
const wait = require("node:timers/promises").setTimeout;
const full = process.argv.includes("--full");
const browser = process.argv.includes("--browser");
const check = process.argv.includes("--check");
// 自检使用独立端口，避免连接正在运行的体验库。
const ports = require("./ports.cjs")(check);
const root = path.resolve(__dirname, "../..");
const bin = path.join(root, check ? "bin/market-check" : "bin/market-local");
const dir = path.join(
  process.env.LOCALAPPDATA,
  "BaiyunMarket",
  check ? "test" : "demo",
);
const pg = path.join(
  __dirname,
  "node_modules/@embedded-postgres/windows-x64/native/bin",
);
const data = path.join(dir, "data"),
  pass = path.join(dir, "db-password");
const config = (name) => path.join(dir, name + ".yaml");
const secret = randomBytes(40).toString("hex");
const children = [];
let mongoAdmin,
  mongoProc,
  dbStarted = false,
  server,
  stopping = false;
const exec = (cmd, args) =>
  cp.execFileSync(cmd, args, { windowsHide: true, stdio: "ignore" });
const ctl = (...args) =>
  exec(path.join(pg, "pg_ctl.exe"), ["-D", data, "-w", ...args]);
function stop() {
  if (stopping) return;
  stopping = true;
  for (const child of children.reverse()) child.kill();
  if (dbStarted) {
    try {
      ctl("-m", "fast", "stop");
    } catch {
      console.error("请核查本地数据库停止状态", data);
    }
  }
  if (children.length)
    for (const name of ["user-api", "im-ws", "im-rpc", "im-api", "social-api"])
      fs.rmSync(config(name), { force: true });
}
process.on("exit", stop);
let shuttingDown = false;
async function finish(code) {
  if (shuttingDown) return;
  shuttingDown = true;
  if (mongoAdmin && mongoProc?.exitCode === null) {
    try {
      await mongoAdmin
        .db("admin")
        .command(
          { shutdown: 1, force: true, timeoutSecs: 1 },
          { timeoutMS: 5000 },
        );
    } catch {
      /* 正常关机会断开连接 */
    }
    for (let i = 0; i < 50 && mongoProc.exitCode === null; i++) await wait(100);
    await mongoAdmin.close();
  }
  process.exit(code);
}
for (const signal of ["SIGINT", "SIGTERM", "SIGBREAK"])
  process.on(signal, () => finish(0));
async function available(port) {
  await new Promise((resolve, reject) => {
    const probe = net.createServer();
    probe.once("error", () => reject(Error("端口已占用 " + port)));
    probe.listen(port, "127.0.0.1", () => probe.close(resolve));
  });
}
async function launch(name, port, yaml, env) {
  fs.writeFileSync(config(name), yaml + "\nLog:\n  Level: error\n");
  const child = cp.spawn(path.join(bin, name + ".exe"), ["-f", config(name)], {
    windowsHide: true,
    stdio: "ignore",
    env: { ...process.env, ...env },
  });
  children.push(child);
  child.on("exit", () => {
    if (!stopping && !shuttingDown) {
      console.error(name + " 意外退出");
      void finish(1);
    }
  });
  await waitPort(port, name);
}
async function waitPort(port, name) {
  for (let i = 0; i < 150; i++) {
    await wait(100);
    const ok = await new Promise((resolve) => {
      const socket = net.connect(port, "127.0.0.1");
      socket.on("connect", () => {
        socket.destroy();
        resolve(true);
      });
      socket.on("error", () => resolve(false));
    });
    if (ok) return;
  }
  throw Error(name + " 启动超时");
}
async function startMongo() {
  const { MongoClient } = require("mongodb");
  const folder = path.join(dir, "mongo");
  const passFile = path.join(dir, "mongo-password");
  fs.mkdirSync(folder, { recursive: true });
  if (!fs.existsSync(passFile))
    fs.writeFileSync(passFile, randomBytes(32).toString("hex"), { flag: "wx" });
  const password = fs.readFileSync(passFile, "utf8");
  const executable =
    process.env.BAIYUN_LOCAL_MONGOD ||
    path.resolve(dir, "../mongodb-8.0.12/mongod.exe");
  if (!fs.existsSync(executable))
    throw Error("未找到 MongoDB，请设置 BAIYUN_LOCAL_MONGOD");
  const proc = cp.spawn(
    executable,
    [
      "--bind_ip",
      "127.0.0.1",
      "--port",
      String(ports.mongo),
      "--auth",
      "--dbpath",
      folder,
      "--logpath",
      path.join(dir, "mongo.log"),
      "--logappend",
      "--wiredTigerCacheSizeGB",
      "0.25",
    ],
    { stdio: "ignore", windowsHide: true },
  );
  mongoProc = proc;
  children.push(proc);
  proc.on("exit", () => {
    if (!stopping && !shuttingDown) {
      console.error("MongoDB 意外退出");
      process.exit(1);
    }
  });
  await waitPort(ports.mongo, "MongoDB");
  const address = `127.0.0.1:${ports.mongo}`;
  const uri =
    "mongodb://market:" + password + "@" + address + "/?authSource=admin";
  const marker = path.join(folder, "market-initialized");
  const adminFile = path.join(dir, "mongo-admin-password");
  if (!fs.existsSync(adminFile))
    fs.writeFileSync(adminFile, randomBytes(32).toString("hex"), {
      flag: "wx",
    });
  const adminPass = fs.readFileSync(adminFile, "utf8");
  if (!fs.existsSync(marker)) {
    const init = new MongoClient("mongodb://" + address, {
      serverSelectionTimeoutMS: 5000,
    });
    try {
      await init.db("admin").command({
        createUser: "localRunner",
        pwd: adminPass,
        roles: ["userAdminAnyDatabase", "hostManager"],
      });
      fs.writeFileSync(marker, "1");
    } finally {
      await init.close();
    }
  }
  mongoAdmin = new MongoClient(
    "mongodb://localRunner:" + adminPass + "@" + address + "/?authSource=admin",
    { serverSelectionTimeoutMS: 4000 },
  );
  const admin = mongoAdmin.db("admin");
  if (!(await admin.command({ usersInfo: "market" })).users.length) {
    await admin.command({
      createUser: "market",
      pwd: password,
      roles: [{ role: "readWrite", db: "market_im" }],
    });
  }
  const client = new MongoClient(uri, { serverSelectionTimeoutMS: 5000 });
  await client.db("market_im").command({ ping: 1 });
  await client.close();
  return "Mongo:\n  Url: " + uri + "\n  Db: market_im\n";
}
// 只为独立体验库创建专用运营账号，绝不按首个注册用户授予权限。
async function startPromotion(dsn) {
  const file = path.join(dir, "promotion-admin.json");
  const keyFile = path.join(dir, "promotion-code-key");
  const create = !fs.existsSync(file);
  const profile = create
    ? {
        name: "本地营销管理员",
        phone:
          "15" +
          randomBytes(4).readUInt32BE().toString().padStart(10, "0").slice(-9),
        password: randomBytes(18).toString("hex"),
      }
    : JSON.parse(fs.readFileSync(file, "utf8"));
  const auth = async (action) => {
    const res = await fetch(
      `http://127.0.0.1:${ports.user}/api/user/` + action,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(profile),
      },
    );
    if (!res.ok) throw Error("本地营销账号初始化失败");
    return res.json();
  };
  if (create) {
    await auth("register");
    fs.writeFileSync(file, JSON.stringify(profile, null, 2), { flag: "wx" });
  }
  const { id } = await auth("login");
  if (!Number.isSafeInteger(id) || id < 1) throw Error("本地营销身份无效");
  if (!fs.existsSync(keyFile))
    fs.writeFileSync(keyFile, randomBytes(32).toString("hex"), { flag: "wx" });
  await launch(
    "promotion-rpc",
    ports.promoRpc,
    `Name: promotion.rpc\nListenOn: 127.0.0.1:${ports.promoRpc}\nPostgres:\n  MaxOpenConns: 24\nUserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]\nAccountRpc:\n  Endpoints: [127.0.0.1:${ports.accountRpc}]`,
    {
      BAIYUN_PROMOTION_POSTGRES_DSN: dsn,
      BAIYUN_PROMOTION_ADMIN_IDS: String(id),
    },
  );
  await launch(
    "promotion-api",
    ports.promo,
    `Name: promotion-api\nHost: 127.0.0.1\nPort: ${ports.promo}\nMaxBytes: 32768\nMiddlewares:\n  Log: false\nPromotionRpc:\n  Endpoints: [127.0.0.1:${ports.promoRpc}]`,
    {
      BAIYUN_PROMOTION_JWT_SECRET: secret,
      BAIYUN_PROMOTION_CODE_KEY: fs.readFileSync(keyFile, "utf8"),
    },
  );
  process.env.MARKET_PROMOTION_API = `http://127.0.0.1:${ports.promo}`;
  if (!check)
    console.log(
      "本地营销管理员登录资料位于 " + file + "，仅限本机体验，请勿分享。",
    );
}
async function main() {
  process.chdir(root);
  for (const port of [
    ports.pg,
    ports.userRpc,
    ports.user,
    ports.accountRpc,
    ports.account,
    ports.promoRpc,
    ports.promo,
    ports.tradeRpc,
    ports.trade,
    ports.socialRpc,
    ports.ws,
    ports.market,
  ])
    await available(port);
  if (full)
    for (const port of [ports.mongo, ports.imRpc, ports.social, ports.im])
      await available(port);
  fs.mkdirSync(dir, { recursive: true });
  if (!fs.existsSync(path.join(data, "PG_VERSION"))) {
    if (!fs.existsSync(pass))
      fs.writeFileSync(pass, randomBytes(32).toString("hex"), { flag: "wx" });
    exec(path.join(pg, "initdb.exe"), [
      "-D",
      data,
      "-U",
      "postgres",
      "--no-locale",
      "-E",
      "UTF8",
      "-A",
      "scram-sha-256",
      "--pwfile=" + pass,
    ]);
  }
  const password = fs.readFileSync(pass, "utf8");
  const dsn =
    "postgres://postgres:" +
    password +
    `@127.0.0.1:${ports.pg}/postgres?sslmode=disable`;
  ctl(
    "-l",
    path.join(dir, "postgres.log"),
    "-o",
    `-h 127.0.0.1 -p ${ports.pg}`,
    "start",
  );
  dbStarted = true;
  const client = new Client({ connectionString: dsn });
  await client.connect();
  try {
    for (const service of ["user", "account", "promotion", "trade"])
      await client.query(
        fs.readFileSync(
          "apps/" + service + "/rpc/models/" + service + ".sql",
          "utf8",
        ),
      );
    for (const file of [
      "account/rpc/models/inquiry.sql",
      "social/rpc/models/friend.sql",
      "social/rpc/models/friend_request.sql",
      "social/rpc/models/chat_group.sql",
      "social/rpc/models/group_member.sql",
    ]) {
      await client.query(fs.readFileSync("apps/" + file, "utf8"));
    }
  } finally {
    await client.end();
  }
  await launch(
    "user-rpc",
    ports.userRpc,
    `Name: user.rpc\nListenOn: 127.0.0.1:${ports.userRpc}`,
    {
      BAIYUN_USER_POSTGRES_DSN: dsn,
    },
  );
  await launch(
    "user-api",
    ports.user,
    `Name: user-api\nHost: 127.0.0.1\nPort: ${ports.user}\nUserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]\nAuth:\n  AccessSecret: ` +
      secret +
      "\n  AccessExpire: 3600",
    {},
  );
  await launch(
    "account-rpc",
    ports.accountRpc,
    `Name: account.rpc\nListenOn: 127.0.0.1:${ports.accountRpc}\nPostgres:\n  MaxOpenConns: 16\nUserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]`,
    { BAIYUN_ACCOUNT_POSTGRES_DSN: dsn },
  );
  await launch(
    "account-api",
    ports.account,
    `Name: account-api\nHost: 127.0.0.1\nPort: ${ports.account}\nMaxBytes: 65536\nAccountRpc:\n  Endpoints: [127.0.0.1:${ports.accountRpc}]`,
    { BAIYUN_ACCOUNT_JWT_SECRET: secret },
  );
  await startPromotion(dsn);
  await launch(
    "trade-rpc",
    ports.tradeRpc,
    `Name: trade.rpc\nListenOn: 127.0.0.1:${ports.tradeRpc}\nPaySeconds: 900\nPostgres:\n  MaxOpenConns: 24\nUserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]`,
    { BAIYUN_TRADE_POSTGRES_DSN: dsn },
  );
  await launch(
    "trade-api",
    ports.trade,
    `Name: trade-api\nHost: 127.0.0.1\nPort: ${ports.trade}\nMaxBytes: 8192\nMiddlewares:\n  Log: false\nTradeRpc:\n  Endpoints: [127.0.0.1:${ports.tradeRpc}]`,
    { BAIYUN_TRADE_JWT_SECRET: secret },
  );
  process.env.MARKET_TRADE_API = `http://127.0.0.1:${ports.trade}`;
  await launch(
    "social-rpc",
    ports.socialRpc,
    `Name: social.rpc\nListenOn: 127.0.0.1:${ports.socialRpc}\nUserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]`,
    { BAIYUN_SOCIAL_POSTGRES_DSN: dsn },
  );
  let storage = "InquiryOnly: true\n";
  if (full) {
    storage = await startMongo();
    const apiConfig =
      "\nHost: 127.0.0.1\nAuth:\n  AccessSecret: " +
      secret +
      "\n  AccessExpire: 3600\n";
    await launch(
      "social-api",
      ports.social,
      "Name: social-api" +
        apiConfig +
        `Port: ${ports.social}\nSocialRpc:\n  Endpoints: [127.0.0.1:${ports.socialRpc}]`,
      {},
    );
    await launch(
      "im-rpc",
      ports.imRpc,
      `Name: im.rpc\nListenOn: 127.0.0.1:${ports.imRpc}\n` +
        storage +
        `UserRpc:\n  Endpoints: [127.0.0.1:${ports.userRpc}]\nSocialRpc:\n  Endpoints: [127.0.0.1:${ports.socialRpc}]`,
      {},
    );
    await launch(
      "im-api",
      ports.im,
      "Name: im-api" +
        apiConfig +
        `Port: ${ports.im}\nImRpc:\n  Endpoints: [127.0.0.1:${ports.imRpc}]`,
      {},
    );

    process.env.MARKET_IM_API = `http://127.0.0.1:${ports.im}`;
    process.env.MARKET_SOCIAL_API = `http://127.0.0.1:${ports.social}`;
  }
  await launch(
    "im-ws",
    ports.ws,
    `Name: im-ws\nHost: 127.0.0.1\nPort: ${ports.ws}\nTimeout: 0\nAuth:\n  AccessSecret: ` +
      secret +
      `\nAllowedOrigins: ['http://127.0.0.1:${ports.market}']\n` +
      storage +
      `AccountRpc:\n  Endpoints: [127.0.0.1:${ports.accountRpc}]\nSocialRpc:\n  Endpoints: [127.0.0.1:${ports.socialRpc}]`,
    { BAIYUN_IM_TRADE_DSN: dsn },
  );
  if (check) {
    cp.execFileSync(process.execPath, ["tests/account/market.e2e.cjs"], {
      stdio: "inherit",
      windowsHide: true,
    });
  }
  process.env.MARKET_WS = `http://127.0.0.1:${ports.ws}`;
  process.env.MARKET_API = `http://127.0.0.1:${ports.account}`;
  process.env.MARKET_USER_API = `http://127.0.0.1:${ports.user}`;
  process.env.VITE_MARKET_LIGHT = full ? "0" : "1";
  process.chdir("web-market");
  const { createServer } = await import(
    pathToFileURL(path.resolve("node_modules/vite/dist/node/index.js"))
  );
  server = await createServer({ server: { port: ports.market } });
  await server.listen();
  const res = await fetch(
    `http://127.0.0.1:${ports.market}/api/game-account-info/page`,
  );
  if (!res.ok || !Array.isArray((await res.json()).list))
    throw Error("商品代理验证失败");
  console.log(
    `黑曜市场 http://127.0.0.1:${ports.market}/  Ctrl+C 停止。数据目录 ` + dir,
  );
  if (check) {
    const [code] = await require("node:events").once(
      cp.spawn(
        process.execPath,
        [path.join(root, "tests/account/inquiry.e2e.cjs")],
        { cwd: root, stdio: "inherit", windowsHide: true, timeout: 60000 },
      ),
      "exit",
    );
    if (code !== 0) throw Error("inquiry test failed");
    const [promotionCode] = await require("node:events").once(
      cp.spawn(
        process.execPath,
        [
          path.join(root, "tests/promotion/promotion.e2e.cjs"),
          ...(browser ? ["--browser"] : []),
        ],
        { cwd: root, stdio: "inherit", windowsHide: true, timeout: 120000 },
      ),
      "exit",
    );
    if (promotionCode !== 0) throw Error("promotion test failed");
    const [tradeCode] = await require("node:events").once(
      cp.spawn(
        process.execPath,
        [
          path.join(root, "tests/trade/trade.e2e.cjs"),
          ...(browser ? ["--browser"] : []),
        ],
        { cwd: root, stdio: "inherit", windowsHide: true, timeout: 120000 },
      ),
      "exit",
    );
    if (tradeCode !== 0) throw Error("trade test failed");

    if (browser) {
      const [browserCode] = await require("node:events").once(
        cp.spawn(
          process.execPath,
          [path.join(root, "tests/account/inquiry.browser.cjs")],
          { cwd: root, stdio: "inherit", windowsHide: true, timeout: 90000 },
        ),
        "exit",
      );
      if (browserCode !== 0) throw Error("browser failed");
    }

    await server.close();
    await finish(0);
  }
}
main().catch((e) => {
  console.error(
    /^(端口|未找到 MongoDB)/.test(e.message)
      ? e.message
      : "本地启动或检查失败，请核对依赖及 " + dir + " 下的 PostgreSQL 日志",
  );
  console.error(
    e.name,
    e.codeName || e.code || "",
    e.stack
      ?.split("\n")
      .filter((line) => line.includes("start.cjs:"))
      .slice(0, 2),
  );
  void finish(1);
});
