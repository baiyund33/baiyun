import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { resolve } from "node:path";
const promotion = process.env.MARKET_PROMOTION_API || "http://127.0.0.1:8893";
const account = process.env.MARKET_API || "http://127.0.0.1:8892";
export default defineConfig({
  plugins: [vue()],
  esbuild: { jsx: "automatic" },
  optimizeDeps: {
    include: [
      "react",
      "react-dom/client",
      "react/jsx-runtime",
      "react/jsx-dev-runtime",
    ],
  },
  resolve: { dedupe: ["react", "react-dom"] },
  base: "./",
  server: {
    host: "127.0.0.1",
    port: 3010,
    strictPort: true,
    fs: {
      allow: [resolve("."), resolve("../web/src")],
    },
    proxy: {
      "/api/social": process.env.MARKET_SOCIAL_API || "http://127.0.0.1:8889",
      "/api/im": process.env.MARKET_IM_API || "http://127.0.0.1:8891",
      "/api/orders": process.env.MARKET_TRADE_API || "http://127.0.0.1:8894",
      "/api/user-coupons": promotion,
      "/api/user": process.env.MARKET_USER_API || "http://127.0.0.1:8888",
      "/api/game-account-info": account,
      "/api/remark": account,
      "/api/coupons": promotion,
      "/api/codes": promotion,
      "/api/inquiries": account,
      "/ws": {
        target: process.env.MARKET_WS || "http://127.0.0.1:8890",
        ws: true,
        changeOrigin: false,
      },
    },
  },
});
