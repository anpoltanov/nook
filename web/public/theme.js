(function () {
  var pref = "auto"
  try { pref = localStorage.getItem("nook-theme") || "auto" } catch (e) {}
  if (pref !== "light" && pref !== "dark" && pref !== "auto") pref = "auto"
  var dark = window.matchMedia("(prefers-color-scheme: dark)").matches
  var resolved = pref === "auto" ? (dark ? "dark" : "light") : pref
  document.documentElement.dataset.theme = resolved
  document.documentElement.style.colorScheme = resolved
})()
