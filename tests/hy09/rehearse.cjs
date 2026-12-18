// 只创建本机临时集群。不读取环境中的目标 DSN，不执行旧 SQL。
const assert = require("node:assert/strict");
const fs = require("node:fs"),
  path = require("node:path"),
  os = require("node:os");
const { randomBytes } = require("node:crypto");
const cp = require("node:child_process");
const root = path.resolve(__dirname, "../..");
const deps = path.join(root, "tools/market-local/node_modules");
const { Client } = require(path.join(deps, "pg"));
const pg = path.join(deps, "@embedded-postgres/windows-x64/native/bin");
const migrate = path.join(root, "bin/hy09/hy-migrate.exe");
const read = (f) => fs.readFileSync(f, "utf8").replace(/^\uFEFF/, "");
function rows(dir, file, table, fields) {
  const start = "INSERT INTO " + table + " (" + fields + ") VALUES (";
  const count = fields.split(", ").length;
  return read(path.join(dir, file + ".sql"))
    .trim()
    .split(/\r?\n/)
    .map((line, i) => {
      const fail = () => {
        throw Error(file + " invalid row " + (i + 1));
      };
      if (!line.startsWith(start) || !line.endsWith(");")) fail();
      const values = [],
        s = line.slice(start.length, -2);
      const literal = /(?:'((?:[^'\\]|'')*)'|(-?\d+(?:\.\d+)?))(, |$)/y;
      while (literal.lastIndex < s.length) {
        const m = literal.exec(s);
        if (!m) fail();
        values.push(m[1] === undefined ? m[2] : m[1].replaceAll("''", "'"));
        if (!m[3]) break;
      }
      if (values.length !== count || s.endsWith(", ")) fail();
      return values;
    });
}
async function legacy(db, dir) {
  const users = rows(
    dir,
    "user",
    "hy_user.user",
    "id, username, password, phone, email, status, create_time, update_time, balance",
  );
  const items = rows(
    dir,
    "game_account_info",
    "hy_account.game_account_info",
    "id, game_screenshot, price, status, account_desc, game_category, collect_num, create_user_id, create_time, update_time, isAD",
  );
  const highlights = rows(
    dir,
    "game_account_bright",
    "hy_account.game_account_bright",
    "id, first_bright, second_bright, third_bright, fourth_bright, fifth_bright, sixth_bright, account_id",
  );
  const tags = new Map(highlights.map((x) => [x[7], x.slice(1, 7)]));
  const status = new Map(users.map((u) => [u[0], u[5]]));
  assert.equal(tags.size, items.length);
  assert.equal(tags.size, highlights.length);
  assert.equal(status.size, users.length);
  await db.query("BEGIN");
  try {
    await db.query("SET LOCAL TIME ZONE 'Asia/Shanghai'");
    // 不让演练用户与 IM 身份混用。所有登录凭据置空，原始导出不离开本机。
    await db.query(
      'CREATE TEMP TABLE trial_user (LIKE public."user" INCLUDING CONSTRAINTS INCLUDING INDEXES); CREATE TEMP TABLE trial_account (LIKE market_account INCLUDING CONSTRAINTS INCLUDING INDEXES)',
    );
    for (const [
      id,
      name,
      hash,
      phone,
      email,
      state,
      created,
      updated,
      balance,
    ] of users) {
      assert(
        /^[123]$/.test(state) &&
          /^\$2[aby]\$\d\d\$/.test(hash) &&
          /^1\d{10}$/.test(phone) &&
          /^-?\d+\.\d{2}$/.test(balance),
      );
      await db.query(
        "INSERT INTO trial_user(id,name,phone,password_hash,created_at,updated_at) VALUES($1,$2,$3,'',$4,$5)",
        [id, name, phone, created, updated],
      );
    }
    let expected = 0n,
      held = 0;
    for (const [
      id,
      image,
      price,
      state,
      desc,
      category,
      collect,
      seller,
      created,
      updated,
      ad,
    ] of items) {
      assert(
        status.has(seller) &&
          tags.has(id) &&
          /^\d+\.\d{2}$/.test(price) &&
          /^[0-3]$/.test(state) &&
          /^\d+$/.test(collect) &&
          /^[01]$/.test(ad),
      );
      const images = image.split(",");
      assert(images.every((img) => new URL(img).protocol === "https:"));
      const fen = BigInt(price.replace(".", ""));
      expected += fen;
      const visible = status.get(seller) === "1";
      if (!visible) held++;
      const res = await db.query(
        "INSERT INTO trial_account(id,seller_id,game_category,account_desc,price_fen,screenshots,brights,status,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING seller_id,brights,price_fen",
        [
          id,
          seller,
          category,
          desc,
          fen.toString(),
          JSON.stringify(images),
          JSON.stringify(tags.get(id)),
          visible ? state : 3,
          updated,
        ],
      );
      assert.equal(res.rows[0].seller_id, seller);
      assert.deepEqual(res.rows[0].brights, tags.get(id));
      assert.equal(res.rows[0].price_fen, fen.toString());
    }
    const got = (
      await db.query(
        "SELECT count(*) AS n,sum(price_fen) AS amount,count(*) FILTER (WHERE status=1) AS visible FROM trial_account a JOIN trial_user u ON a.seller_id=u.id",
      )
    ).rows[0];
    assert.equal(Number(got.n), items.length);
    assert.equal(BigInt(got.amount), expected);
    console.log("local-only trial", {
      users: users.length,
      disabled: users.filter((x) => x[5] !== "1").length,
      balances: users.filter((x) => Number(x[8]) !== 0).length,
      products: items.length,
      highlights: tags.size,
      held,
      visible: Number(got.visible),
      oldCounts: items.filter((x) => Number(x[6]) > 0).length,
    });
  } finally {
    await db.query("ROLLBACK");
  }
  assert.equal(
    (
      await db.query(
        "SELECT to_regclass('trial_user') is null and to_regclass('trial_account') is null AS ok",
      )
    ).rows[0].ok,
    true,
  );
}
async function main() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "hy09-"));
  const pass = path.join(dir, "pass"),
    data = path.join(dir, "db"),
    password = randomBytes(24).toString("hex");
  const port = 45471;
  const tools = (exe, ...args) =>
    cp.execFileSync(path.join(pg, exe + ".exe"), ["-D", data, ...args], {
      windowsHide: true,
      stdio: "ignore",
    });
  let running = false,
    db;
  const client = async (database = "postgres") => {
    const c = new Client({
      host: "127.0.0.1",
      port,
      user: "postgres",
      password,
      database,
    });
    await c.connect();
    return c;
  };
  const ddl = (f) => db.query(read(path.join(root, "apps", f)));
  const run = (apply = false, expected = true, database = "postgres") => {
    const result = cp.spawnSync(
      migrate,
      ["-database", database, ...(apply ? ["-apply"] : [])],
      {
        cwd: root,
        windowsHide: true,
        encoding: "utf8",
        env: {
          ...process.env,
          HY09_POSTGRES_DSN:
            "postgres://postgres:" +
            password +
            "@127.0.0.1:" +
            port +
            "/postgres?sslmode=disable",
        },
      },
    );
    if (expected && result.status !== 0)
      throw Error("migration failed " + result.stderr);
    assert.equal(result.status === 0, expected);
    if (expected) console.log(result.stdout.trim());
  };
  const snapshot = async () => {
    const all = [];
    for (const t of [
      "user",
      "friend",
      "friend_request",
      "chat_group",
      "group_member",
    ]) {
      all.push((await db.query('SELECT * FROM "' + t + '" ORDER BY id')).rows);
    }
    return JSON.stringify(all);
  };
  try {
    fs.writeFileSync(pass, password, { flag: "wx" });
    tools(
      "initdb",
      "-U",
      "postgres",
      "--no-locale",
      "-E",
      "UTF8",
      "-A",
      "scram-sha-256",
      "--pwfile=" + pass,
    );
    tools(
      "pg_ctl",
      "-l",
      path.join(dir, "pg.log"),
      "-o",
      "-h 127.0.0.1 -p " + port,
      "-w",
      "start",
    );
    running = true;
    db = await client();
    await ddl("user/rpc/models/user.sql");
    for (const t of ["friend", "friend_request", "chat_group", "group_member"])
      await ddl("social/rpc/models/" + t + ".sql");
    await db.query(`INSERT INTO "user"(name,phone) VALUES ('legacy-a','test-a'),('legacy-b','test-b');
 INSERT INTO friend(user_id,friend_user_id) VALUES(1,2),(2,1);
 INSERT INTO friend_request(from_user_id,to_user_id) VALUES(1,2);
 INSERT INTO chat_group(name,owner_user_id) VALUES('original',1);
 INSERT INTO group_member(group_id,user_id) VALUES(1,1),(1,2)`);
    const original = await snapshot();
    await db.end();
    db = await client("template1");
    await db.query("CREATE DATABASE baseline TEMPLATE postgres");
    await db.end();
    db = await client();
    run(true, false, "wrong_target");
    run();
    assert.equal(
      (await db.query("select to_regclass('hy_schema_versions') is null as ok"))
        .rows[0].ok,
      true,
    );
    await db.query("CREATE TABLE market_saved(test int)");
    run(true, false);
    await db.query("ALTER TABLE market_saved RENAME TO conflict_fixture");
    run(true);
    if (process.argv[2]) await legacy(db, process.argv[2]);
    assert.equal(
      (await db.query("select count(*)::int n from market_account")).rows[0].n,
      0,
    );
    await db.query(
      "INSERT INTO promotion_coupon(name,discount_type,discount_value,total_num,user_limit,obtain_way,creator_id,threshold_amount,max_discount_amount,scopes) VALUES('fixture',3,10,1,1,1,1,0,0,'[]')",
    );
    run(true);
    assert.equal(
      (await db.query("select count(*)::int n from promotion_coupon")).rows[0]
        .n,
      1,
    );
    assert.equal(await snapshot(), original);
    await db.query("CREATE DATABASE restored TEMPLATE baseline");
    await db.end();
    db = await client("restored");
    assert.equal(await snapshot(), original);
    assert.equal(
      (await db.query("select to_regclass('trade_order') is null as ok"))
        .rows[0].ok,
      true,
    );
    console.log(
      "PASS: wrong DB, collision, rollback, idempotent apply, IM equality, baseline restore",
    );
  } finally {
    if (db) await db.end();
    if (running) tools("pg_ctl", "-m", "fast", "-w", "stop");
    // 仅清理本次 mkdtemp 创建的隔离实例。
    if (
      path.dirname(dir) === path.resolve(os.tmpdir()) &&
      path.basename(dir).startsWith("hy09-")
    )
      fs.rmSync(dir, { recursive: true, force: true });
  }
}
main().catch((e) => {
  console.error(
    "hy09 trial failed",
    e.code || e.name,
    e.stack?.split("\n").find((l) => l.includes("rehearse.cjs:")),
  );
  process.exitCode = 1;
});
