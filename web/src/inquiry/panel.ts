import { getSavedSession, request, SESSION_CHANGED_EVENT } from "../api/auth";
import "./panel.css";

export type InquiryProduct = { id: number; accountDesc: string; sellerId: number };
type Thread = {
  id: number;
  accountId: number;
  title: string;
  preview: string;
  latestId: number;
  buyerId: number;
  sellerId: number;
  active: boolean;
  blocked: boolean;
};
type Message = {
  id: number;
  threadId: number;
  accountId: number;
  content: string;
  fromUserId: number;
  toUserId: number;
  sentAt: number;
  delivery?: string;
};
type Log = { thread: Thread; messages: Message[] };
const api = <T>(path: string, options: RequestInit = {}) =>
  request<T>(path, options, true, "/api/inquiries");
function socketFor(token: string) {
  const url = new URL("/ws?scope=inquiry", location.href);
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  return new WebSocket(url, ["baiyun", token]);
}
export function watchInquiries(token: string, notify: () => void) {
  let timer = 0,
    closed = false,
    ws: WebSocket | undefined;
  function start() {
    if (closed || getSavedSession()?.accessToken !== token) return;
    ws = socketFor(token);
    ws.onmessage = (e) => {
      if (!closed && JSON.parse(e.data).type === "order") {
        window.dispatchEvent(new CustomEvent("baiyun-order", {detail: JSON.parse(e.data)}));
        return;
      }
      if (
        !closed &&
        JSON.parse(e.data).type === "inquiry" &&
        !document.querySelector("dialog.by-inquiry")
      )
        notify();
    };
    ws.onclose = () => {
      if (!closed) timer = window.setTimeout(start, 5000);
    };
  }
  start();
  return () => {
    closed = true;
    window.clearTimeout(timer);
    ws?.close();
  };
}
function button(label: string, fn: () => void) {
  const el = document.createElement("button");
  el.type = "button";
  el.textContent = label;
  el.onclick = fn;
  return el;
}

