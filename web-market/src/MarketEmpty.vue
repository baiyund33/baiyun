<script setup>
import { computed } from "vue";
import { ElButton } from "element-plus";
import MarketIcon from "./MarketIcon.vue";
import MarketLightRays from "./MarketLightRays.vue";

const props = defineProps({ state: { type: String, required: true }, signedIn: Boolean, refreshing: Boolean });
defineEmits(["action", "secondary"]);

const states = {
  market: {
    title: "市场暂无在售账号",
    detail: "有闲置账号？发布后即可在市场展示。",
    action: "发布账号",
    secondary: "刷新商品",
    icon: "accounts",
  },
  filtered: {
    title: "暂无匹配的账号",
    detail: "换个关键词，或放宽游戏与价格条件。",
    action: "清空筛选",
    secondary: "修改搜索",
    icon: "search",
  },
  publications: {
    title: "你还没有发布账号",
    detail: "填写游戏、价格和商品亮点，创建你的第一条发布。",
    action: "发布账号",
    secondary: "浏览市场",
    icon: "compass",
  },
  favorites: {
    title: "收藏夹还是空的",
    detail: "把心仪的账号加入收藏，之后可以在这里继续比较。",
    action: "返回账号市场",
    secondary: "刷新收藏",
    icon: "heart",
  },
};

const message = computed(() => {
  const state = states[props.state];
  if (props.signedIn || (props.state !== "market" && props.state !== "publications")) return state;
  return { ...state, action: "注册", detail: "注册并登录后，即可发布账号。" };
});
</script>

<template>
  <section class="market-empty" aria-labelledby="market-empty-title">
    <MarketLightRays />
    <div class="market-empty-mark" aria-hidden="true"><MarketIcon :name="message.icon" /></div>
    <div class="market-empty-copy">
      <h2 id="market-empty-title">{{ message.title }}</h2>
      <p>{{ message.detail }}</p>
    </div>
    <div class="market-empty-actions">
      <ElButton type="primary" class="market-empty-action" @click="$emit('action')">
        {{ message.action }} <MarketIcon name="right" />
      </ElButton>
      <ElButton class="market-empty-secondary" data-empty-secondary :loading="refreshing" @click="$emit('secondary')">
        {{ refreshing ? "正在刷新" : message.secondary }}
      </ElButton>
    </div>
  </section>
</template>

<style scoped>
.market-empty {
  position: relative;
  padding: clamp(20px, 4vw, 38px);
  display: grid;
  gap: 18px;
  overflow: hidden;
  isolation: isolate;
  border-radius: 12px;
  background:
    radial-gradient(ellipse at 89% 17%, #cbdff6a6, transparent 58%),
    linear-gradient(145deg, #f5f9ff, #e6effb);
}
.market-empty-mark {
  position: absolute;
  z-index: -1;
  top: 50%;
  right: clamp(18px, 7vw, 80px);
  transform: translateY(-50%) rotate(-10deg);
  width: clamp(82px, 23%, 170px);
  aspect-ratio: 1;
  display: grid;
  place-items: center;
  color: #4975a758;
  pointer-events: none;
}
.market-empty-mark svg {
  width: 100%;
  height: 100%;
  stroke-width: .8;
}
.market-empty .ambient-rays {
  z-index: -1;
  --rays-color: #4e83c2;
  --rays-opacity: .3;
  mask-image: linear-gradient(90deg, transparent 24%, #000 76%);
}
.market-empty-copy {
  display: grid;
  gap: 8px;
}
.market-empty-copy h2 {
  width: fit-content;
  color: var(--ink);
  font: 700 clamp(22px, 3.4vw, 33px)/1.25 "Noto Serif SC", "Songti SC", SimSun, serif;
  text-wrap: balance;
}
.market-empty-copy p {
  max-width: 27em;
  color: var(--muted);
  line-height: 1.7;
}
.market-empty-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.market-empty .market-empty-action,
.market-empty .market-empty-secondary {
  margin: 0;
  min-height: 44px;
}
.market-empty .market-empty-secondary {
  --el-button-bg-color: #ffffff70;
  --el-button-border-color: #b6cce5;
  --el-button-text-color: var(--pine-dark);
}
.market-empty-action svg { margin-left: 8px; width: 15px; height: 15px; }
@media (max-width: 620px) {
  .market-empty-mark { right: 8px; opacity: .45; }
}
@media (prefers-reduced-motion: no-preference) {
  .market-empty-action svg { transition: transform 180ms ease-out; }
  .market-empty-action:is(:hover, :focus-visible) svg { transform: translateX(4px); }
}
</style>
