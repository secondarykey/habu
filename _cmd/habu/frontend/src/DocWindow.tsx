import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import Doc from "./Doc";
import Reading from "./Reading";

type Props = {
  app: string;
  path: string; // はじめに出す Markdown
  failure: string; // 設定を読めなかった理由。読めていれば空
};

/** Markdown を読むだけのウィンドウ */
export default function DocWindow({ app, path, failure }: Props) {
  const [now, setNow] = useState(path); // 今出しているもの
  const nowRef = useRef(now);
  nowRef.current = now;
  const [reads, setReads] = useState(0); // 読み直した回数
  const [opens, setOpens] = useState(0); // はじめに出すものに戻した回数
  const [notice, setNotice] = useState(failure);
  const read = () => setReads((n) => n + 1);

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
    >
      {() => <Doc key={opens} app={app} path={path} version={reads} onNotice={setNotice} onPath={setNow} />}
    </Reading>
  );
}
