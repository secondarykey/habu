import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { CommitDetail, News, NewsCommit } from "../bindings/github.com/secondarykey/habu/status";
import Files from "./Files";
import Reading from "./Reading";
import { t } from "./text";
import { message, total, when } from "./view";

const START = "*"; // Go の NewsStart。はじめから
const KINDS = ["feat", "fix", "perf"] as const;

type Props = {
  app: string;
  failure: string; // 設定を読めなかった理由。読めていれば空
};

/** タグから今までの変更点を読むウィンドウ。「変更点」は版ごとに、「差分」は全体をまとめて出す */
export default function NewsWindow({ app, failure }: Props) {
  const [news, setNews] = useState<News | null>(null);
  const [diff, setDiff] = useState(false); // 差分を出している
  const [version, setVersion] = useState(0); // 調べ直した回数
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState(failure);
  const turn = useRef(0); // 後から頼んだものだけを使う

  const load = useCallback(async (from: string) => {
    const mine = ++turn.current;
    setLoading(true);
    try {
      const n = await api.News(app, from);
      if (!n || mine !== turn.current) return;
      setNews(n);
      setVersion((v) => v + 1);
      setError("");
    } catch (e) {
      if (mine === turn.current) setError(message(e));
    } finally {
      if (mine === turn.current) setLoading(false);
    }
  }, [app]);
  useEffect(() => {
    load("");
    return () => {
      turn.current++;
    };
  }, [load]);
  const again = () => load(news?.from ?? "");

  return (
    <Reading app={app} name={() => t.news} notice={notice} onNotice={setNotice} onUpdate={again} onAgain={again}>
      {() => (
        <div className="doc news">
          {error && <div className="error" role="alert"><span>{error}</span><button className="link" onClick={() => load("")} disabled={loading}>{t.retry}</button></div>}
          {!news && loading && <div className="loading" role="status"><i className="spinner" />{t.scanning}</div>}
          {news && <Body app={app} news={news} diff={diff} version={version} loading={loading} onDiff={setDiff} onFrom={load} onNotice={setNotice} />}
        </div>
      )}
    </Reading>
  );
}

type BodyProps = {
  app: string;
  news: News;
  diff: boolean;
  version: number;
  loading: boolean;
  onDiff: (on: boolean) => void;
  onFrom: (from: string) => void;
  onNotice: (text: string) => void;
};

function Body({ app, news, diff, version, loading, onDiff, onFrom, onNotice }: BodyProps) {
  const tags = news.tags ?? [];
  const files = news.files ?? [];
  const only = news.only ?? [];
  const from = tags.find((x) => x.name === news.from);
  const branch = news.branch || t.here;
  const parts = news.parts ?? [];
  const n = parts.reduce((sum, p) => sum + (p.changes?.length ?? 0), 0);
  const older = from && (tags[tags.indexOf(from) + 1]?.name ?? START); // 1つ前の版
  const label = (name: string) => (name === START ? t.fromStart : name);

  return (
    <>
      <div className="news-bar">
        <select value={news.from} onChange={(e) => onFrom(e.target.value)} aria-label={t.newsFrom}>
          {tags.map((x) => <option key={x.name} value={x.name}>{t.newsTag(x.name, x.commits)}</option>)}
          <option value={START}>{t.fromStart}</option>
        </select>
        <span className="sub">{t.newsTo(branch)}</span>
        <div className="end" role="group" aria-label={t.shows}>
          <button className="chip" aria-pressed={!diff} onClick={() => onDiff(false)}>{t.news} <span>{news.cut ? `${n}+` : n}</span></button>
          <button className="chip" aria-pressed={diff} onClick={() => onDiff(true)}>{t.newsDiff} <span>{files.length}</span></button>
        </div>
      </div>
      <div className={"news-body" + (loading ? " old" : "")}>
        {from?.apart && <p className="sub">{t.newsApart(news.from, branch)}</p>}
        {diff ? (
          <section>
            <p className="sub">{files.length ? total(files) : t.noFileDiff}</p>
            {only.length > 0 && <p className="sub">{t.newsOnlyDiff(news.from, only.length)}</p>}
            {files.length > 0 && <Files key={news.source} app={app} source={news.source} files={files} version={version} />}
          </section>
        ) : (
          <>
            {parts.map((p) => {
              const names = p.tags ?? [];
              return (
                <section key={names.join(" ")}>
                  <h2>{names.length ? names.join(" ") : t.newsNow} <span className="of">{p.time ? when(p.time) : branch}</span></h2>
                  {p.changes?.length ? <Kinds app={app} changes={p.changes} onNotice={onNotice} /> : <p className="none">{t.none}</p>}
                </section>
              );
            })}
            {only.length > 0 && (
              <section>
                <h2>{t.newsOnly(news.from)}</h2>
                <Kinds app={app} changes={only} onNotice={onNotice} />
              </section>
            )}
            {news.cut ? <p className="sub">{t.newsCut(n)}</p> : older && <button className="more" onClick={() => onFrom(older)} disabled={loading}>{t.newsOlder(label(older))}</button>}
          </>
        )}
      </div>
    </>
  );
}

