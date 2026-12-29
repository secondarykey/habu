import { useEffect, useRef, useState } from "react";
import { Events, Window } from "@wailsio/runtime";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import Doc from "./Doc";
import { UPDATE_ICON } from "./icons";
import { apply } from "./Settings";
import { t } from "./text";
import Titlebar from "./Titlebar";
import { message, titleOf } from "./view";

type Props = {
  app: string;
  path: string; // はじめに出す Markdown
  failure: string; // 設定を読めなかった理由。読めていれば空
};

/** Markdown を読むだけのウィンドウ。main.go の openDoc が開く */
export default function DocWindow({ app, path, failure }: Props) {
  const [now, setNow] = useState(path); // 今出しているもの
  const nowRef = useRef(now);
  nowRef.current = now;
  const [reads, setReads] = useState(0); // 読み直した回数
  const [opens, setOpens] = useState(0); // はじめに出すものに戻した回数
  const [notice, setNotice] = useState(failure);
  const [, redraw] = useState(0);
  const title = `${now} - ${titleOf(app)}`;

  useEffect(() => {
    Window.SetTitle(title);
  }, [title]);
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 5000);
    return () => clearTimeout(timer);
  }, [notice]);
  useEffect(() => {
    const offs = [
      // 設定か、OS のテーマが変わった
      Events.On("settings", () => {
        api.State().then((s) => {
          apply(s);
          redraw((n) => n + 1);
        }).catch((e) => setNotice(message(e)));
      }),
      // 同じものを、もう一度開こうとした
      Events.On("doc", (e) => {
        if (e.data !== location.search.slice(1)) return;
        if (nowRef.current !== path) setOpens((n) => n + 1);
        else setReads((n) => n + 1);
      }),
      // 元のウィンドウで、課題を直した
      Events.On("todo", (e) => {
        if (e.data === app) setReads((n) => n + 1);
      }),
    ];
    return () => offs.forEach((off) => off());
  }, [app, path]);

  return (
    <div className="window">
      <Titlebar>
        <span className="title-text" title={title}><strong>{now}</strong> {titleOf(app)}</span>
        <button className="update" onClick={() => setReads((n) => n + 1)} onDoubleClick={(e) => e.stopPropagation()} aria-label={t.updateReadme} title={t.updateReadme}>{UPDATE_ICON}</button>
      </Titlebar>
      <main className="reading">
        <Doc key={opens} app={app} path={path} version={reads} onNotice={setNotice} onPath={setNow} />
      </main>
      <div className="notices">{notice && <div className="notice" role="alert">{notice}</div>}</div>
    </div>
  );
}
