import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@wailsio/runtime"; // これが無いと、タイトルバーを持ってウィンドウを動かせない
import { App as api, type State } from "../bindings/github.com/secondarykey/habu/api";
import App from "./App";
import { apply } from "./Settings";
import { setLanguage } from "./text";
import { message } from "./view";
import "./style.css";

// 言語とテーマが決まってから描く。先に描くと、別の色や言葉が一瞬見える
let first: State | null = null;
let failure = "";
try {
  first = await api.State();
  apply(first);
} catch (e) {
  failure = message(e);
  setLanguage(navigator.language.startsWith("ja") ? "ja" : "en");
  document.documentElement.dataset.theme = "system";
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App first={first} failure={failure} />
  </StrictMode>,
);
