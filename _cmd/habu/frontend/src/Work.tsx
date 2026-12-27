import { useState } from "react";
import { Group, type AppStatus, type Found } from "../bindings/github.com/secondarykey/habu/status";
import type { Failure } from "./App";
import { t } from "./text";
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
            <h2>{t.failedTitle}</h2>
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
          <h1>{t.doingTitle}</h1>
          <span>{t.doingHint}</span>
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
              <span className="push">{unpushed(a) > 0 && t.unpushedN(unpushed(a))}</span>
              <span className="last">{when(a.lastActivity)}</span>
            </li>
          ))}
        </ul>
        {doing.length === 0 && <p className="none">{t.none}</p>}
      </section>

      <section>
        <div className="heading">
          <h2>{t.pushTitle}</h2>
          <span>{t.pushHint}</span>
        </div>
        <div className="tiles">
          {push.map((a) => (
            <button key={a.name} onClick={() => onSelect(a.name)}>
              <span className="name"><Name app={a} /></span>
              <span className="push">{unpushed(a)}</span>
            </button>
          ))}
        </div>
        {push.length === 0 && <p className="none">{t.none}</p>}
      </section>

      {ahead.length > 0 && (
        <section>
          <div className="heading">
            <h2>{t.aheadTitle}</h2>
            <span>{t.aheadHint}</span>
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
            <h2>{t.unfetchedTitle}</h2>
            <span>{t.unfetchedHint}</span>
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
            <h2>{showStale ? "▾" : "▸"} {t.staleTitle} {stale.length}</h2>
            <span>{t.staleHint}</span>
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
            <h2>{t.foundTitle}</h2>
            <span>{t.foundHint}</span>
          </div>
          <ul className="list">
            {found.map((f) => (
              <li key={f.dir}>
                <span>{f.name}</span>
                <span className="mono sub wrap">{f.dir}</span>
                <button className="button tiny end" onClick={() => onRegister(f.dir)}>{t.add}</button>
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
      {changes(app).length > 0 && <span className="dirty">{t.uncommittedN(changes(app).length)}</span>}
      {unpushed(app) > 0 && <span className="push">{t.unpushedN(unpushed(app))}</span>}
      {unmerged(app).length > 0 && <span className="branch">{t.unmergedN(unmerged(app).length)}</span>}
      {inTrees + loose > 0 && <span className="branch">worktree {inTrees + loose}</span>}
    </span>
  );
}
