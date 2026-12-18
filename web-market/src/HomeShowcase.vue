<script setup>
import bannerSmall from "./assets/home-starry-sky-1440.webp";
import bannerMedium from "./assets/home-starry-sky-2160.webp";
import bannerLarge from "./assets/home-starry-sky-3840.webp";
import MarketIcon from "./MarketIcon.vue";
import MarketLightRays from "./MarketLightRays.vue";

const bannerSources = `${bannerSmall} 1440w, ${bannerMedium} 2160w, ${bannerLarge} 3840w`;
const meteorTracks = [
  { left: "64%", top: "3%", angle: "24deg" },
  { left: "10%", top: "12%", angle: "30deg" },
  { left: "72%", top: "38%", angle: "18deg" },
  { left: "8%", top: "57%", angle: "22deg" },
  { left: "75%", top: "14%", angle: "34deg" },
  { left: "3%", top: "28%", angle: "19deg" },
  { left: "68%", top: "56%", angle: "25deg" },
  { left: "13%", top: "5%", angle: "16deg" },
  { left: "74%", top: "70%", angle: "14deg" },
  { left: "11%", top: "40%", angle: "27deg" },
  { left: "69%", top: "24%", angle: "21deg" },
  { left: "4%", top: "70%", angle: "17deg" },
];
</script>

<template>
  <section class="yun-hero" aria-labelledby="market-masthead">
    <img class="yun-landscape" :src="bannerMedium" :srcset="bannerSources"
      sizes="(max-width: 720px) 720px, max(100vw, 150svh)"
      width="2160" height="1440" alt="" fetchpriority="high" />
    <svg class="yun-stars" viewBox="0 0 1000 420" preserveAspectRatio="xMidYMid slice" fill="none"
      aria-hidden="true" focusable="false">
      <path d="M157 152h18m-9-9v18m598-84h16m-8-8v16m104 137h22m-11-11v22M241 289h10m-5-5v10"
        stroke="currentColor" stroke-width="1.2" stroke-linecap="round" />
      <circle cx="298" cy="83" r="2" fill="currentColor" />
      <circle cx="662" cy="103" r="2" fill="currentColor" />
      <circle cx="920" cy="125" r="3" fill="currentColor" />
      <circle cx="97" cy="271" r="2" fill="currentColor" />
      <path d="m659 196 42-22 20-48m-500 64 33 14 36-31" stroke="currentColor" stroke-opacity=".52" />
    </svg>
    <MarketLightRays />
    <div class="yun-meteor-sky" aria-hidden="true">
      <span v-for="(track, index) in meteorTracks" :key="track.top + track.left" class="yun-meteor"
        :style="{ left: track.left, top: track.top, '--meteor-angle': track.angle, '--meteor-delay': `-${index * 4}s` }"></span>
    </div>
    <div class="yun-hero-copy">
      <h2 id="market-masthead">黑曜</h2>
      <p>游戏账号交易</p>
    </div>
    <a class="yun-browse" href="?view=market">
      <span>浏览在售账号</span><MarketIcon name="down" />
    </a>
  </section>
</template>