// React 与 Vue 共享同一个原生对话框。仅静态结构用 HTML，商品和消息均按文本渲染。
export function openInquiries(product?: InquiryProduct, host?: HTMLElement) {
  const auth = getSavedSession();
  if (!auth || (!host && document.querySelector("dialog.by-inquiry"))) return;
  const me = auth.id,
    token = auth.accessToken;
  const modal = host ? undefined : document.createElement("dialog");
  const dialog = modal ?? document.createElement("div");
  dialog.className = host ? "by-inquiry inquiry-workspace" : "by-inquiry";
  dialog.setAttribute("aria-label", "商品咨询");
  dialog.innerHTML = `<header><button class="back">‹ 全部咨询</button><strong>商品咨询</strong><button class="refresh">刷新</button><button class="close" aria-label="关闭咨询">×</button></header>
 <div class="meta"></div><section class="inquiry-history" aria-live="polite"></section><div role="status"></div>
 <form><textarea rows="2" placeholder="输入咨询消息" aria-label="咨询消息" maxlength="1000" required></textarea><button type="submit">发送</button></form>`;
  let threadList: HTMLElement | undefined;
  if (host) {
    const main = document.createElement("article");
    main.className = "inquiry-main";
    main.append(...Array.from(dialog.children));
    const sidebar = document.createElement("aside");
    sidebar.className = "inquiry-sidebar";
    sidebar.innerHTML = '<header><h2>商品咨询</h2></header><div class="inquiry-threads" aria-label="咨询会话列表"></div>';
    threadList = sidebar.querySelector<HTMLElement>(".inquiry-threads")!;
    dialog.append(sidebar, main);
  }
  (host ?? document.body).append(dialog);
  const list = dialog.querySelector<HTMLElement>(".inquiry-history")!,
    form = dialog.querySelector("form")!,
    input = dialog.querySelector("textarea")!;
  const status = dialog.querySelector<HTMLElement>("[role=status]")!,
    title = dialog.querySelector("strong")!,
    meta = dialog.querySelector<HTMLElement>(".meta")!;
  const send = form.querySelector("button")!,
    back = dialog.querySelector<HTMLButtonElement>(".back")!;
  const refresh = dialog.querySelector<HTMLButtonElement>(".refresh")!;
  let socket: WebSocket | undefined,
    thread: Thread | undefined,
    seed = product;
  let ticket = 0,
    pending = 0,
    ready = false,
    selectedId = 0;
  let closed = false, inboxTicket = 0;
  const seen = new Set<number>();
  const isOpen = () => !closed && (modal ? modal.open : dialog.isConnected);
  function checkSession() {
    if (getSavedSession()?.accessToken !== token) close();
  }
  function controls() {
    send.disabled =
      !!pending ||
      !ready ||
      socket?.readyState !== WebSocket.OPEN ||
      !input.value.trim();
    input.disabled = !!pending || !ready;
    refresh.disabled = back.disabled = !!pending;
    threadList?.querySelectorAll<HTMLButtonElement>(".thread").forEach(button => button.disabled = !!pending);
  }
  function fail(e: unknown) {
    status.textContent = (e as Error)?.message || "暂时无法加载，请刷新重试";
  }
  function settle() {
    window.clearTimeout(pending);
    pending = 0;
    controls();
  }
  function connect() {
    if (socket && socket.readyState <= WebSocket.OPEN) return;
    const ws = (socket = socketFor(token));
    ws.onopen = () => {
      if (isOpen()) {
        controls();
        reload();
      }
    };
    ws.onclose = () => {
      if (!isOpen() || socket !== ws) return;
      status.textContent = pending
        ? "发送结果未知，请刷新记录后再试"
        : "聊天连接已断开，请刷新或重新登录";
      settle();
    };
    ws.onmessage = (event) => {
      if (!isOpen() || socket !== ws) return;
      const data = JSON.parse(event.data);
      if (data.type === "error") {
        settle();
        status.textContent = data.message;
        return;
      }
      if (data.type !== "inquiry") return;
      if (threadList) void inbox();
      const m: Message = data;
      if (!thread && !seed) {
        if (selectedId) void history(selectedId);
        else if (!threadList) void inbox();
        return;
      }
      if (
        thread
          ? thread.id !== m.threadId
          : seed?.id !== m.accountId || me !== m.fromUserId
      ) {
        status.textContent = "其他商品咨询有新消息，返回全部咨询查看";
        return;
      }
      if (m.fromUserId === me) {
        settle();
        input.value = "";
        controls();
        if (!thread) {
          seed = undefined;
          void history(m.threadId);
          return;
        }
        status.textContent =
          m.delivery === "forwarded"
            ? "已推送到对方在线设备"
            : "已保存，对方可稍后查看";
        input.focus();
      }
      append(m);
      list.scrollTop = list.scrollHeight;
    };
  }
  function append(m: Message, prepend = false) {
    if (seen.has(m.id)) return;
    seen.add(m.id);
    list.querySelector(".empty")?.remove();
    const bubble = document.createElement("div");
    bubble.className = m.fromUserId === me ? "bubble self" : "bubble";
    bubble.textContent = m.content;
    const time = document.createElement("small");
    time.textContent = new Date(m.sentAt * 1000).toLocaleString();
    bubble.append(time);
    if (prepend) list.prepend(bubble);
    else list.append(bubble);
  }
  function empty(text: string) {
    const p = document.createElement("p");
    p.className = "empty";
    p.textContent = text;
    list.append(p);
  }
  function reset(isInbox: boolean) {
    ready = false;
    controls();
    form.hidden = isInbox;
    back.hidden = isInbox || Boolean(threadList);
    list.replaceChildren();
    seen.clear();
    meta.replaceChildren();
    status.textContent = "";
  }
  async function inbox(before = 0) {
    const key = threadList ? ++inboxTicket : ++ticket;
    const target = threadList ?? list;
    if (!before && !threadList) {
      selectedId = 0;
      seed = undefined;
      thread = undefined;
      reset(true);
      title.textContent = "商品咨询";
      input.value = "";
    }
    try {
      const rows = await api<Thread[]>("?before=" + before);
      if (!isOpen() || (threadList ? inboxTicket : ticket) !== key) return;
      if (!before && threadList) target.replaceChildren();
      if (!before && !rows.length) {
        const message = document.createElement("p");
        message.className = "empty";
        message.textContent = "还没有咨询。可从在售商品详情联系卖家。";
        target.append(message);
      }
      for (const row of rows) {
        const b = button("", () => {
          if (pending) return;
          input.value = "";
          void history(row.id);
        });
        b.className = "thread";
        b.dataset.threadId = String(row.id);
        b.disabled = !!pending;
        if (selectedId === row.id) b.setAttribute("aria-current", "true");
        const label = document.createElement("b");
        label.textContent = "#" + row.accountId + " · " + row.title;
        const info = document.createElement("small");
        info.textContent =
          (me === row.buyerId
            ? "卖家 #" + row.sellerId
            : "买家 #" + row.buyerId) +
          (row.active ? "" : " · 只读") +
          "  " +
          row.preview;
        b.append(label, info);
        target.append(b);
      }
      if (rows.length === 30) {
        const next = button("更多咨询", () => {
          next.remove();
          void inbox(rows[rows.length - 1].latestId);
        });
        target.append(next);
      }
    } catch (e) {
      if ((threadList ? inboxTicket : ticket) === key) fail(e);
    }
  }
  function renderThread(t: Thread) {
    thread = t;
    selectedId = t.id;
    threadList?.querySelectorAll<HTMLButtonElement>(".thread").forEach(button => {
      if (button.dataset.threadId === String(t.id)) button.setAttribute("aria-current", "true");
      else button.removeAttribute("aria-current");
    });
    seed = undefined;
    title.textContent = "#" + t.accountId + " · " + t.title;
    meta.textContent =
      (me === t.buyerId ? "卖家 #" + t.sellerId : "买家 #" + t.buyerId) +
      (t.active ? "" : " · 只读");
    const toggle = button(t.blocked ? "解除屏蔽" : "屏蔽此咨询", async () => {
      if (pending) return;
      const key = ticket;
      toggle.disabled = true;
      try {
        const updated = await api<Thread>("/" + t.id + "/block", {
          method: "PUT",
          body: JSON.stringify({ blocked: !t.blocked }),
        });
        if (ticket === key) renderThread(updated);
      } catch (e) {
        if (ticket === key) fail(e);
        toggle.disabled = false;
      }
    });
    meta.append(toggle);
    ready = t.active;
    controls();
    status.textContent = t.active
      ? ""
      : t.blocked
        ? "你已屏蔽此咨询"
        : "商品已下架或会话不可发送";
  }
  async function history(id: number, before = 0) {
    const key = ++ticket;
    if (!before) {
      selectedId = id;
      if (thread?.id !== id) thread = undefined;
      reset(false);
      title.textContent = "正在加载咨询…";
    }
    try {
      const data = await api<Log>(
        "/history?" +
          (id ? "threadId=" + id : "accountId=" + seed!.id) +
          "&before=" +
          before,
      );
      if (ticket !== key) return;
      renderThread(data.thread);
      const height = list.scrollHeight;
      for (const m of data.messages) append(m, true);
      if (data.messages.length === 50) {
        const older = button("更早消息", () => {
          older.remove();
          void history(id || data.thread.id, data.messages[49].id);
        });
        list.prepend(older);
      }
      list.scrollTop = before ? list.scrollHeight - height : list.scrollHeight;
    } catch (e) {
      if (ticket !== key) return;
      if (!id && seed && (e as { code?: number }).code === 404) {
        title.textContent = "#" + seed.id + " · " + seed.accountDesc;
        meta.textContent = "卖家 #" + seed.sellerId;
        empty("发送第一条消息，开始商品咨询。请勿提供密码或验证码。");
        ready = true;
        controls();
      } else fail(e);
    }
  }
  function reload() {
    if (threadList) void inbox();
    if (selectedId || seed) void history(selectedId);
    else if (!threadList) void inbox();
  }
  form.onsubmit = (e) => {
    e.preventDefault();
    checkSession();
    if (
      !isOpen() ||
      send.disabled ||
      !socket ||
      socket.readyState !== WebSocket.OPEN
    )
      return;
    const target = thread
      ? { inquiryId: thread.id }
      : { inquiryAccountId: seed!.id };
    socket.send(JSON.stringify({ ...target, content: input.value.trim() }));
    status.textContent = "发送中…";
    pending = window.setTimeout(() => socket?.close(), 10000);
    controls();
  };
  input.oninput = controls;
  input.onkeydown = (e) => {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      form.requestSubmit();
    }
  };
  back.onclick = () => void inbox();
  refresh.onclick = () => {
    checkSession();
    if (isOpen()) {
      if (socket?.readyState === WebSocket.OPEN) reload();
      else connect();
    }
  };
  function dispose() {
    if (closed) return;
    closed = true;
    ticket++;
    inboxTicket++;
    window.clearTimeout(pending);
    socket?.close();
    window.removeEventListener("storage", checkSession);
    window.removeEventListener(SESSION_CHANGED_EVENT, checkSession);
    dialog.remove();
  }
  function close() {
    if (modal?.open) modal.close();
    dispose();
  }
  dialog.querySelector<HTMLButtonElement>(".close")!.onclick = close;
  if (modal) modal.onclose = dispose;
  else {
    back.hidden = true;
    dialog.querySelector<HTMLButtonElement>(".close")!.hidden = true;
  }
  window.addEventListener("storage", checkSession);
  window.addEventListener(SESSION_CHANGED_EVENT, checkSession);
  modal?.showModal();
  reset(!seed);
  if (threadList && !seed) empty("从左侧选择一条商品咨询开始聊天。");
  connect();
  // WS 离线时也允许查看已保存的历史。
  reload();
  return close;
}
