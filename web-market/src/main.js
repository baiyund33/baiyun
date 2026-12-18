const view = new URLSearchParams(window.location.search).get("view");

if (view === "demo") {
  const market = new URL(window.location.href);
  market.searchParams.set("view", "market");
  window.history.replaceState(window.history.state, "", market);
}

if (view === "login") {
  void import("./login.js");
} else {
  void import("./market.js");
}
