import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    port: 3000,
    proxy: {
      '/api/orders': { target: process.env.MARKET_TRADE_API || 'http://127.0.0.1:8894', changeOrigin:true },
      '/api/inquiries': { target: process.env.MARKET_API || 'http://127.0.0.1:8892', changeOrigin:true },
      '/api/im': {
        target: process.env.MARKET_IM_API || 'https://im.heiyao.icu',
        changeOrigin: true,
      },
      '/ws': {
        target: process.env.MARKET_WS || 'http://127.0.0.1:8890',
        ws: true,
        // 保留浏览器 Origin，供 WS 服务的来源白名单校验。
        changeOrigin: false,
      },
      '/api/social': {
        target: process.env.MARKET_SOCIAL_API || 'https://im.heiyao.icu',
        changeOrigin: true,
      },
      '/api/user': {
        target: process.env.MARKET_USER_API || 'https://im.heiyao.icu',
        changeOrigin: true,
      },
    },
  },
});
