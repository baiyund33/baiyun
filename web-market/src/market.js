import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import "element-plus/es/components/alert/style/css";
import "element-plus/es/components/button/style/css";
import "element-plus/es/components/input/style/css";
import "element-plus/es/components/pagination/style/css";
import "element-plus/es/components/select/style/css";
import "element-plus/es/components/skeleton/style/css";
import "element-plus/es/components/tag/style/css";
import "./style.css";
import "./motion.css";
import "./element-theme.css";
import "./yun-theme.css";

document.body.classList.add("market-ui");
createApp(App).use(createPinia()).mount("#app");
