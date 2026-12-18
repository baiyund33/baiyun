import { getSavedSession, request, SESSION_CHANGED_EVENT } from "../api/auth";
import "./orders.css";

type Entry = {
  id: number;
  orderId?: number;
  title: string;
  status: number;
  reason: string;
  createdAt: number;
  buyerId: number;
  role?: string;
  originalFen: number;
  discountFen: number;
  payableFen: number;
  expiresAt: number;
};
const read = (path: string) =>
  request<{ list: Entry[] }>(path, {}, true, "/api/orders");
const states = [
  "",
  "待付款",
  "已付款，待交付",
  "已交付，待确认",
  "交易完成",
  "已取消",
];
const label = (o: Entry) =>
  o.reason === "timeout" ? "已超时关闭" : states[o.status];
const time = (v: number) =>
  new Date(v * 1000).toLocaleString("zh-CN", { hour12: false });
const money = (fen: number) => "¥" + (fen / 100).toFixed(2);
const key = (id: number) => "baiyun-orders-seen-" + id;
function el(tag: string, text = "") {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
}
function button(label: string, fn: () => void) {
  const b = document.createElement("button");
  b.type = "button";
  b.textContent = label;
  b.onclick = fn;
  return b;
}

// 在线事件只用来提醒，实际内容从本人授权的列表读取。
export function watchOrders(uid: number, notify: (active: boolean) => void) {
  let live = true;
  const check = () => {
    if (getSavedSession()?.id !== uid) return;
    read("/notices")
      .then(({ list }) => {
        if (live && getSavedSession()?.id === uid)
          notify(
            !!list.length &&
              list[0].id > Number(localStorage.getItem(key(uid)) || 0),
          );
      })
      .catch(() => {});
  };
  const onEvent = () => notify(true);
  const seen = () => notify(false);
  check();
  window.addEventListener("focus", check);
  window.addEventListener("baiyun-connected", check);
  window.addEventListener("storage", syncSeen);
  function syncSeen(e: StorageEvent) {
    if (e.key === key(uid)) check();
  }
  window.addEventListener("baiyun-order", onEvent);
  window.addEventListener("baiyun-orders-seen", seen);
  return () => {
    live = false;
    window.removeEventListener("storage", syncSeen);
    window.removeEventListener("baiyun-connected", check);
    window.removeEventListener("focus", check);
    window.removeEventListener("baiyun-order", onEvent);
    window.removeEventListener("baiyun-orders-seen", seen);
  };
}

export function openOrders(initial = "buyer", refresh?: () => void) {
  const auth = getSavedSession();
  if (!auth || document.querySelector(".by-orders")) return;
  const uid = auth.id;
  const d = document.createElement("dialog");
  d.className = "by-orders";
  d.setAttribute("aria-label", "交易中心");
  const head = el("header"),
    nav = el("nav"),
    body = el("div"),
    msg = el("p"),
    footer = el("footer");
  msg.setAttribute("role", "status");
  head.append(
    el("h2", "交易中心"),
    button("关闭订单", () => d.close()),
  );
  d.append(
    head,
    nav,
    el("small", "模拟交易 · 不扣真实资金，请勿发送账号密码"),
    msg,
    body,
    footer,
  );
  let tab = initial,
    version = 0,
    busy = false,
    cursors = [0],
    detail = 0;
  const current = () =>
    d.open && getSavedSession()?.accessToken === auth.accessToken;
  function go(next: string, id = 0) {
    if (busy) return;
    tab = next;
    detail = id;
    cursors = [0];
    void load();
  }
  async function action(o: Entry, action: string) {
    if (busy || !current()) return;
    busy = true;
    msg.textContent = "处理中…";
    try {
      await request(
        "/" + o.id + "/action",
        { method: "POST", body: JSON.stringify({ action }) },
        true,
        "/api/orders",
      );
      if (current()) {
        await load();
        refresh?.();
      }
    } catch (e) {
      if (current()) msg.textContent = (e as Error).message;
    } finally {
      busy = false;
    }
  }
  function row(o: Entry) {
    const card = el("article"),
      role = o.role || (o.buyerId === uid ? "buyer" : "seller");
    card.append(
      el(
        "small",
        (role === "buyer" ? "买入" : "卖出") +
          " · #" +
          (o.orderId || o.id) +
          " · " +
          time(o.createdAt),
      ),
      el("strong", label(o)),
      el("h3", o.title),
    );
    if (o.orderId) {
      card.append(button("查看订单", () => go(role, o.orderId)));
    } else {
      card.append(
        el(
          "div",
          "原价 " + money(o.originalFen) + " · 优惠 " + money(o.discountFen),
        ),
        el("b", "订单金额 " + money(o.payableFen)),
      );
      if (o.status === 1)
        card.append(el("small", "付款截止 " + time(o.expiresAt)));
      const bar = el("section");
      if (role === "buyer" && o.status === 1)
        bar.append(
          button("模拟付款", () => action(o, "pay")),
          button("取消订单", () => action(o, "cancel")),
        );
      if (role === "seller" && o.status === 2)
        bar.append(button("模拟交付", () => action(o, "ship")));
      if (role === "buyer" && o.status === 3)
        bar.append(button("确认收货", () => action(o, "confirm")));
      card.append(bar);
    }
    return card;
  }
  async function load() {
    const seq = ++version;
    const notice = tab === "notices";
    const before = cursors[cursors.length - 1];
    msg.textContent = "加载中…";
    nav.replaceChildren();
    for (const [id, name] of [
      ["notices", "订单通知"],
      ["buyer", "我买的"],
      ["seller", "我卖的"],
    ]) {
      const b = button(name, () => go(id));
      b.setAttribute("aria-pressed", String(id === tab));
      nav.append(b);
    }
    nav.append(
      button("刷新", () => {
        if (!busy) void load();
      }),
    );
    try {
      const { list } = await read(
        (notice ? "/notices?" : "?role=" + tab + "&") +
          "before=" +
          before +
          "&id=" +
          detail,
      );
      if (!current() || seq !== version) return;
      body.replaceChildren(...list.map(row));
      footer.replaceChildren();
      msg.textContent = list.length ? "" : notice ? "暂无订单通知" : "暂无订单";
      if (detail) footer.append(button("返回通知", () => go("notices")));
      if (cursors.length > 1)
        footer.append(
          button("上一页", () => {
            cursors.pop();
            void load();
          }),
        );
      if (list.length === 30)
        footer.append(
          button("下一页", () => {
            cursors.push(list[list.length - 1].id);
            void load();
          }),
        );
      if (notice && !before && list.length) {
        localStorage.setItem(key(uid), String(list[0].id));
        window.dispatchEvent(new Event("baiyun-orders-seen"));
      }
    } catch (e) {
      if (seq === version) {
        body.replaceChildren();
        footer.replaceChildren();
        msg.textContent = (e as Error).message;
      }
    }
  }
  const update = () => {
    if (current() && !busy && cursors.length === 1) void load();
  };
  const session = () => {
    if (!current()) d.close();
  };
  d.onclose = () => {
    window.removeEventListener("baiyun-order", update);
    window.removeEventListener("storage", session);
    window.removeEventListener(SESSION_CHANGED_EVENT, session);
    d.remove();
    refresh?.();
  };
  window.addEventListener("storage", session);
  window.addEventListener(SESSION_CHANGED_EVENT, session);
  window.addEventListener("baiyun-order", update);
  document.body.append(d);
  d.showModal();
  void load();
}
