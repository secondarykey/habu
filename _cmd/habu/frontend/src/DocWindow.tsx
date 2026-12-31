import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import Doc, { type Reader } from "./Doc";
import DocList from "./DocList";
import { LIST_ICON } from "./icons";
import Reading from "./Reading";
import Split from "./Split";
import { t } from "./text";

const LISTED = "habu.docs"; // 左の一覧を出すかを覚えておく

type Props = {
  app: string;
  path: string; // はじめに出す Markdown
  failure: string; // 設定を読めなかった理由。読めていれば空
};

/** Markdown を読むだけのウィンドウ。左の一覧で、ほかの Markdown に切り替えられる */
export default function DocWindow({ app, path, failure }: Props) {
  const [now, setNow] = useState(path); // 今出しているもの
  const nowRef = useRef(now);
  nowRef.current = now;
  const [reads, setReads] = useState(0); // 読み直した回数
  const [opens, setOpens] = useState(0); // はじめに出すものに戻した回数
  const [notice, setNotice] = useState(failure);
  const [listed, setListed] = useState(() => localStorage.getItem(LISTED) !== "off");
  const reader = useRef<Reader>(null);
  const read = () => setReads((n) => n + 1);
  const toggle = () => {
    localStorage.setItem(LISTED, listed ? "off" : "on");
    setListed(!listed);
  };

  // 元のウィンドウで、課題を直した
  useEffect(() => Events.On("todo", (e) => {
    if (e.data === app) read();
  }), [app]);

  return (
    <Reading
      app={app}
      name={() => now}
      notice={notice}
      onNotice={setNotice}
      onUpdate={read}
      onAgain={() => (nowRef.current !== path ? setOpens((n) => n + 1) : read())}
      beside={<button className="update list-toggle" onClick={toggle} onDoubleClick={(e) => e.stopPropagation()} aria-pressed={listed} aria-label={t.showDocs} title={t.showDocs}>{LIST_ICON}</button>}
      side={listed && (
        <>
          <nav className="docs-side" aria-label={t.docs}><DocList app={app} version={reads} now={now} onPick={(p) => reader.current?.open(p)} /></nav>
          <Split name="habu.docs.width" rest={320} />
        </>
      )}
    >
      {() => <Doc ref={reader} key={opens} app={app} path={path} version={reads} onNotice={setNotice} onPath={setNow} />}
    </Reading>
  );
}
