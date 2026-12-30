import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { App as api, type CommandLog } from "../bindings/github.com/secondarykey/habu/api";
import { State } from "../bindings/github.com/secondarykey/habu/runs";
import Reading from "./Reading";
import RunMark from "./RunMark";
import { t } from "./text";
import { message, runText, stamp, took } from "./view";

const POLL = 1000; // 出力を読み直す間隔(ミリ秒)

type Props = {
  app: string;
  command: string; // ボタンの名前
  failure: string; // 設定を読めなかった理由。読めていれば空
};

/** コマンドの出力を読むウィンドウ。動いている間は、続きが出る */
export default function LogWindow({ app, command, failure }: Props) {
  const [id, setId] = useState(""); // 選んだもの。空なら、最後に動かしたもの
  const [log, setLog] = useState<CommandLog | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState(failure);
  const [stopping, setStopping] = useState("");
  const have = useRef(""); // 今出している出力の Mark
  const wanted = useRef(id);
  wanted.current = id;
  const pre = useRef<HTMLPreElement>(null);

  const load = useCallback(async () => {
    try {
      const l = await api.CommandLog(app, command, wanted.current, have.current);
      if (!l || (wanted.current && l.run.id !== wanted.current)) return; // 待つ間に、別のものを選んだ
      if (!l.same) have.current = l.mark;
      setLog((old) => (l.same && old ? { ...l, text: old.text } : l));
      setError("");
    } catch (e) {
      setError(message(e));
    }
  }, [app, command]);
  useEffect(() => {
    load();
    const timer = setInterval(load, POLL);
    return () => clearInterval(timer);
  }, [load, id]);

  // 終わりを見ているときは、足された分を追いかける。さかのぼって読んでいるときは動かさない
  const end = useRef(true);
  const run = log?.run;
  useLayoutEffect(() => {
    const box = pre.current?.closest("main");
    if (!box) return;
    const watch = () => {
      end.current = box.scrollHeight - box.scrollTop - box.clientHeight < 24;
    };
    box.addEventListener("scroll", watch);
    return () => box.removeEventListener("scroll", watch);
  }, [!!log]);
  useLayoutEffect(() => {
    end.current = true;
  }, [run?.id]);
  useLayoutEffect(() => {
    const box = pre.current?.closest("main");
    if (box && end.current) box.scrollTop = box.scrollHeight;
  }, [log?.text, run?.id]);

  const again = () => {
    setId("");
    wanted.current = "";
    load();
  };
  const stop = async (target: string) => {
    setStopping(target);
    try {
      await api.StopCommand(app, target);
      await load();
    } catch (e) {
      setNotice(message(e));
    } finally {
      setStopping("");
    }
  };

  return (
    <Reading app={app} name={() => t.logOf(command)} notice={notice} onNotice={setNotice} onUpdate={load} onAgain={again}>
      {() => (
        <div className="log">
          {error && <div className="error" role="alert"><span>{error}</span></div>}
          {log && run && (
            <>
              <div className="news-bar">
                <select value={run.id} onChange={(e) => setId(e.target.value)} aria-label={t.logRuns}>
                  {(log.history ?? []).map((r) => <option key={r.id} value={r.id}>{stamp(r.start)} {runText(r)}</option>)}
                </select>
                <span className="now" role="status"><RunMark state={run.state} />{runText(run)}{run.end && <span className="sub">{took(run)}</span>}</span>
                {run.state === State.Running && <button className="button small delete end" onClick={() => stop(run.id)} disabled={stopping === run.id}>{t.stopRun}</button>}
              </div>
              <p className="mono sub wrap">{run.dir}&gt; {run.command}</p>
              {log.cut && <p className="sub">{t.logCut}</p>}
              <pre ref={pre}>{log.text}</pre>
            </>
          )}
        </div>
      )}
    </Reading>
  );
}
