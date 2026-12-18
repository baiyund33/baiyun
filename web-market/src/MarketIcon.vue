<script setup>
import { heiyaoMarkPath } from "../../web/src/lib/heiyaoBrand";

defineProps({ name: { type: String, required: true } });
</script>

<template>
  <svg viewBox="0 0 24 24" width="22" height="22" fill="none"
    stroke="currentColor" stroke-width="1.6" stroke-linecap="round"
    stroke-linejoin="round" aria-hidden="true" focusable="false">
    <template v-if="name === 'target'">
      <circle cx="12" cy="12" r="6.5" />
      <circle cx="12" cy="12" r="2" />
      <path d="M12 2.5v4m0 11v4m9.5-9.5h-4m-11 0h-4" />
    </template>
    <template v-else-if="name === 'crown'">
      <path d="m3 7 4.5 3.5L12 4l4.5 6.5L21 7l-2 10H5L3 7Zm3 13h12" />
    </template>
    <template v-else-if="name === 'compass'">
      <path d="M12 2.5 15 9l6.5 3-6.5 3-3 6.5L9 15l-6.5-3L9 9l3-6.5Z" />
      <circle cx="12" cy="12" r="1.2" />
    </template>
    <path v-else-if="name === 'menu'" d="M3.5 6.5h17m-17 5.5h13m-13 5.5h17" />
    <path v-else-if="name === 'gem'" :d="heiyaoMarkPath" />
    <path v-else-if="name === 'pause'" d="M9 5v14m6-14v14" />
    <path v-else-if="name === 'play'" d="m9 5 10 7-10 7V5Z" />
    <path v-else-if="name === 'market'" d="m3.5 10 8.5-6.5 8.5 6.5m-15-1v11h13V9M10 20v-6h4v6" />
    <template v-else-if="name === 'accounts'">
      <path d="M4 13V7a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2m-12 12H6a2 2 0 0 1-2-2v-1" />
      <rect x="8" y="9" width="13" height="11" rx="2" />
      <circle cx="12" cy="13.5" r="1.2" />
      <path d="M10.5 17c.7-1.2 2.3-1.2 3 0M16 13h2.5M16 16h2.5" />
    </template>
    <path v-else-if="name === 'heart'" d="M12 20s-8.5-5.2-8.5-10.2a4.6 4.6 0 0 1 8.5-2.3 4.6 4.6 0 0 1 8.5 2.3C20.5 14.8 12 20 12 20Z" />
    <template v-else-if="name === 'search'">
      <circle cx="10.5" cy="10.5" r="5.5" />
      <path d="m15 15 4.5 4.5" />
    </template>
    <path v-else-if="name === 'down'" d="M12 4v15m-5-5 5 5 5-5" />
    <path v-else-if="name === 'right'" d="M4 12h15m-5-5 5 5-5 5" />
    <template v-else-if="name === 'ticket'">
      <path d="M4 5.5h16a1 1 0 0 1 1 1v3a2.5 2.5 0 1 0 0 5v3a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-3a2.5 2.5 0 1 0 0-5v-3a1 1 0 0 1 1-1ZM15 8v2m0 4v2" />
    </template>
    <template v-else-if="name === 'orders'">
      <rect x="5.5" y="3.5" width="13" height="17" rx="2" />
      <path d="M9 8h6m-6 4h6m-6 4h4" />
    </template>
    <path v-else-if="name === 'messages'" d="M7 17.5 3.5 21V6A2 2 0 0 1 5.5 4h13a2 2 0 0 1 2 2v9.5a2 2 0 0 1-2 2H7Zm0-9h10m-10 4h6" />
  </svg>
</template>
