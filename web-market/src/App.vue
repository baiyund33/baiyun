<script setup>
import {
  watch,
  ref,
  reactive,
  computed,
  nextTick,
  onMounted,
  onUnmounted,
} from "vue";
import { storeToRefs } from "pinia";
import {
  ElAlert, ElButton, ElInput, ElOption, ElPagination,
  ElSelect, ElSkeleton, ElSkeletonItem, ElTag,
} from "element-plus";
import { useCatalogStore, useSessionStore } from "./stores/market";
import { openOrders, watchOrders } from "../../web/src/inquiry/orders.ts";
import { openInquiries, watchInquiries } from "../../web/src/inquiry/panel.ts";
import {
  request,
  getSavedSession,
  clearSession,
  SESSION_CHANGED_EVENT,
} from "../../web/src/api/auth.ts";
import Promotion from "./Promotion.vue";
import HomeShowcase from "./HomeShowcase.vue";
import Messages from "./Messages.vue";
import MarketHeader from "./MarketHeader.vue";
import MarketEmpty from "./MarketEmpty.vue";
import MarketIcon from "./MarketIcon.vue";
import ProductGallery from "./ProductGallery.vue";

const base = "/game-account-info";
const route = new URLSearchParams(window.location.search);
const marketPage = route.get("view") === "market";
const sectionKeys = ["", "published", "saved"];
const initialSection = Math.max(0, sectionKeys.indexOf(route.get("section")));
const account = useSessionStore();
const catalog = useCatalogStore();
const { session } = storeToRefs(account);
const { tab, rows, page, more, lastPage, loading, total, marketHasListings, appliedFilter, filter, listError } = storeToRefs(catalog);
const modal = ref(),
  view = ref(""),
  error = ref(""),
  busy = ref(false),
  selected = ref(),
  saved = ref(null);
const favoriteNotice = ref("");
const form = ref({});
const promotionView = ref(null);
const orderNotice = ref(false);
const inquiryNotice = ref(false);
const light = import.meta.env.VITE_MARKET_LIGHT === "1";
const messaging = ref(false),
  unread = ref(0);
const inquiryTarget = ref();
const ambientPaused = ref(false);
const ambientPreferenceKey = "heiyao_ambient_paused";
try {
  ambientPaused.value = localStorage.getItem(ambientPreferenceKey) === "1";
} catch {
  // 隐私模式下仍可在当前页面暂停。
}

function toggleAmbient() {
  ambientPaused.value = !ambientPaused.value;
  try {
    localStorage.setItem(ambientPreferenceKey, ambientPaused.value ? "1" : "0");
  } catch {
    // 本次会话仍保留在内存中。
  }
}
const listings = ref();
const rulesDialog = ref();
const browseToolsOpen = ref(false);
const showPriceFilters = ref(false);
const filterToggle = ref();
const keywordInput = ref();
const filterBar = ref();
const refreshing = ref(false);
const refreshNotice = ref("");
const unavailableImages = reactive(new Set());
const filterChips = computed(() => {
  const applied = appliedFilter.value;
  return [
    ["accountDesc", applied.accountDesc && `关键词：${applied.accountDesc}`],
    ["gameCategory", applied.gameCategory && `游戏：${applied.gameCategory}`],
    ["beginPrice", applied.beginPrice && `最低 ¥${applied.beginPrice}`],
    ["endPrice", applied.endPrice && `最高 ¥${applied.endPrice}`],
    ["sortBy", applied.sortBy && (applied.isAsc ? "价格从低到高" : "价格从高到低")],
  ].filter(([, label]) => label);
});
const emptyState = computed(() => {
  if (tab.value === 2) return "favorites";
  if (tab.value === 1) return "publications";
  return filterChips.value.some(([key]) => key !== "sortBy") ? "filtered" : "market";
});
const optionalBrowseTools = computed(() => marketHasListings.value !== true && !filterChips.value.length);
const showBrowseTools = computed(() => !optionalBrowseTools.value || browseToolsOpen.value);

