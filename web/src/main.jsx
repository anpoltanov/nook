import { render } from "preact"
import { App } from "./app.jsx"
import "./fonts.css"
import "./styles.css"

render(<App />, document.getElementById("app"))

if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js").catch(() => {})
}
