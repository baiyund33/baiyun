<script setup>
import { ref, onMounted, onBeforeUnmount, watch, toRaw } from "vue";
import { createElement } from "react";
import { createRoot } from "react-dom/client";
import { DesktopWorkspace } from "../../web/src/components/DesktopWorkspace";
import { clearSession, saveSession } from "../../web/src/api/auth";
import base from "../../web/src/styles/antigravity.css?inline";
import profile from "../../web/src/pages/AuthPage.css?inline";
import workspace from "../../web/src/components/DesktopWorkspace.css?inline";
import groups from "../../web/src/components/GroupWorkspace.css?inline";
import inquiry from "../../web/src/inquiry/panel.css?inline";

const props = defineProps({ session: { type: Object, required: true }, inquiryTarget: Object, active: Boolean });
const emit = defineEmits(["unread", "orders"]);
const host = ref();
let root;
const onUnread = (count, orders) => {
  emit("unread", count);
  emit("orders", orders);
};
function render() {
  root?.render(
    createElement(DesktopWorkspace, {
      session: toRaw(props.session),
      onUpdateSession: saveSession,
      onLogout: clearSession,
      notice: null,
      onUnread,
      inquiryTarget: toRaw(props.inquiryTarget),
      active: props.active,
    }),
  );
}
onMounted(() => {
  // 共用黑曜登录和站内连接。隔离原聊天布局的样式，避免市场全局表单样式干扰聊天。
  const shadow = host.value.attachShadow({ mode: "open" });
  const styles = document.createElement("style");
  styles.textContent = [
    base.replaceAll(":root", ":host"),
    profile,
    workspace,
    groups,
    inquiry,
    ".desktop-workspace{height:calc(100dvh - 112px)}.desktop-rail{overflow-y:auto}.desktop-rail .rail-nav-group{flex-shrink:0}@media(max-width:640px){.desktop-workspace:not(:has(.desktop-inquiry)){height:auto}}",
  ].join("\n");
  const mount = document.createElement("div");
  shadow.append(styles, mount);
  root = createRoot(mount);
  render();
});
watch(() => [props.session, props.inquiryTarget, props.active], render);
onBeforeUnmount(() => root?.unmount());
</script>
<template>
  <section ref="host" aria-label="黑曜消息" class="message-center"></section>
</template>
<style scoped>
.message-center {
  max-width: 1440px;
  margin: auto;
  background: transparent;
}
</style>