const tabs = ["账号市场", "我的发布", "我的收藏"];
const statusNames = ["已下架", "在售", "已售", "不可售", "待付款"];
const statusTypes = ["info", "success", "info", "danger", "warning"];
const categories = [
  "王者荣耀",
  "无畏契约",
  "火影忍者",
  "和平精英",
  "原神",
  "三角洲行动",
  "光遇",
  "逆水寒",
  "英雄联盟",
  "阴阳师",
  "奥拉星",
];

function formatError(raw) {
  const msg = String(raw || "").trim();
  if (!msg) return "请求失败，请重试";
  if (/RST_STREAM|CANCEL|unavailable|ECONNREFUSED|Failed to fetch/i.test(msg)) {
    return "列表加载被中断或服务暂未响应，请点击“重新加载”重试。";
  }
  return msg;
}

function orders(next = "notices") {
  if (!requireLogin()) return;
  promotionView.value = null;
  modal.value.close();
  openOrders(next, marketPage ? () => load() : undefined);
}

function openCoupons(product = null) {
  if (!requireLogin()) return;
  promotionView.value = { product };
}

function consult(item) {
  if (!requireLogin()) return;
  modal.value.close();
  inquiryNotice.value = false;
  if (light) openInquiries(item);
  else {
    inquiryTarget.value = { product: item };
    messaging.value = true;
    window.scrollTo(0, 0);
  }
}

function messages() {
  if (!requireLogin()) return;
  if (light) {
    consult();
    return;
  }
  messaging.value = true;
  window.scrollTo(0, 0);
}

watch(
  () => session.value?.accessToken,
  (token, _, cleanup) => {
    inquiryNotice.value = false;
    orderNotice.value = false;
    if (token && light)
      cleanup(
        watchOrders(session.value.id, (flag) => (orderNotice.value = flag)),
      );
    if (!token) {
      messaging.value = false;
      unread.value = 0;
    }
    if (token && light)
      cleanup(
        watchInquiries(token, () => {
          inquiryNotice.value = true;
        }),
      );
  },
  { immediate: true },
);

const resetFilters = catalog.resetFilters;

function browse() {
  if (marketPage) {
    window.location.assign(window.location.pathname);
    return;
  }
  messaging.value = false;
  window.scrollTo(0, 0);
}

function goToCatalog(section = 0) {
  const query = new URLSearchParams({ view: "market" });
  if (sectionKeys[section]) query.set("section", sectionKeys[section]);
  window.location.assign("?" + query);
}

async function actOnEmptyState() {
  if (emptyState.value === "market" || emptyState.value === "publications") {
    if (session.value) edit();
    else goToAuth("register");
    return;
  }
  await clearFilters();
}

async function actOnEmptySecondary() {
  if (emptyState.value === "filtered") {
    keywordInput.value?.focus();
    return;
  }
  if (emptyState.value === "publications") {
    await clearFilters();
  } else {
    refreshing.value = true;
    refreshNotice.value = "";
    const result = await load(tab.value, page.value, false, true);
    if (result === undefined) return;
    refreshing.value = false;
    if (result) refreshNotice.value = "已刷新";
  }
  await nextTick();
  const target = listings.value?.querySelector(listError.value ? "[data-list-retry]" : "[data-empty-secondary]") ??
    listings.value?.querySelector("h1");
  target?.focus({ preventScroll: true });
}

function selectSection(section) {
  if (section && !requireLogin()) return;
  if (!marketPage) {
    goToCatalog(section);
    return;
  }
  messaging.value = false;
  browseToolsOpen.value = false;
  void load(section);
  void nextTick(() => window.scrollTo(0, 0));
}
function logout() {
  clearSession();
  browse();
}

function search() {
  void load(0);
}

function selectCategory(category) {
  catalog.applyCategory(category);
  void load(0, 1, false);
}

function selectSort(value) {
  filter.value.sortBy = value === "recent" ? "" : "price";
  filter.value.isAsc = value === "asc";
}

async function clearFilters() {
  resetFilters();
  void load(0);
  await nextTick();
  (showBrowseTools.value ? keywordInput.value : filterToggle.value)?.focus();
}

