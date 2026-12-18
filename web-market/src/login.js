import { createElement } from "react";
import { createRoot } from "react-dom/client";
import { AuthPage } from "../../web/src/pages/AuthPage";
import "../../web/src/styles/antigravity.css";
import "./glass.css";
import "./auth-background.css";

document.body.classList.add("glass-ui");
const query = new URLSearchParams(window.location.search);
const initialMode = query.get("mode") === "register" ? "register" : "login";
document.title = "登录与注册 · 黑曜";
const returnToMarket = query.get("return") === "market";
const returnHref = window.location.pathname + (returnToMarket ? "?view=market" : "");
createRoot(document.getElementById("app")).render(
  createElement(AuthPage, { returnHref, initialMode }),
);
