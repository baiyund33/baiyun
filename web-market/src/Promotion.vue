<script setup>
import { ref, onMounted, computed } from "vue";
import { ElAlert, ElButton, ElInput, ElTag } from "element-plus";
import { request, getSavedSession } from "../../web/src/api/auth.ts";
const props = defineProps({ product: Object });
const emit = defineEmits(["close", "ordered"]);
const dialog = ref(),
  tab = ref("center"),
  admin = ref(false),
  busy = ref(false),
  error = ref(""),
  notice = ref("");
const rows = ref([]),
  page = ref(1),
  total = ref(0),
  size = 8;
const code = ref(""),
  form = ref({}),
  active = ref(null),
  quote = ref(null),
  choices = ref([]),
  picked = ref([]);
const paths = {
  center: "/coupons/list",
  wallet: "/user-coupons/page",
  admin: "/coupons/page",
  codes: "/codes/page",
};
const modes = {
  center: "领券中心",
  wallet: "我的券包",
  admin: "活动管理",
  quote: "优惠试算",
  edit: "编辑草稿",
  issue: "发放设置",
  codes: "兑换码",
};
const statuses = ["", "待发放", "未开始", "发放中", "已结束", "已暂停"];
const validity = ["未生效", "可使用", "已使用", "已过期", "订单锁定"];
const kinds = ["", "每满减", "折扣", "无门槛", "满减"];
const money = (v) => (v / 100).toFixed(2);
const date = (v) =>
  new Date(v * 1000).toLocaleString("zh-CN", { hour12: false });
const stamp = (v) => (v ? Math.floor(new Date(v).getTime() / 1000) : 0);
const current = computed(
  () =>
    tab.value === "wallet" || tab.value === "center" || tab.value === "admin",
);
const call = (path, method = "GET", data) =>
  request(path, { method, body: JSON.stringify(data) }, true, "/api");