async function clearChip(key, event) {
  const remaining = Array.from(filterBar.value.querySelectorAll("button"));
  const index = remaining.indexOf(event.currentTarget);
  catalog.removeFilter(key);
  void load(0);
  await nextTick();
  if (!filterBar.value) {
    (showBrowseTools.value ? keywordInput.value : filterToggle.value)?.focus();
    return;
  }
  const buttons = filterBar.value.querySelectorAll("button");
  buttons[Math.min(index, buttons.length - 1)]?.focus();
}

const api = (path, method = "GET", body, privateRoute = true) =>
  request(path, { method, body: JSON.stringify(body) }, privateRoute, "/api");

const sync = () => {
  const previous = account.refresh();
  if (previous?.id !== session.value?.id) {
    promotionView.value = null;
    inquiryTarget.value = undefined;
    if (previous) {
      messaging.value = false;
      modal.value?.close();
      view.value = "";
      selected.value = null;
      form.value = {};
      if (marketPage && tab.value !== 0) void load(0);
    }
  }
};

function changed(event) {
  if (event?.key && event.key !== "baiyun_user_session") return;
  sync();
  modal.value.close();
  if (marketPage) load(0);
}

onMounted(() => {
  document.title = marketPage ? "账号市场 · 黑曜" : "黑曜 · 游戏账号交易";
  window.addEventListener("storage", changed);
  window.addEventListener(SESSION_CHANGED_EVENT, sync);
  if (marketPage) load(initialSection);
});

onUnmounted(() => {
  window.removeEventListener("storage", changed);
  window.removeEventListener(SESSION_CHANGED_EVENT, sync);
});

function open(name) {
  error.value = "";
  view.value = name;
  if (!modal.value.open) modal.value.showModal();
}

function goToAuth(mode = "login") {
  const query = new URLSearchParams({ view: "login" });
  if (mode === "register") query.set("mode", "register");
  if (marketPage) query.set("return", "market");
  window.location.assign("?" + query);
}

function requireLogin() {
  sync();
  if (!session.value) {
    goToAuth();
    return false;
  }
  return true;
}

async function run(fn) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = formatError(e.message);
  } finally {
    busy.value = false;
  }
}

function load(section = tab.value, number = 1, applyDraft = true, keepEmptyState = false) {
  if (!keepEmptyState) refreshing.value = false;
  if (section && !requireLogin()) return false;
  refreshNotice.value = "";
  error.value = "";
  return catalog.fetchPage(section, number, applyDraft);
}

async function changePage(next) {
  void load(tab.value, next, false);
  await nextTick();
  listings.value?.scrollIntoView({ block: "start" });
}

function edit(row) {
  if (!requireLogin()) return;
  form.value = row
    ? {
        ...row,
        tags: row.brights.join("、"),
        photos: row.screenshots.join("\n"),
      }
    : { status: 1, tags: "", photos: "" };
  open(row ? "编辑商品" : "发布账号");
}

function submit() {
  run(async () => {
    const f = form.value;
    const body = {
      gameCategory: f.gameCategory,
      accountDesc: f.accountDesc,
      price: String(f.price),
      status: f.status,
      brights: f.tags
        .split(/[、,，]/)
        .map((t) => t.trim())
        .filter(Boolean),
      screenshots: f.photos
        .split("\n")
        .map((t) => t.trim())
        .filter(Boolean),
    };
    await api(base + (f.id ? "/" + f.id : ""), f.id ? "PUT" : "POST", body);
    modal.value.close();
    if (!marketPage) {
      goToCatalog(1);
      return;
    }
    messaging.value = false;
    await load(1);
  });
}

function remove(row) {
  if (confirm("删除这条发布？删除后无法在页面恢复。"))
    run(async () => {
      await api(base + "/" + row.id, "DELETE");
      await load(
        1,
        rows.value.length === 1 ? Math.max(1, page.value - 1) : page.value,
      );
    });
}

function detail(row) {
  run(async () => {
    selected.value = await api(base + "/" + row.id, "GET", undefined, false);
    favoriteNotice.value = "";
    saved.value = null;
    open("账号详情");
    if (getSavedSession()) {
      try {
        saved.value = (await api("/remark/list?bizIds=" + row.id)).includes(
          row.id,
        );
      } catch {
        error.value = "收藏状态暂不可用，仍可查看商品。";
      }
    }
  });
}

