import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@wailsio/runtime"; // これが無いと、タイトルバーを持ってウィンドウを動かせない
import { App as api, type State } from "../bindings/github.com/secondarykey/habu/api";
import App from "./App";
import DocWindow from "./DocWindow";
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

// F5 と Ctrl+R で画面を読み込み直すと、はじめから全部を調べ直してしまう
window.addEventListener("keydown", (e) => {
  if (e.key === "F5" || (e.ctrlKey && e.key.toLowerCase() === "r")) e.preventDefault();
});

const query = new URLSearchParams(location.search); // main.go の openDoc が付ける
const doc = query.get("doc");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {doc ? <DocWindow app={query.get("app") ?? ""} path={doc} failure={failure} /> : <App first={first} failure={failure} />}
  </StrictMode>,
);