const post = (p, v) => call(p, "POST", v);
function fen(text) {
  const value = String(text).trim();
  if (!/^[0-9]{1,9}(\.[0-9]{1,2})?$/.test(value))
    throw Error("金额须为非负数，最多两位小数");
  const [whole, part = ""] = value.split(".");
  return Number(whole + part.padEnd(2, "0"));
}
function rule(c) {
  const threshold = "满 ¥" + money(c.thresholdAmount);
  const discount = "减 ¥" + money(c.discountValue);
  if (c.discountType === 2)
    return (
      (c.thresholdAmount ? threshold + " " : "") + c.discountValue / 10 + " 折"
    );
  if (c.discountType === 3) return "无门槛 " + discount;
  return (c.discountType === 1 ? "每" : "") + threshold + " " + discount;
}
function go(name) {
  error.value = notice.value = "";
  tab.value = name;
  rows.value = [];
  total.value = 0;
  page.value = 1;
  dialog.value.scrollTop = 0;
}
async function run(fn) {
  if (busy.value) return;
  busy.value = true;
  error.value = notice.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = e.message || "操作失败，请刷新后核对";
  } finally {
    busy.value = false;
  }
}
async function load(name, n = 1) {
  go(name);
  const query = new URLSearchParams({ pageNo: n, pageSize: size });
  if (name === "codes") query.set("couponId", active.value.id);
  const data = await call(paths[name] + "?" + query);
  if (name !== "codes") admin.value = data.admin;
  page.value = n;
  total.value = data.total;
  rows.value = data.list;
}
const show = (name, n = 1) => run(() => load(name, n));
function edit(c) {
  go("edit");
  form.value = c
    ? {
        ...c,
        threshold: money(c.thresholdAmount),
        value: c.discountType === 2 ? c.discountValue : money(c.discountValue),
        cap: money(c.maxDiscountAmount),
        categories: c.scopes.join("、"),
      }
    : {
        name: "",
        discountType: 4,
        obtainWay: 1,
        totalNum: 100,
        userLimit: 1,
        threshold: "100",
        value: "10",
        cap: "0",
        categories: "",
      };
}
function save() {
  run(async () => {
    const f = form.value;
    const data = {
      name: f.name,
      discountType: f.discountType,
      obtainWay: f.obtainWay,
      totalNum: f.totalNum,
      userLimit: f.userLimit,
      thresholdAmount: f.discountType === 3 ? 0 : fen(f.threshold),
      discountValue: f.discountType === 2 ? Number(f.value) : fen(f.value),
      maxDiscountAmount: fen(f.cap),
      scopes: f.categories
        .split(/[、,，]/)
        .map((v) => v.trim())
        .filter(Boolean),
    };
    if (f.id) await call("/coupons/" + f.id, "PUT", data);
    else await post("/coupons", data);
    await load("admin");
    notice.value = "已保存草稿，发放后才能领取";
  });
}
function issue(c) {
  go("issue");
  active.value = c;
  const end = new Date(Date.now() + 7 * 86400000);
  form.value = {
    start: "",
    end: new Date(+end - end.getTimezoneOffset() * 60000)
      .toISOString()
      .slice(0, 16),
    days: 7,
    mode: "days",
  };
}
function manage(c, action) {
  if (action === "删除" && !confirm("确认删除这张草稿？")) return;
  run(async () => {
    const path = "/coupons/" + c.id;
    if (action === "删除") await call(path, "DELETE");
    if (action === "暂停") await call(path + "/pause", "PUT");
    if (action === "恢复")
      await call("/coupons/issue", "PUT", { id: c.id, issueEndTime: 0 });
    if (action === "发放") {
      const f = form.value;
      await call("/coupons/issue", "PUT", {
        id: c.id,
        issueBeginTime: stamp(f.start),
        issueEndTime: stamp(f.end),
        ...(f.mode === "days"
          ? { termDays: f.days }
          : {
              termBeginTime: stamp(f.validFrom),
              termEndTime: stamp(f.validUntil),
            }),
      });
    }
    await load("admin", action === "删除" ? 1 : page.value);
    notice.value = "已" + action + " · " + c.name;
  });
}
function copyCode(value) {
  run(async () => {
    await navigator.clipboard.writeText(value);
    notice.value = "已复制";
  });
}
function receive(c) {
  run(async () => {
    await post("/user-coupons/" + c.id + "/receive", {});
    await load("wallet");
    notice.value = "已领取 · " + c.name;
  });
}
function redeem(check) {
  run(async () => {
    await post("/user-coupons/" + (check ? "check" : "exchange"), {
      code: code.value,
    });
    if (check) {
      notice.value = "目前可兑换，尚未占用库存";
      return;
    }
    code.value = "";
    await load("wallet");
    notice.value = "兑换成功，已放入券包";
  });
}
const original = ref(null);
function skipCoupons() {
  requestId = undefined;
  picked.value = [];
  quote.value = {
    accountId: props.product.id,
    originalFen: original.value,
    payableFen: original.value,
    discountFen: 0,
    userCouponIds: [],
    names: ["未使用优惠券"],
  };
}
let requestId;
const canBuy = computed(
  () => props.product?.sellerId !== getSavedSession()?.id,
);
function checkout() {
  run(async () => {
    const plan = quote.value;
    const id = getSavedSession()?.id;
    if (!canBuy.value || !plan || !id) return;
    requestId ??= crypto.randomUUID();
    await post("/orders", {
      accountId: plan.accountId,
      userCouponIds: plan.userCouponIds,
      originalFen: plan.originalFen,
      expectedFen: plan.payableFen,
      requestId,
    });
    if (getSavedSession()?.id === id) emit("ordered");
  });
}
function calculate(manual = false) {
  requestId = undefined;
  run(async () => {
    go("quote");
    quote.value = null;
    if (!manual) {
      choices.value = [];
      original.value = null;
      picked.value = [];
    }
    const data = await post(
      "/user-coupons/" + (manual ? "discount" : "available"),
      {
        accountId: props.product.id,
        ...(manual ? { userCouponIds: picked.value } : {}),
      },
    );
    quote.value = data.best;
    original.value = data.best.originalFen;
    if (!manual) {
      choices.value = data.options;
      picked.value = [];
    }
  });
}
onMounted(() => {
  dialog.value.showModal();
  if (props.product) calculate();
  else show("center");
});
</script>
<template>
  <dialog ref="dialog" aria-label="优惠券" class="promo" @close="emit('close')">
    <ElButton class="close" circle aria-label="关闭优惠券" @click="dialog.close()">
      ×
    </ElButton>
    <small>黑曜 · 优惠券</small>
    <h2>{{ modes[tab] }}</h2>
    <div class="actions">
      <ElButton
        v-if="product"
        :disabled="busy"
        :type="tab === 'quote' ? 'primary' : 'default'"
        :aria-pressed="tab === 'quote'"
        @click="calculate()"
      >
        优惠试算
      </ElButton>
      <ElButton
        v-for="v in admin
          ? ['center', 'wallet', 'admin']
          : ['center', 'wallet']"
        :key="v"
        :disabled="busy"
        :type="v === tab ? 'primary' : 'default'"
        :aria-pressed="v === tab"
        @click="show(v)"
      >
        {{ modes[v] }}
      </ElButton>
      <ElButton
        v-if="tab === 'admin'"
        type="primary"
        plain
        :disabled="busy"
        @click="edit()"
      >
        新建优惠券
      </ElButton>
    </div>
    <ElAlert v-if="error" type="error" :title="error" :closable="false" show-icon />
    <ElAlert v-if="notice" role="status" type="success" :title="notice" :closable="false" show-icon />
    <small v-if="busy">正在处理…</small>
    <form
      v-if="tab === 'center' || tab === 'wallet'"
      class="exchange"
      @submit.prevent="redeem(false)"
    >
      <ElInput
        v-model.trim="code"
        aria-label="兑换码"
        placeholder="输入兑换码"
        autocomplete="off"
        required
        maxlength="64"
      />
      <ElButton :disabled="busy || !code" @click="redeem(true)">
        检查
      </ElButton>
      <ElButton type="primary" native-type="submit" :disabled="busy || !code">兑换</ElButton>
    </form>
    <template v-if="current">
      <p v-if="!rows.length && !busy && !error">
        {{
          tab === "wallet"
            ? "还没有优惠券，去领券中心看看吧。"
            : tab === "admin"
              ? "暂无活动。"
              : "暂无可领取的公开券。"
        }}
      </p>
      <section v-for="c in rows" :key="c.userCouponId || c.id" class="ticket">
        <div>
          <strong>{{ rule(c) }}</strong>
          <b>{{ c.name }}</b>
          <small
            >{{ c.scopes.join("、") || "全部分类"
            }}{{
              c.maxDiscountAmount
                ? " · 最高减 ¥" + money(c.maxDiscountAmount)
                : ""
            }}</small
          >
          <small v-if="tab === 'wallet'"
            >{{ date(c.validFrom) }} 至 {{ date(c.validUntil) }}</small
          >
          <template v-else>
            <small
              >{{ c.obtainWay === 1 ? "公开领取" : "兑换码" }} · 已发
              {{ c.issueNum }} / {{ c.totalNum }} · 每人限
              {{ c.userLimit }} 张</small
            >
            <small v-if="c.issueEndTime"
              >发放期 {{ date(c.issueBeginTime) }} 至
              {{ date(c.issueEndTime) }}</small
            >
            <small v-if="c.termDays">领取后 {{ c.termDays }} 天内有效</small>
            <small v-else-if="c.termEndTime"
              >使用期 {{ date(c.termBeginTime) }} 至
              {{ date(c.termEndTime) }}</small
            >
          </template>
        </div>
        <div class="actions">
          <button
            v-if="tab === 'center'"
            class="primary"
            :disabled="busy || c.claimed >= c.userLimit"
            @click="receive(c)"
          >
            {{ c.claimed >= c.userLimit ? "已达限领" : "立即领取" }}
          </button>
          <ElTag v-else-if="tab === 'wallet'" :type="c.useStatus === 1 ? 'success' : 'info'">
            {{ validity[c.useStatus] }}
          </ElTag>
          <template v-else>
            <ElTag :type="c.status === 3 ? 'success' : 'info'">{{ statuses[c.status] }}</ElTag>
            <template v-if="c.status === 1"
              ><button :disabled="busy" @click="edit(c)">编辑</button
              ><button :disabled="busy" @click="manage(c, '删除')">删除</button
              ><button class="primary" :disabled="busy" @click="issue(c)">
                发放
              </button></template
            >
            <button
              v-if="[2, 3].includes(c.status)"
              :disabled="busy"
              @click="manage(c, '暂停')"
            >
              暂停
            </button>
            <button
              v-if="c.status === 5"
              :disabled="busy"
              @click="manage(c, '恢复')"
            >
              恢复
            </button>
            <button
              v-if="c.obtainWay === 2 && c.status !== 1"
              :disabled="busy"
              @click="
                active = c;
                show('codes');
              "
            >
              查看兑换码
            </button>
          </template>
        </div>
      </section>
    </template>
    <form v-if="tab === 'edit'" @submit.prevent="save" class="editor">
      <label class="wide"
        >券名<input required maxlength="80" v-model.trim="form.name"
      /></label>
      <label
        >优惠类型<select
          v-model="form.discountType"
          @change="form.value = form.discountType === 2 ? '80' : '10'"
        >
          <option v-for="i in 4" :value="i" :key="i">{{ kinds[i] }}</option>
        </select></label
      >
      <label
        >领取方式<select v-model="form.obtainWay">
          <option :value="1">公开领取</option>
          <option :value="2">兑换码</option>
        </select></label
      >
      <label v-if="form.discountType !== 3"
        >使用门槛（元）<input
          v-model="form.threshold"
          required
          inputmode="decimal"
      /></label>
      <label
        >{{
          form.discountType === 2
            ? "支付比例（80 表示八折）"
            : "减免金额（元）"
        }}<input v-model="form.value" required inputmode="decimal"
      /></label>
      <label
        >优惠上限（元，0 不限）<input
          v-model="form.cap"
          required
          inputmode="decimal"
      /></label>
      <label
        >发放总量<input
          type="number"
          min="1"
          max="1000000"
          v-model.number="form.totalNum"
          required
      /></label>
      <label
        >每人限领<input
          type="number"
          min="1"
          :max="form.totalNum"
          v-model.number="form.userLimit"
          required
      /></label>
      <label class="wide"
        >适用游戏分类<input
          v-model="form.categories"
          placeholder="顿号分隔，留空适用全部分类"
      /></label>
      <button class="primary wide" :disabled="busy">保存草稿</button>
    </form>
    <form v-if="tab === 'issue'" @submit.prevent="manage(active, '发放')">
      <b>{{ active.name }} · {{ rule(active) }}</b>
      <label
        >开始发放（留空立即发放）<input
          type="datetime-local"
          v-model="form.start"
      /></label>
      <label
        >结束发放<input type="datetime-local" v-model="form.end" required
      /></label>
      <label
        >使用期限<select v-model="form.mode">
          <option value="days">领取后按天生效</option>
          <option value="fixed">固定有效期</option>
        </select></label
      >
      <label v-if="form.mode === 'days'"
        >有效天数<input
          type="number"
          v-model.number="form.days"
          min="1"
          max="3650"
          required
      /></label>
      <template v-else>
        <label
          >生效时间<input
            type="datetime-local"
            v-model="form.validFrom"
            required
        /></label>
        <label
          >失效时间<input
            type="datetime-local"
            v-model="form.validUntil"
            required
        /></label>
      </template>
      <small>时间按本机时区填写。发放后规则不可修改，暂停不影响已领券。</small>
      <button class="primary" :disabled="busy">确认发放</button>
    </form>
    <template v-if="tab === 'codes'">
      <p>
        {{ active.name }} · 共 {{ total }} 个兑换码。每码限用一次，请妥善保管。
      </p>
      <section v-for="c in rows" :key="c.serial" class="ticket">
        <small>第 {{ c.serial }} 号</small
        ><code>{{ c.redeemed ? "已兑换" : c.code }}</code>
        <button v-if="!c.redeemed" @click="copyCode(c.code)">复制</button>
      </section>
    </template>
    <template v-if="tab === 'quote'">
      <p>{{ product.accountDesc }}</p>
      <section v-if="quote" class="ticket summary">
        <small
          >商品现价 ¥{{ money(quote.originalFen) }} · 预计优惠 ¥{{
            money(quote.discountFen)
          }}</small
        >
        <strong>预计支付 ¥{{ money(quote.payableFen) }}</strong>
        <b>{{ quote.names.join(" → ") || "暂无适用券" }}</b>
        <button
          v-if="canBuy"
          class="primary"
          :disabled="busy"
          @click="checkout"
        >
          提交模拟订单 · ¥{{ money(quote.payableFen) }}
        </button>
      </section>
      <small>可选最多两张不同活动的券，按勾选顺序试算，不扣券。</small>
      <label class="choice" v-for="o in choices" :key="o.userCouponIds[0]">
        <input
          type="checkbox"
          v-model="picked"
          @change="quote = null"
          :value="o.userCouponIds[0]"
          :disabled="
            busy || (picked.length >= 2 && !picked.includes(o.userCouponIds[0]))
          "
        />
        {{ o.names[0] }} · 单独用减 ¥{{ money(o.discountFen) }}
        {{
          picked.includes(o.userCouponIds[0])
            ? "（第 " + (picked.indexOf(o.userCouponIds[0]) + 1) + " 张）"
            : ""
        }}
      </label>
      <div class="actions">
        <button
          v-if="choices.length"
          :disabled="busy || !original"
          @click="skipCoupons"
        >
          不用券</button
        ><button :disabled="busy" @click="calculate()">恢复最优方案</button
        ><button
          class="primary"
          :disabled="busy || !picked.length"
          @click="calculate(true)"
        >
          按选择试算
        </button>
      </div>
    </template>
    <div class="actions" v-if="total > size">
      <button @click="show(tab, page - 1)" :disabled="busy || page === 1">
        上一页</button
      >{{ page }} / {{ Math.ceil(total / size)
      }}<button
        @click="show(tab, page + 1)"
        :disabled="busy || page * size >= total"
      >
        下一页
      </button>
    </div>
  </dialog>