/** 機能・修正・速さに分けて出し、残りは畳む。分けられるものが無ければ、畳まずに出す */
function Kinds({ app, changes, onNotice }: { app: string; changes: NewsCommit[]; onNotice: (text: string) => void }) {
  const rest = changes.filter((c) => !c.kind);
  const list = (cs: NewsCommit[]) => <ul className="list">{cs.map((c) => <Row key={c.commit.hash} app={app} change={c} onNotice={onNotice} />)}</ul>;
  return (
    <>
      {KINDS.map((k) => {
        const cs = changes.filter((c) => c.kind === k);
        return cs.length > 0 && <div key={k} className="kind-of"><h3>{t.kinds[k]} <span className="of">{cs.length}</span></h3>{list(cs)}</div>;
      })}
      {rest.length > 0 && (rest.length === changes.length ? <div className="kind-of">{list(rest)}</div> : <Rest count={rest.length}>{() => list(rest)}</Rest>)}
    </>
  );
}

const ARROW = <path d="M3 1.5L7 5L3 8.5" />;

function Rest({ count, children }: { count: number; children: () => ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="kind-of done">
      <button className="title" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span>{t.kinds.rest} {count}</span>
        <svg className={open ? "open" : ""} width="10" height="10" viewBox="0 0 10 10">{ARROW}</svg>
      </button>
      {open && children()}
    </div>
  );
}

/** コミット1つ。押すと、本文と、そのコミットのファイルを出す */
function Row({ app, change: c, onNotice }: { app: string; change: NewsCommit; onNotice: (text: string) => void }) {
  const [open, setOpen] = useState(false);
  const [detail, setDetail] = useState<CommitDetail | null>(null);
  const toggle = () => {
    setOpen(!open);
    if (!open && !detail) api.Commit(app, c.commit.hash).then(setDetail).catch((e) => onNotice(message(e)));
  };
  const files = detail?.files ?? [];
  return (
    <li className="change">
      <button className="title" aria-expanded={open} onClick={toggle}>
        <span className="wrap">{c.commit.subject}</span>
        <svg className={open ? "open" : ""} width="10" height="10" viewBox="0 0 10 10">{ARROW}</svg>
      </button>
      <span className="end sub">{when(c.commit.time)}</span>
      {open && (
        <div className="inside">
          {c.body && <p>{c.body}</p>}
          <div className="sub"><span className="mono">{c.commit.hash}</span>　{detail && (files.length ? total(files) : t.noFileDiff)}</div>
          {files.length > 0 && <Files app={app} source={c.commit.hash} files={files} version={0} />}
        </div>
      )}
    </li>
  );
}
