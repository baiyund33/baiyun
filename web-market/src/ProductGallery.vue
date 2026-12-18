<script setup>
import { computed, reactive, ref } from "vue";
import { ElButton, ElTag } from "element-plus";
import MarketIcon from "./MarketIcon.vue";

const props = defineProps({ product: { type: Object, required: true } });
const sources = computed(() =>
  [...new Set([props.product.gameScreenshot, ...(props.product.screenshots ?? [])].filter(Boolean))],
);
const photoIndex = ref(0);
const failed = reactive(new Set());
const current = computed(() => sources.value[photoIndex.value]);
let swipeStart;

function move(step) {
  const count = sources.value.length;
  if (count < 2) return;
  photoIndex.value = (photoIndex.value + step + count) % count;
}

function startSwipe(event) {
  if (event.pointerType !== "touch" || !event.isPrimary || sources.value.length < 2) return;
  swipeStart = { id: event.pointerId, x: event.clientX, y: event.clientY };
}

function endSwipe(event) {
  if (!swipeStart || swipeStart.id !== event.pointerId) return;
  const x = event.clientX - swipeStart.x;
  const y = event.clientY - swipeStart.y;
  swipeStart = undefined;
  if (Math.abs(x) > 45 && Math.abs(x) > Math.abs(y) * 1.4) move(x < 0 ? 1 : -1);
}

function cancelSwipe() {
  swipeStart = undefined;
}
</script>

<template>
  <section class="detail-gallery" aria-label="商品截图"
    @keydown.left.prevent="move(-1)" @keydown.right.prevent="move(1)">
    <div class="detail-stage" :class="{ 'gallery-can-swipe': sources.length > 1 }"
      @pointerdown="startSwipe" @pointerup="endSwipe" @pointercancel="cancelSwipe">
      <img v-if="current && !failed.has(current)" :key="current" :src="current"
        width="640" height="400" referrerpolicy="no-referrer" :alt="'游戏截图 ' + (photoIndex + 1)"
        @error="failed.add(current)" />
      <div v-else class="detail-placeholder">
        <MarketIcon name="compass" />
        <span>{{ current ? "截图暂不可用" : product.gameCategory }}</span>
      </div>
    </div>
    <template v-if="sources.length > 1">
      <div class="gallery-controls">
        <ElButton circle aria-label="上一张截图" @click="move(-1)">
          <MarketIcon name="right" class="gallery-prev-icon" />
        </ElButton>
        <ElTag role="status" round effect="plain" class="gallery-position">第 {{ photoIndex + 1 }} 张，共 {{ sources.length }} 张</ElTag>
        <ElButton circle aria-label="下一张截图" @click="move(1)">
          <MarketIcon name="right" />
        </ElButton>
      </div>
      <div class="detail-thumbnails">
        <button v-for="(source, index) in sources" :key="source" type="button" class="thumb-btn"
          :class="{ current: photoIndex === index }" :aria-pressed="photoIndex === index"
          :aria-label="'查看游戏截图 ' + (index + 1)" @click="photoIndex = index">
          <img v-if="!failed.has(source)" :src="source" width="64" height="40"
            referrerpolicy="no-referrer" alt="" @error="failed.add(source)" />
          <span v-else>{{ index + 1 }}</span>
        </button>
      </div>
    </template>
  </section>
</template>