</template>
<style scoped>
.promo {
  width: min(720px, 95vw);
  max-height: 90dvh;
  padding: 24px;
  border-radius: 16px;
  border: 1px solid var(--obs-border, #e3e6ed);
  background: var(--obs-paper, #ffffff);
  color: var(--obs-ink, #141519);
}
.promo > small {
  display: block;
  font-size: 12px;
  font-weight: 600;
  color: var(--obs-amber, #b85d0a);
}
.promo h2 {
  margin: 2px 0 12px;
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
.promo .close {
  float: right;
}
.actions,
.exchange,
.ticket {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.promo button {
  padding: 8px 14px;
  border-radius: 8px;
  font-weight: 500;
}
.promo button:not(.primary):not(.active):not(.close) {
  background: var(--obs-ground, #f4f5f7);
  border: 1px solid var(--obs-border, #e3e6ed);
  color: var(--obs-ink, #141519);
}
.promo button:not(.primary):not(.active):not(.close):hover:not(:disabled) {
  background: var(--obs-hover, #f0f2f6);
}
.exchange input {
  flex: 1;
  min-width: 112px;
}
.exchange,
.editor,
.promo form {
  margin: 16px 0;
}
.ticket {
  border: 1px solid var(--obs-border, #e3e6ed);
  border-left: 4px solid var(--obs-ink, #141519);
  border-radius: 12px;
  justify-content: space-between;
  padding: 14px 16px;
  margin: 12px 0;
  background: var(--obs-ground, #f4f5f7);
  overflow-wrap: anywhere;
}
.ticket b,
.ticket small,
.ticket strong {
  display: block;
}
.ticket strong {
  color: var(--obs-vermilion, #cf352e);
  font-family: var(--obs-mono, monospace);
  font-variant-numeric: tabular-nums;
  font-size: 18px;
}
.ticket small {
  color: var(--obs-ink-muted, #555b69);
  font-size: 12px;
}
.ticket code {
  overflow-wrap: anywhere;
  user-select: all;
  font-family: var(--obs-mono, monospace);
  background: var(--obs-paper, #ffffff);
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid var(--obs-border, #e3e6ed);
}
.summary {
  display: block;
  background: var(--obs-ink, #141519);
  color: #ffffff;
  border: 0;
  border-left: 4px solid var(--obs-cobalt, #1a56db);
}
.summary small {
  color: #b7c0d1;
}
.summary strong {
  font-size: 24px;
  color: #ffffff;
  margin: 4px 0;
}
.summary b {
  color: #dbe4f5;
  font-weight: 500;
  margin-bottom: 10px;
}
.editor {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.wide {
  grid-column: 1 / -1;
}
.choice {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  margin: 6px 0;
  border-radius: 8px;
  border: 1px solid var(--obs-border, #e3e6ed);
  background: var(--obs-paper, #ffffff);
  cursor: pointer;
}
.choice input {
  width: auto;
}
[role="status"] {
  color: var(--obs-jade, #0e825a);
  background: var(--obs-jade-tint, #ebf7f2);
  border: 1px solid #b8e3d2;
  border-radius: 8px;
  padding: 9px 12px;
  font-size: 13px;
}
[role="alert"] {
  color: #9e241f;
  background: var(--obs-vermilion-tint, #fdf0ef);
  border: 1px solid var(--obs-vermilion-border, #f4c4c1);
  border-radius: 8px;
  padding: 9px 12px;
  font-size: 13px;
}
@media (max-width: 540px) {
  .editor {
    grid-template-columns: 1fr;
  }
  .promo {
    padding: 16px;
  }
  .promo button {
    padding: 8px 10px;
    font-size: 13px;
  }
  .ticket {
    padding: 12px;
  }
}
</style>
