import { useState } from "react";
import { Group, type AppStatus, type Found } from "../bindings/github.com/secondarykey/habu/status";
import type { Failure } from "./App";
import { behind, changes, remains, shortName, unmerged, unpushed, when, worktrees } from "./view";

type Props = { apps: AppStatus[]; found: Found[]; failures: Failure[]; onSelect: (name: string) => void; onRegister: (dir: string) => void };

const newest = (a: AppStatus, b: AppStatus) => Date.parse(b.lastActivity ?? "0") - Date.parse(a.lastActivity ?? "0");

export default function Work({ apps, found, failures, onSelect, onRegister }: Props) {
  const [showStale, setShowStale] = useState(false);
  const of = (g: Group) => apps.filter((a) => a.group === g);
  const failed = of(Group.Error);
  const doing = of(Group.Doing).sort(newest);
  const push = of(Group.Push).sort((a, b) => unpushed(b) - unpushed(a));
  const stale = of(Group.Stale).sort(newest);
  const ahead = apps.filter((a) => behind(a) > 0).sort((a, b) => behind(b) - behind(a));
  const unfetched = failures.flatMap((f) => apps.filter((a) => a.name === f.name && !(Date.parse(a.git?.fetchedAt ?? "") > f.at)).map((app) => ({ app, error: f.error })));

  return (
    <div className="page">
      {failed.length > 0 && (
        <section>
          <div className="heading">
            <h2>調べられなかったもの</h2>
          </div>
          <ul className="failed">
            {failed.map((a) => (
              <li key={a.name}>
                <button className="link" onClick={() => onSelect(a.name)}><Name app={a} /></button>
                <span>{a.error}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section>
        <div className="heading">
          <h1>手が途中</h1>
          <span>作業中の課題、未コミット、取り込んでいないブランチがあるもの</span>
        </div>
        <ul className="rows">
          {doing.map((a) => (
            <li key={a.name}>
              <div className="who">
                <button className="link" onClick={() => onSelect(a.name)}><Name app={a} /></button>
                <div className="sub">{a.git?.branch}</div>
              </div>
              <div className="remains">
                {remains(a).map((r, i) => (
                  <div key={i}>
                    <span className={"kind " + r.tone}>{r.kind}</span>
                    <span className="text" title={r.text}>{r.text}</span>
                  </div>
                ))}
              </div>
              <span className="push">{unpushed(a) > 0 && `未push ${unpushed(a)}`}</span>
              <span className="last">{when(a.lastActivity)}</span>
            </li>
          ))}
        </ul>
        {doing.length === 0 && <p className="none">ありません。</p>}
      </section>

      <section>
        <div className="heading">
          <h2>push するだけ</h2>
          <span>途中のものは無く、origin に無いコミットがあるもの</span>
        </div>
        <div className="tiles">
          {push.map((a) => (
            <button key={a.name} onClick={() => onSelect(a.name)}>
              <span className="name"><Name app={a} /></span>
              <span className="push">{unpushed(a)}</span>
            </button>
          ))}
        </div>
        {push.length === 0 && <p className="none">ありません。</p>}
      </section>

      {ahead.length > 0 && (
        <section>
          <div className="heading">
            <h2>origin が進んでいる</h2>
            <span>今のブランチに、まだ取り込んでいないコミットが origin にあるもの</span>
          </div>
          <div className="tiles">
            {ahead.map((a) => (
              <button key={a.name} onClick={() => onSelect(a.name)}>
                <span className="name"><Name app={a} /></span>
                <span className="branch">{behind(a)}</span>
              </button>
            ))}
          </div>
        </section>
      )}

      {unfetched.length > 0 && (
        <section>
          <div className="heading">
            <h2>origin を取得できなかったもの</h2>
            <span>ログインが要るときは、プロジェクトの画面の「取得し直す」で聞かれます</span>
          </div>
          <ul className="failed">
            {unfetched.map(({ app, error }) => (
              <li key={app.name}>
                <button className="link" onClick={() => onSelect(app.name)}><Name app={app} /></button>
                <span>{error}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {stale.length > 0 && (
        <section>
          <button className="fold" aria-expanded={showStale} onClick={() => setShowStale(!showStale)}>
            <h2>{showStale ? "▾" : "▸"} 置きっぱなし {stale.length}</h2>
            <span>30 日より長く動いていないのに、残っているものがあるもの</span>
          </button>
          {showStale && (
            <div className="stale">
              {stale.map((a) => (
                <button key={a.name} onClick={() => onSelect(a.name)}>
                  <span className="name"><Name app={a} /></span>
                  <Left app={a} />
                  <span className="last">{when(a.lastActivity)}</span>
                </button>
              ))}
            </div>
          )}
        </section>
      )}

      {found.length > 0 && (
        <section>
          <div className="heading">
            <h2>まだ登録していないリポジトリ</h2>
            <span>登録したものの中か、隣にあるもの</span>
          </div>
          <ul className="list">
            {found.map((f) => (
              <li key={f.dir}>
                <span>{f.name}</span>
                <span className="mono sub wrap">{f.dir}</span>
                <button className="button tiny end" onClick={() => onRegister(f.dir)}>登録</button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

/** グループは小さく添えて、名前のほうを目立たせる */
export function Name({ app }: { app: AppStatus }) {
  return <><small className="of">{app.category}/</small>{shortName(app)}</>;
}

/** 置きっぱなしのアプリに残っているもの。一番多い種類が分かればよいので、数だけ出す */
function Left({ app }: { app: AppStatus }) {
  const inTrees = worktrees(app).reduce((n, w) => n + w.changes, 0);
  const loose = worktrees(app).reduce((n, w) => n + w.looseCommits, 0);
  return (
    <span className="left">
      {changes(app).length > 0 && <span className="dirty">未コミット {changes(app).length}</span>}
      {unpushed(app) > 0 && <span className="push">未push {unpushed(app)}</span>}
      {unmerged(app).length > 0 && <span className="branch">取り込み前 {unmerged(app).length}</span>}
      {inTrees + loose > 0 && <span className="branch">worktree {inTrees + loose}</span>}
    </span>
  );
}
