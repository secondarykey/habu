import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@wailsio/runtime"; // これが無いと、タイトルバーを持ってウィンドウを動かせない
import App from "./App";
import "./style.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