function favorite() {
  if (!requireLogin()) return;
  if (!selected.value || saved.value === null) return;
  run(async () => {
    const selectedId = selected.value.id;
    const userId = session.value.id;
    const next = !saved.value;
    favoriteNotice.value = "";
    await api("/remark", "POST", {
      bizId: selectedId,
      saved: next,
    });
    if (session.value?.id !== userId || selected.value?.id !== selectedId) return;
    saved.value = next;
    favoriteNotice.value = next ? "已添加到我的收藏" : "已取消收藏";
    await load(tab.value, page.value, false);
  });
}
</script>

<template>
  <a class="skip-link" :href="messaging ? '#market-messages' : '#market-content'">跳到主要内容</a>
  <MarketHeader
    :tabs="tabs"
    :tab="marketPage ? tab : -1"
    :session="session"
    :messaging="messaging"
    :light="light"
    :order-notice="orderNotice"
    :inquiry-notice="inquiryNotice"
    :unread="unread"
    :ambient-paused="ambientPaused"
    :on-night-scene="!messaging"
    @toggle-ambient="toggleAmbient"
    @browse="browse"
    @section="selectSection"
    @coupons="openCoupons()"
    @orders="orders()"
    @consult="consult()"
    @messages="messages"
    @logout="logout"
    @login="goToAuth()"
    @register="goToAuth('register')"
    @publish="edit()"
    @rules="rulesDialog.showModal()"
  />

  <Messages
    v-if="session && !light"
    v-show="messaging"
    :key="session.id"
    :session="session"
    :inquiry-target="inquiryTarget"
    :active="messaging"
    id="market-messages"
    tabindex="-1"
    @unread="unread = $event"
    @orders="orderNotice = $event"
  />

  <main id="market-content" class="market-main"
    :class="{ 'ambient-paused': ambientPaused, 'market-landing': !marketPage }" tabindex="-1" v-show="!messaging">
    <HomeShowcase v-if="!marketPage" />
    <div v-else class="market-content" :class="{ 'user-center': tab }">
      <aside v-if="tab" class="personal-menu">
        <div class="personal-head">
          <h2>个人中心</h2>
          <p>{{ session?.name }}</p>
        </div>
        <div class="personal-links">
          <button
            type="button"
            @click="load(1)"
            :aria-current="tab === 1 ? 'page' : undefined"
          >
            我的发布
          </button>
          <button
            type="button"
            @click="load(2)"
            :aria-current="tab === 2 ? 'page' : undefined"
          >
            我的收藏
          </button>
          <button type="button" @click="orders('buyer')">我买到的</button>
          <button type="button" @click="orders('seller')">我卖出的</button>
          <button type="button" @click="openCoupons()">我的优惠券</button>
        </div>
      </aside>

      <section class="listings" ref="listings">
        <div class="listings-heading">
          <div class="listings-title-row">
            <h1 tabindex="-1">{{ tabs[tab] }}</h1>
            <button v-if="!tab && optionalBrowseTools" ref="filterToggle"
              type="button" class="market-tools-toggle" aria-controls="market-browse-tools"
              :aria-expanded="showBrowseTools" @click="browseToolsOpen = !browseToolsOpen">
              <MarketIcon name="search" />{{ showBrowseTools ? "收起搜索与筛选" : "搜索与筛选" }}
            </button>
          </div>
        </div>

        <form v-if="!tab" v-show="showBrowseTools" id="market-browse-tools" class="market-browse-tools"
          role="search" aria-label="搜索与筛选" @submit.prevent="search">
          <div class="game-categories" role="group" aria-label="游戏分类">
            <button
              type="button"
              :aria-pressed="!appliedFilter.gameCategory"
              @click="selectCategory('')"
            >
              逛逛
            </button>
            <button
              v-for="category in categories"
              :key="category"
              type="button"
              :aria-pressed="appliedFilter.gameCategory === category"
              @click="selectCategory(category)"
            >
              {{ category }}
            </button>
          </div>
          <button type="button" class="market-price-toggle" aria-controls="market-filters"
            :aria-expanded="showPriceFilters" @click="showPriceFilters = !showPriceFilters">
            {{ showPriceFilters ? "收起价格与排序" : "价格与排序" }}
          </button>
          <div id="market-filters" class="filters" v-show="showPriceFilters">
            <ElInput aria-label="最低价" name="beginPrice" autocomplete="off" placeholder="最低价 ¥"
              v-model="filter.beginPrice" inputmode="decimal" />
            <ElInput aria-label="最高价" name="endPrice" autocomplete="off" placeholder="最高价 ¥"
              v-model="filter.endPrice" inputmode="decimal" />
            <ElSelect aria-label="排序" :model-value="filter.sortBy ? (filter.isAsc ? 'asc' : 'desc') : 'recent'"
              :teleported="false" @change="selectSort">
              <ElOption label="最近更新" value="recent" />
              <ElOption label="价格从低到高" value="asc" />
              <ElOption label="价格从高到低" value="desc" />
            </ElSelect>
          </div>
          <div class="header-search">
            <ElInput ref="keywordInput" aria-label="关键词" name="keyword" type="search" autocomplete="off"
              placeholder="搜索账号描述…" v-model="filter.accountDesc" clearable>
              <template #prefix><MarketIcon name="search" /></template>
            </ElInput>
            <ElButton type="primary" native-type="submit">应用筛选</ElButton>
          </div>
        </form>

        <div v-if="!tab && filterChips.length" ref="filterBar" class="applied-filters" aria-label="已应用的筛选">
          <button v-for="[key, label] in filterChips" :key="key" type="button"
            :aria-label="'移除筛选：' + label" @click="clearChip(key, $event)">
            <span>{{ label }}</span><span aria-hidden="true" class="chip-close">×</span>
          </button>
          <button v-if="emptyState !== 'filtered' || rows.length" type="button" @click="clearFilters">清空筛选</button>
        </div>

        <p class="listing-summary" role="status">
          <template v-if="refreshing">正在刷新…</template>
          <template v-else-if="loading">正在加载商品…</template>
          <template v-else-if="refreshNotice || (!listError && (rows.length || filterChips.length))">
            <span v-if="refreshNotice">{{ refreshNotice }}{{ rows.length || (!tab && filterChips.length) ? '，' : '' }}</span>
            <template v-if="rows.length || (!tab && filterChips.length)">共 {{ total }} 件商品</template>
          </template>
        </p>
        <div v-if="loading && !refreshing" class="grid loading-grid" aria-hidden="true">
          <ElSkeleton v-for="item in 4" :key="item" class="loading-card">
            <template #template>
              <ElSkeletonItem variant="image" class="skeleton-cover" />
              <div class="skeleton-lines">
                <ElSkeletonItem variant="h3" />
                <ElSkeletonItem variant="text" />
              </div>
            </template>
          </ElSkeleton>
        </div>

        <ElAlert v-if="(listError || error) && !modal?.open" class="alert-banner"
          type="error" :title="listError || error" :closable="false" show-icon>
          <ElButton size="small" data-list-retry @click="load(tab, page, false)">重新加载</ElButton>
        </ElAlert>

        <section v-if="rows.length" class="grid product-feed" aria-label="商品列表">
          <article class="account-card" v-for="a in rows" :key="a.id">
            <header class="product-post-header">
              <h3>{{ a.accountDesc }}</h3>
              <div class="card-status-row">
                <small class="card-meta">{{ a.gameCategory }}</small>
                <ElTag size="small" round :type="statusTypes[a.status] ?? 'info'">
                  {{ statusNames[a.status] }}
                </ElTag>
              </div>
            </header>
            <button
              type="button"
              class="cover"
              :aria-label="(a.status === 1 ? '查看商品：' : a.status === 0 ? '编辑商品：' : '查看订单：') + a.accountDesc"
              @click="
                a.status === 1
                  ? detail(a)
                  : a.status === 0
                    ? edit(a)
                    : orders('seller')
              "
            >
              <img
                v-if="a.gameScreenshot && !unavailableImages.has(a.gameScreenshot)"
                :src="a.gameScreenshot"
                width="320"
                height="200"
                loading="lazy"
                decoding="async"
                @error="unavailableImages.add(a.gameScreenshot)"
                referrerpolicy="no-referrer"
                alt=""
              />
              <div v-else class="cover-placeholder">
                <svg viewBox="0 0 28 28" width="24" height="24" fill="none" aria-hidden="true">
                  <path
                    d="M14 3.5L23.5 9.5L21 21L14 24.5L7 21L4.5 9.5L14 3.5Z"
                    stroke="currentColor"
                    stroke-width="1.5"
                    stroke-linejoin="round"
                  />
                  <path d="M14 3.5V24.5M4.5 9.5L23.5 9.5" stroke="currentColor" stroke-width="1.2" opacity=".45" />
                </svg>
                <b>{{ a.gameCategory.slice(0, 10) }}</b>
              </div>
            </button>

            <div class="card">
              <div class="card-tags" v-if="a.brights?.length">
                <span
                  class="tag-chip"
                  v-for="(tag, i) in a.brights"
                  :key="i"
                >
                  {{ tag }}
                </span>
              </div>
              <footer class="card-footer">
                <strong class="price-figure">¥ {{ a.price.toFixed(2) }}</strong>
                <p class="card-seller">
                  {{ a.createUserInfo }} · {{ a.collectNum }} 收藏
                </p>
              </footer>
              <div class="card-actions">
                <button
                  v-if="tab === 1 && a.status > 1"
                  type="button"
                  class="card-action-btn"
                  @click="orders('seller')"
                >
                  查看卖出订单
                </button>
                <div v-else-if="tab === 1" class="card-manage-row">
                  <button type="button" class="card-action-btn" @click="edit(a)">
                    编辑
                  </button>
                  <button
                    type="button"
                    class="card-action-btn danger"
                    @click="remove(a)"
                  >
                    删除
                  </button>
                </div>
                <button
                  v-else
                  type="button"
                  class="card-action-btn"
                  aria-label="查看详情 →"
                  @click="detail(a)"
                >
                  查看详情 <MarketIcon name="right" />
                </button>
              </div>
            </div>
          </article>
        </section>

        <MarketEmpty v-if="!rows.length && !listError && !error && (!loading || refreshing)"
          :state="emptyState" :signed-in="Boolean(session)" :refreshing="refreshing"
          @action="actOnEmptyState" @secondary="actOnEmptySecondary" />

        <div v-if="page > 1 || more" class="pager">
          <ElPagination layout="prev, pager, next" background :pager-count="5"
            :current-page="page" :page-count="lastPage"
            :disabled="loading" prev-text="上一页" next-text="下一页" @update:current-page="changePage" />
          <span class="pager-num">第 {{ page }} 页</span>
        </div>
        <div v-if="!tab" class="market-rules-strip">
          <span>当前为模拟交易，不收取资金</span>
          <span>分类示意图：<a href="https://openmoji.org/">OpenMoji</a> · <a href="https://creativecommons.org/licenses/by-sa/4.0/">CC BY-SA 4.0</a></span>
          <button type="button" @click="rulesDialog.showModal()">交易规则</button>
        </div>
      </section>
    </div>
  </main>

  <dialog ref="rulesDialog" class="market-rules-dialog" aria-labelledby="market-rules-title">
    <div class="dialog-header">
      <h2 id="market-rules-title">交易规则</h2>
      <button type="button" class="close" aria-label="关闭交易规则" autofocus @click="rulesDialog.close()">×</button>
    </div>
    <dl>
      <dt>交易与担保</dt>
      <dd>当前仅支持模拟下单、付款和交付，平台不收取或托管资金。</dd>
      <dt>验号与找回</dt>
      <dd>可先通过商品咨询向卖家核对账号信息。平台未提供验号或账号找回赔付。</dd>
      <dt>取消与退款</dt>
      <dd>买家可取消待付款订单。模拟付款后暂不支持退款和售后。</dd>
    </dl>
  </dialog>

  <dialog
    ref="modal"
    aria-labelledby="market-dialog-title"
    :class="{ 'game-detail': view === '账号详情' }"
    @close="error = ''"
  >
    <div class="dialog-header">
      <h2 id="market-dialog-title">{{ view }}</h2>
      <button
        type="button"
        class="close"
        aria-label="关闭"
        @click="modal.close()"
      >
        ×
      </button>
    </div>

    <div v-if="view === '账号详情' && selected" class="detail-layout">
      <ProductGallery :key="selected.id" :product="selected" />

      <div class="detail-info">
        <small class="detail-meta">
          {{ selected.gameCategory }} · 卖家 {{ selected.createUserInfo }}
        </small>
        <div class="detail-price-box">
          <span class="detail-price-label">一口价</span>
          <h2 class="price-figure">¥ {{ selected.price.toFixed(2) }}</h2>
        </div>

        <div class="detail-cta-row">
          <button
            v-if="session?.id !== selected.sellerId"
            type="button"
            class="primary"
            @click="openCoupons(selected)"
          >
            立即购买
          </button>
          <button type="button" class="active" @click="openCoupons(selected)">
            领券与优惠试算
          </button>
        </div>

        <div class="detail-section">
          <h3>商品描述</h3>
          <p>{{ selected.accountDesc }}</p>
        </div>

        <div class="detail-section" v-if="selected.brights?.length">
          <h3>商品亮点</h3>
          <div class="detail-tags">
            <span
              class="tag-chip"
              v-for="(tag, i) in selected.brights"
              :key="i"
            >
              {{ tag }}
            </span>
          </div>
        </div>

        <footer class="detail-footer">
          <button
            type="button"
            class="secondary-btn"
            :class="{ 'is-saved': saved }"
            :disabled="busy || (session && saved === null)"
            @click="favorite"
          >
            {{ saved ? "取消收藏" : "收藏" }}
          </button>
          <button
            v-if="session?.id !== selected.sellerId"
            type="button"
            class="consult-btn"
            @click="consult(selected)"
          >
            联系卖家
          </button>
          <button v-else type="button" class="secondary-btn" @click="consult()">
            查看咨询
          </button>
        </footer>
        <p class="favorite-feedback" role="status">{{ favoriteNotice }}</p>
      </div>
    </div>

    <form v-else class="editor-form" autocomplete="off" @submit.prevent="submit">
      <div class="editor-field">
      <label for="editor-category">游戏分类</label>
      <ElInput id="editor-category" name="gameCategory"
        placeholder="游戏分类"
        required
        maxlength="64"
        v-model.trim="form.gameCategory"
      />
      </div>
      <div class="editor-field">
      <label for="editor-description">账号描述</label>
      <ElInput id="editor-description" name="accountDesc" type="textarea" :rows="3"
        placeholder="账号描述，请勿填写账号密码"
        required
        maxlength="2000"
        v-model.trim="form.accountDesc"
      />
      </div>
      <div class="editor-field">
      <label for="editor-price">售价（元）</label>
      <ElInput id="editor-price" name="price"
        placeholder="售价（元）"
        inputmode="decimal"
        required
        v-model="form.price"
      />
      </div>
      <div class="editor-field">
      <label for="editor-tags">商品亮点</label>
      <ElInput id="editor-tags" name="tags"
        placeholder="1 至 6 个亮点，用顿号分隔"
        required
        v-model="form.tags"
      />
      </div>
      <div class="editor-field">
      <label for="editor-screenshots">商品截图（可选）</label>
      <ElInput id="editor-screenshots" name="screenshots" type="textarea" :rows="2"
        placeholder="截图 HTTPS 地址，每行一张，最多 9 张（可选）"
        v-model="form.photos"
      />
      </div>
      <label v-if="form.id">上架状态
      <select name="status" v-model="form.status">
        <option :value="1">在售</option>
        <option :value="0">下架</option>
      </select>
      </label>
      <ElButton type="primary" native-type="submit" :loading="busy">{{ busy ? "保存中…" : "保存" }}</ElButton>
    </form>

    <ElAlert v-if="error" class="dialog-alert" type="error" :title="error" :closable="false" show-icon />
  </dialog>

  <Promotion
    v-if="promotionView && session"
    :key="session.id"
    :product="promotionView.product"
    @ordered="orders('buyer')"
    @close="promotionView = null"
  />
</template>
