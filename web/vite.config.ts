import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    port: 3000,
    proxy: {
      // 本机Go压测控制服务；不转发到生产站点，不由浏览器承载大量WS连接。
      '/ws-loadtest-control': {
        target: 'http://127.0.0.1:19090',
        changeOrigin: true,
      },
      // 本地登录与HTTP压测通过开发代理访问服务器，保留/api/...路径。
      '/api/im': {
        target: 'https://im.heiyao.icu',
        changeOrigin: true,
      },
      '/ws': {
        target: 'http://127.0.0.1:8890',
        ws: true,
        // 保留浏览器Origin，供WS服务的来源白名单校验。
        changeOrigin: false,
      },
      '/api/social': {
        target: 'https://im.heiyao.icu',
        changeOrigin: true,
      },
      '/api/user': {
        target: 'https://im.heiyao.icu',
        changeOrigin: true,
      },
    },
  },
});
