import { useEffect, useRef, useState, type ReactNode } from "react";
import { Events, Window } from "@wailsio/runtime";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { UPDATE_ICON } from "./icons";
import { apply } from "./Settings";
import { t } from "./text";
import Titlebar from "./Titlebar";
import { message, titleOf } from "./view";

type Props = {
  app: string;
  name: () => string; // 今出しているもの。言語が変わったら作り直せるように、関数で受け取る
  notice: string; // 知らせること。無ければ空
  onNotice: (text: string) => void;
  onUpdate: () => void; // 読み直すボタン
  onAgain: () => void; // 同じものを、もう一度開こうとした
  beside?: ReactNode; // 上の帯の、名前の前に置くボタン
  side?: ReactNode; // 左に出す一覧
  children: () => ReactNode;
};

/** 読むだけのウィンドウの枠。main.go の read が開く */
export default function Reading({ app, name, notice, onNotice, onUpdate, onAgain, beside, side, children }: Props) {
  const [, redraw] = useState(0);
  const title = `${name()} - ${titleOf(app)}`;
  const again = useRef(onAgain);
  again.current = onAgain;

  useEffect(() => {
    Window.SetTitle(title);
  }, [title]);
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => onNotice(""), 5000);
    return () => clearTimeout(timer);
  }, [notice, onNotice]);
  useEffect(() => {
    const offs = [
      // 設定か、OS のテーマが変わった
      Events.On("settings", () => {
        api.State().then((s) => {
          apply(s);
          redraw((n) => n + 1);
        }).catch((e) => onNotice(message(e)));
      }),
      Events.On("again", (e) => {
        if (e.data === location.search.slice(1)) again.current();
      }),
    ];
    return () => offs.forEach((off) => off());
  }, [onNotice]);

  return (
    <div className="window">
      <Titlebar>
        {beside}
        <span className="title-text" title={title}><strong>{name()}</strong> {titleOf(app)}</span>
        <button className="update" onClick={onUpdate} onDoubleClick={(e) => e.stopPropagation()} aria-label={t.updateReadme} title={t.updateReadme}>{UPDATE_ICON}</button>
      </Titlebar>
      <div className="body">
        {side}
        <main className="reading">{children()}</main>
      </div>
      <div className="notices">{notice && <div className="notice" role="alert">{notice}</div>}</div>
    </div>
  );
}
