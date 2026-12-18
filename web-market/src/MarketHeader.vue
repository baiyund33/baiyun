<script setup>
import { ref } from "vue";
import logo from "./assets/legacy-logo.png";
import MarketIcon from "./MarketIcon.vue";

defineProps({
  tabs: { type: Array, required: true },
  tab: { type: Number, required: true },
  session: Object,
  messaging: Boolean,
  light: Boolean,
  orderNotice: Boolean,
  inquiryNotice: Boolean,
  unread: Number,
  ambientPaused: Boolean,
  onNightScene: Boolean,
});
const emit = defineEmits(["browse", "section", "coupons", "orders", "consult", "messages", "logout", "login", "register", "publish", "rules", "toggle-ambient"]);
const drawer = ref();
const menuOpen = ref(false);

function openMenu() {
  drawer.value.showModal();
  menuOpen.value = true;
}

function navigate(action, value) {
  drawer.value.close();
  menuOpen.value = false;
  emit(action, value);
}
</script>

<template>
  <header class="market-header" :class="{ 'over-night-scene': onNightScene }">
    <div class="bar bar-top">
      <button type="button" class="site-menu-toggle" aria-label="打开导航"
        aria-haspopup="dialog" aria-controls="site-drawer" :aria-expanded="menuOpen" @click="openMenu">
        <MarketIcon name="menu" />
      </button>
      <button type="button" class="brand" aria-label="黑曜首页" @click="$emit('browse')">
        <span class="brand-mark"><MarketIcon name="gem" /></span>
        <span><strong>黑曜</strong><small>游戏账号交易</small></span>
      </button>
      <div class="bar-account">
        <button type="button" class="ambient-toggle"
          :aria-label="ambientPaused ? '恢复流光动效' : '暂停流光动效'"
          :title="ambientPaused ? '恢复流光动效' : '暂停流光动效'" @click="$emit('toggle-ambient')">
          <MarketIcon :name="ambientPaused ? 'play' : 'pause'" />
        </button>
        <button v-if="session" type="button" class="header-messages" :aria-current="messaging ? 'page' : undefined"
          @click="$emit('messages')">
          <MarketIcon name="messages" />消息<span v-if="unread || inquiryNotice" class="message-indicator" aria-hidden="true">新</span>
        </button>
        <button v-if="session" type="button" class="account-pill" @click="$emit('logout')">
          {{ session.name }} · 退出
        </button>
        <button v-else type="button" class="login-btn" @click="$emit('login')">登录</button>
        <button v-if="session" type="button" class="publish-btn" @click="$emit('publish')">＋ 发布账号</button>
        <button v-else type="button" class="publish-btn" @click="$emit('register')">注册</button>
      </div>
    </div>
    <dialog id="site-drawer" ref="drawer" class="site-drawer" aria-label="站点导航"
      @close="menuOpen = false" @click.self="drawer.close()">
      <div class="site-drawer-inner">
        <button type="button" class="site-drawer-close" aria-label="关闭导航" autofocus
          @click="drawer.close()">×</button>
        <div class="drawer-brand">
          <img :src="logo" width="64" height="64" alt="" />
          <strong>黑曜</strong>
          <small>游戏账号交易</small>
        </div>
      <nav class="market-dock" aria-label="市场栏目与服务">
        <button v-for="(label, i) in tabs" :key="label" type="button"
          :aria-current="!messaging && tab === i ? 'page' : undefined"
          @click="navigate('section', i)">
          <MarketIcon :name="['market', 'orders', 'heart'][i]" />{{ label }}
        </button>
        <button type="button" @click="navigate('coupons')"><MarketIcon name="ticket" />优惠券</button>
        <button type="button" @click="navigate('rules')"><MarketIcon name="orders" />交易规则</button>
        <button type="button" aria-label="我的订单" @click="navigate('orders')">
          <MarketIcon name="orders" />我的订单<span v-if="orderNotice" class="message-indicator">新</span>
        </button>
        <button v-if="light" type="button" aria-label="商品咨询" @click="navigate('consult')">
          <MarketIcon name="messages" />商品咨询<span v-if="inquiryNotice" class="message-indicator">新</span>
        </button>
        <button v-else type="button" aria-label="消息" :aria-current="messaging ? 'page' : undefined" @click="navigate('messages')">
          <MarketIcon name="messages" />消息<span v-if="unread" class="message-indicator">新</span>
        </button>
      </nav>
      </div>
    </dialog>
  </header>
</template>
