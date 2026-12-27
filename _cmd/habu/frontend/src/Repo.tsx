import { useCallback, useEffect, useRef, useState } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { Group, type AppStatus, type CommitDetail, type Detail, type File, type Report } from "../bindings/github.com/secondarykey/habu/status";
import type { OpenIn } from "./App";
import Files from "./Files";
import Graph from "./Graph";
import { Edit, Remove } from "./Register";
import { Name } from "./Work";
import { AGENTS_MAX, AGENTS_WARN, baseName, kb, message, stamp, unmerged, unpushed, versions, when, workflows, worktrees } from "./view";

const OLD_FETCH = 7 * 24 * 60 * 60 * 1000; // これより前の origin と比べているときは、色を付けて知らせる

type Props = {
  app: AppStatus;
  generated: string; // 全体を調べ直した時刻。変わったら、ここも調べ直す
  terminal: string; // ターミナルを開くボタンの名前。空なら出さない
  groups: string[];
  onApp: (app: AppStatus) => void;
  onOpen: OpenIn;
  onNotice: (text: string) => void;
  onEdited: (name: string, report: Report | null) => void;
  onRemoved: (name: string, report: Report | null) => void;
};

// 1つのリポジトリ。アプリを切り替えるたびに作り直される(App.tsx の key)。
export default function Repo({ app, generated, terminal, groups, onApp, onOpen, onNotice, onEdited, onRemoved }: Props) {
  const [detail, setDetail] = useState<Detail | null>(null);
  const [version, setVersion] = useState(0);
  const [error, setError] = useState("");
  const [fetching, setFetching] = useState(false);
  const [picked, setPicked] = useState("");
  const pickedNow = useRef("");
  const [asking, setAsking] = useState<"" | "edit" | "remove">(""); // 登録の変更か削除を聞いている
  const [commit, setCommit] = useState<CommitDetail | null>(null);
  const turn = useRef(0); // 後から頼んだものだけを使う

  const show = useCallback(
    async (ask: () => PromiseLike<Detail | null>) => {
      const mine = ++turn.current;
      const d = await ask();
      if (!d || mine !== turn.current) return;
      setDetail(d);
      setVersion(mine);
      setError("");
      if (d.app) onApp(d.app);
    },
    [onApp],
  );

  const load = useCallback(() => {
    show(() => api.Detail(app.name)).catch((e) => setError(message(e)));
  }, [show, app.name]);

  useEffect(() => {
    load();
    return () => {
      turn.current++;
    };
  }, [load, generated]);

  // ほかのアプリで直して戻ってきたら、調べ直す
  useEffect(() => {
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);

  const fetchOrigin = async () => {
    setFetching(true);
    try {
      await show(() => api.Fetch(app.name));
    } catch (e) {
      onNotice(message(e));
    } finally {
      setFetching(false);
    }
  };

  const pick = (hash: string) => {
    const next = hash === picked ? "" : hash;
    pickedNow.current = next;
    setPicked(next);
    setCommit(null);
    if (!next) return;
    api
      .Commit(app.name, next)
      .then((c) => pickedNow.current === next && setCommit(c))
      .catch((e) => onNotice(message(e)));
  };

  const ask = (what: "edit" | "remove") => setAsking(asking === what ? "" : what);
  const edited = (name: string, next: Report | null) => {
    setAsking("");
    onEdited(name, next);
    if (name === app.name) load(); // 変える前に頼んでいた分は使わない
  };
  const g = app.git;
  const todos = app.todos ?? [];
  const trees = worktrees(app);
  const branches = unmerged(app);
  const setup = [
    ["技術", (app.tech ?? []).join(" ")],
    ["版", versions(app).map((v) => `${v.value}(${v.path})`).join("、")],
    ["書き写し", (app.setup?.sync ?? []).join("、")],
    ["最新タグ", app.setup?.tag],
    ["ビルド", (app.setup?.build ?? []).join("、")],
    [".github", workflows(app)],
    ["AGENTS.md", app.agents < 0 ? "" : kb(app.agents)],
  ].filter(([, v]) => v);
  const agents = app.agents > AGENTS_MAX ? "danger" : app.agents > AGENTS_WARN ? "dirty" : "";
  const work = detail?.work ?? [];
  const push = detail?.push ?? [];
  const oldFetch = !g?.fetchedAt || Date.now() - Date.parse(g.fetchedAt) > OLD_FETCH;

  return (
    <div className="page">
      <header className="repo-head">
        <div>
          <h1><Name app={app} /></h1>
          <div className="registration">
            <span className="mono sub">{app.dir}</span>
            <button className="button tiny" onClick={() => ask("edit")} aria-expanded={asking === "edit"} title="グループ・名前・状態・概要・公開先・メモを変更する">変更</button>
            <button className="button tiny delete" onClick={() => ask("remove")} aria-expanded={asking === "remove"} title="登録を削除する">削除</button>
          </div>
          {(g?.remotes ?? []).map((r) => (
            <div key={r.name} className="mono sub wrap">
              {r.name}: {r.url}
              {(r.push ?? []).map((u) => <div key={u}>{r.name}(push): {u}</div>)}
            </div>
          ))}
          {app.summary && <p>{app.summary}</p>}
          {(app.state || app.release || app.lastActivity) && (
            <p className="notes">
              {app.state && <span>{app.state}</span>}
              {app.release && <span>公開先: {app.release}</span>}
              {app.lastActivity && <span>最後に動いた日: {when(app.lastActivity)}</span>}
            </p>
          )}
          {app.memo && <p className="memo">{app.memo}</p>}
        </div>
        <div className="buttons">
          <button className="button" onClick={() => onOpen(app.name, "claude")}>Claude Code で開く</button>
          <button className="button" onClick={() => onOpen(app.name, "code")}>VS Code</button>
          <button className="button" onClick={() => onOpen(app.name, "folder")}>フォルダ</button>
          {terminal && <button className="button" onClick={() => onOpen(app.name, "terminal")}>{terminal}</button>}
          {g?.github && <button className="button" onClick={() => onOpen(app.name, "github")}>GitHub</button>}
        </div>
      </header>
      {asking === "edit" && <Edit app={app} groups={groups} onDone={edited} onCancel={() => setAsking("")} />}
      {asking === "remove" && <Remove app={app} onDone={onRemoved} onCancel={() => setAsking("")} />}

      {(error || app.group === Group.Error) && (
        <div className="error" role="alert"><strong>調べられませんでした</strong><span>{error || app.error}</span></div>
      )}

      {g && (
        <section className="panel">
          <div className="heading">
            <h2>origin との差</h2>
            <span className="strong">{originText(app)}</span>
            {g.remote && (
              <div className="fetch end">
                <span className={oldFetch ? "dirty" : ""}>{g.fetchedAt ? `origin は ${when(g.fetchedAt)} に取得` : "origin を取得した記録が無い"}</span>
                <button className="button tiny" onClick={fetchOrigin} disabled={fetching}>{fetching ? "取得しています" : "取得し直す"}</button>
              </div>
            )}
          </div>
          {!detail && !error && <p className="loading">調べています</p>}
          {detail?.graph && (detail.graph.lanes ?? []).length > 0 && (
            <Graph data={detail.graph} picked={picked} remote={!!g.remote} onPick={pick} />
          )}
          {detail && g.lastCommit && (
            <div className="last-commit">
              <span className="mono">{g.lastCommit.hash}</span>
              <span>{when(g.lastCommit.time)}</span>
              <span className="text" title={g.lastCommit.subject}>{g.lastCommit.subject}</span>
            </div>
          )}
        </section>
      )}

      <div className="columns">
        <div>
          {picked && commit && (
            <section className="commit">
              <div className="heading">
                <h2>選んだコミット</h2>
                <span>{total(commit.files ?? [])}</span>
                <button className="button tiny end" onClick={() => pick(picked)}>閉じる</button>
              </div>
              <p>{commit.commit.subject}</p>
              <div className="sub"><span className="mono">{commit.commit.hash}</span>　{stamp(commit.commit.time)}　{commit.author}</div>
              {commit.body && <pre>{commit.body}</pre>}
              <Files key={picked} app={app.name} source={picked} files={commit.files ?? []} version={0} />
            </section>
          )}
          {g && detail && (
            <section>
              <div className="heading">
                <h2 className={work.length ? "dirty" : ""}>未コミット</h2>
                <span>{work.length ? total(work) : "ありません"}</span>
              </div>
              {work.length > 0 && <Files app={app.name} source="work" files={work} version={version} />}
            </section>
          )}
          {g && detail?.pushes && (
            <section>
              <div className="heading">
                <h2 className="push">push すると出ていくもの</h2>
                <span>{push.length ? total(push) : "ファイルの差はありません"}</span>
              </div>
              {push.length > 0 && <Files app={app.name} source="push" files={push} version={version} />}
            </section>
          )}
          {!g && app.group === Group.NoGit && <p className="none">Git で管理していません。</p>}
        </div>
        <div>
          {setup.length > 0 && (
            <section>
              <div className="heading"><h2>版とビルド</h2></div>
              <dl className="setup">{setup.map(([k, v]) => <div key={k}><dt>{k}</dt><dd className={"wrap " + (k === "AGENTS.md" ? agents : "")}>{v}</dd></div>)}</dl>
            </section>
          )}
          {(branches.length > 0 || trees.length > 0) && (
            <section>
              <div className="heading">
                <h2>ほかのブランチと worktree</h2>
              </div>
              <ul className="list">
                {branches.map((b) => (
                  <li key={b.name}>
                    <span className="mono wrap">{b.name}</span>
                    <span className="end branch">{b.commits} コミット取り込み前</span>
                  </li>
                ))}
                {trees.map((w) => (
                  <li key={w.path} title={w.path}>
                    <span className="mono wrap">{baseName(w.path)}</span>
                    <span className="end">
                      {w.missing && <span className="sub">フォルダが無い</span>}
                      {w.looseCommits > 0 && <span className="danger">どのブランチにも無い {w.looseCommits} コミット</span>}
                      {w.changes > 0 && <span className="dirty">未コミット {w.changes}</span>}
                      {!w.missing && !w.looseCommits && !w.changes && <span className="sub">worktree・変更なし</span>}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {todos.length === 0 && (
            <section>
              <div className="heading"><h2>TODO.md</h2><span>ありません</span></div>
            </section>
          )}
          {todos.map((t) => (
            <section key={t.file}>
              <div className="heading">
                <h2>{todos.length > 1 ? `TODO.md(${t.label})` : "TODO.md"}</h2>
                <span>{t.free ? "自由な書き方なので、ファイルを直接見てください" : `残り ${t.items?.length ?? 0} 件`}</span>
              </div>
              <ul className="list">
                {[...(t.items ?? [])].sort((a, b) => Number(b.doing) - Number(a.doing)).map((i) => (
                  <li key={i.number}>
                    <span className={"tag" + (i.doing ? " doing" : "")}>{i.doing ? "作業中" : i.number}</span>
                    <span className="wrap">{i.text}</span>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </div>
    </div>
  );
}

function total(files: File[]): string {
  const known = files.filter((f) => f.status !== "??");
  const added = files.length - known.length; // Git にまだ入れていないので、行数は分からない
  const sum = (k: "add" | "del") => known.reduce((n, f) => n + f[k], 0);
  return [known.length && `${known.length} ファイル　+${sum("add")} −${sum("del")}`, added && `新しいもの ${added} 件`].filter(Boolean).join("、");
}

function originText(app: AppStatus): string {
  const g = app.git!;
  if (!g.lastCommit) return "まだコミットがありません";
  if (!g.remote) return "origin が無く、この PC にだけあります";
  const n = unpushed(app);
  const where = g.branch || "今の場所";
  const behind = g.behind ? `、${g.upstream} にあって手元に無いコミットが ${g.behind} 個` : "";
  if (n) return `${where} に、origin に無いコミットが ${n} 個${behind}`;
  // 別の名前のブランチとしてだけ push してある
  if (g.ahead) return `${g.upstream} より ${g.ahead} 個先(コミットは origin の別のブランチにある)${behind}`;
  return `origin に無いコミットはありません${behind}`;
}
