import { useCallback, useEffect, useRef, useState } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { Group, Part, type AppStatus, type CommitDetail, type Detail, type File, type Report } from "../bindings/github.com/secondarykey/habu/status";
import type { OpenIn } from "./App";
import Doc from "./Doc";
import Files from "./Files";
import Fold from "./Fold";
import Graph, { guessHeight, remember } from "./Graph";
import { UPDATE_ICON } from "./icons";
import { Edit, Remove } from "./Register";
import { t } from "./text";
import TodoList, { AddTodo, DoneList, editable, listless, sorted, type OnTodo } from "./TodoList";
import { Name } from "./Work";
import { AGENTS_MAX, AGENTS_WARN, baseName, kb, merged, message, stamp, unmerged, unpushed, versions, when, whereMerged, workflows, worktrees } from "./view";

const OLD_FETCH = 7 * 24 * 60 * 60 * 1000; // これより前の origin と比べているときは、色を付けて知らせる

type Props = {
  app: AppStatus;
  generated: string; // 全体を調べ直した時刻。変わったら、ここも調べ直す
  terminal: string; // ターミナルを開くボタンの名前。空なら出さない
  groups: string[];
  todoEdits: number; // TODO.md を書き換えた回数。変わったら、未コミットも調べ直す
  on: OnTodo;
  onOpen: OpenIn;
  onEdited: (name: string, report: Report | null) => void;
  onRemoved: (name: string, report: Report | null) => void;
};

// 1つのリポジトリ。アプリを切り替えるたびに作り直される(App.tsx の key)。
export default function Repo({ app, generated, terminal, groups, todoEdits, on, onOpen, onEdited, onRemoved }: Props) {
  const { onApp, onNotice } = on;
  const [detail, setDetail] = useState<Detail | null>(null);
  const graph = detail?.graph;
  const drawn = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (graph && drawn.current) remember(app.dir, drawn.current.offsetHeight);
  }, [app.dir, graph]);
  const [version, setVersion] = useState(0);
  const [reads, setReads] = useState(0); // README を読み直した回数
  const [reading, setReading] = useState(app.readme); // README の欄に出している Markdown。別のウィンドウで開くもの
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [updating, setUpdating] = useState<Part[]>([]); // 調べ直している欄
  const [picked, setPicked] = useState("");
  const pickedNow = useRef("");
  const [asking, setAsking] = useState<"" | "edit" | "remove">(""); // 登録の変更か削除を聞いている
  const [commit, setCommit] = useState<CommitDetail | null>(null);
  const turn = useRef(0); // 後から頼んだものだけを使う
  const shown = useRef(true); // まだこのアプリを出しているか

  const load = useCallback(async () => {
    const mine = ++turn.current;
    setLoading(true);
    try {
      const d = await api.Detail(app.name);
      if (!d || mine !== turn.current) return;
      setDetail(d);
      setVersion((v) => v + 1);
      setError("");
      if (d.app) onApp(d.app);
    } catch (e) {
      if (mine === turn.current) setError(message(e));
    } finally {
      if (mine === turn.current) setLoading(false);
    }
  }, [app.name, onApp]);

  useEffect(() => {
    load();
    return () => {
      turn.current++;
    };
  }, [load, generated]);

  useEffect(() => {
    shown.current = true;
    return () => {
      shown.current = false;
    };
  }, []);

  // 1つの欄だけを調べ直す。origin との差は、origin から取得してから
  const update = async (part: Part) => {
    setUpdating((p) => [...p, part]);
    try {
      if (part === Part.PartOrigin && app.git?.remote) {
        // 取得できなくても、手元で変わった分は出す
        await api.Fetch(app.name).catch((e) => shown.current && onNotice(message(e)));
      }
      if (!shown.current) return;
      const d = await api.Update(app.name, part);
      if (!d || !shown.current) return;
      setDetail((old) => (old ? { ...old, app: d.app, work: d.work ?? old.work, graph: d.graph ?? old.graph, ...(d.push && { push: d.push, pushes: d.pushes }) } : old));
      if (d.work || d.push) setVersion((v) => v + 1);
      if (d.app) onApp(d.app);
    } catch (e) {
      if (shown.current) onNotice(message(e));
    } finally {
      setUpdating((p) => p.filter((x) => x !== part));
    }
  };
  const seenEdits = useRef(todoEdits);
  useEffect(() => {
    if (seenEdits.current === todoEdits) return;
    seenEdits.current = todoEdits;
    if (app.git) update(Part.PartWork);
  });
  const updateButton = (part: Part, hint: string) => (
    <button className={"update" + (updating.includes(part) ? " busy" : "")} onClick={() => update(part)} disabled={loading || updating.includes(part)} aria-label={hint} title={hint}>{UPDATE_ICON}</button>
  );
  const fetching = updating.includes(Part.PartOrigin) && !!app.git?.remote;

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
  const noTodo = !todos.some((f) => f.label === app.name); // すぐ下に TODO.md が無い(中のフォルダにはあるかもしれない)
  const trees = worktrees(app);
  const branches = unmerged(app);
  const done = merged(app);
  const setup = [
    [t.tech, (app.tech ?? []).join(" ")],
    [t.version, t.list(versions(app).map((v) => t.versionIn(v.value, v.path)))],
    [t.copies, t.list(app.setup?.sync ?? [])],
    [t.latestTag, app.setup?.tag],
    [t.build, t.list(app.setup?.build ?? [])],
    [".github", workflows(app)],
    ["AGENTS.md", app.agents < 0 ? "" : kb(app.agents)],
  ].filter(([, v]) => v);
  const agents = app.agents > AGENTS_MAX ? "danger" : app.agents > AGENTS_WARN ? "dirty" : "";
  const brief = t.list([...new Set(versions(app).map((v) => v.value)), app.setup?.tag && t.tagIs(app.setup.tag)].filter((x) => !!x).map(String));
  // 版もタグも技術も無ければ、調べて分かったものの1つ目
  const other = setup.find(([k]) => k !== "AGENTS.md" || !agents);
  const loose = trees.reduce((n, w) => n + w.looseCommits, 0);
  const changes = trees.reduce((n, w) => n + w.changes, 0);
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
            <button className="button tiny" onClick={() => ask("edit")} aria-expanded={asking === "edit"} title={t.editHint}>{t.edit}</button>
            <button className="button tiny delete" onClick={() => ask("remove")} aria-expanded={asking === "remove"} title={t.removeHint}>{t.remove}</button>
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
              {app.release && <span>{t.releaseAt(app.release)}</span>}
              {app.lastActivity && <span>{t.lastActivity(when(app.lastActivity))}</span>}
            </p>
          )}
          {app.memo && <p className="memo">{app.memo}</p>}
        </div>
        <div className="buttons">
          <button className="button" onClick={() => onOpen(app.name, "claude")}>{t.openClaude}</button>
          <button className="button" onClick={() => onOpen(app.name, "code")}>VS Code</button>
          <button className="button" onClick={() => onOpen(app.name, "folder")}>{t.folder}</button>
          {terminal && <button className="button" onClick={() => onOpen(app.name, "terminal")}>{terminal}</button>}
          {g?.github && <button className="button" onClick={() => onOpen(app.name, "github")}>GitHub</button>}
        </div>
      </header>
      {asking === "edit" && <Edit app={app} groups={groups} onDone={edited} onCancel={() => setAsking("")} />}
      {asking === "remove" && <Remove app={app} onDone={onRemoved} onCancel={() => setAsking("")} />}

      {(error || app.group === Group.Error) && (
        <div className="error" role="alert"><strong>{t.scanFailed}</strong><span>{error || app.error}</span><button className="link" onClick={load} disabled={loading}>{t.retry}</button></div>
      )}

      {g && (
        <section className="panel">
          <div className="heading">
            <h2>{t.originTitle}</h2>
            <span className="strong">{originText(app)}</span>
            <div className="fetch end">
              {g.remote && <span className={oldFetch && !fetching ? "dirty" : ""}>{fetching ? t.fetching : g.fetchedAt ? t.fetchedAt(when(g.fetchedAt)) : t.neverFetched}</span>}
              {updateButton(Part.PartOrigin, g.remote ? t.updateOrigin : t.updateGraph)}
            </div>
          </div>
          {!detail && !error && g.lastCommit && (
            <div className="loading" role="status" style={{ height: guessHeight(app) }}>
              <i className="spinner" />
              {t.scanning}
            </div>
          )}
          {graph && (graph.lanes ?? []).length > 0 && (
            <div className="drawn" ref={drawn}>
              <Graph data={graph} merged={done} picked={picked} remote={!!g.remote} onPick={pick} />
            </div>
          )}
          {g.lastCommit && (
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
                <h2>{t.picked}</h2>
                <span>{total(commit.files ?? [])}</span>
                <button className="button tiny end" onClick={() => pick(picked)}>{t.close}</button>
              </div>
              <p>{commit.commit.subject}</p>
              <div className="sub"><span className="mono">{commit.commit.hash}</span>　{stamp(commit.commit.time)}　{commit.author}</div>
              {commit.body && <pre>{commit.body}</pre>}
              <Files key={picked} app={app.name} source={picked} files={commit.files ?? []} version={0} />
            </section>
          )}
          {g && (detail || !error) && (
            <Fold title={t.uncommitted} tone={(detail ? work : g.changes ?? []).length ? "dirty" : ""} summary={<span>{!detail ? t.scanning : work.length ? total(work) : t.none}</span>} action={updateButton(Part.PartWork, t.updateWork)}>
              {work.length > 0 && <Files app={app.name} source="work" files={work} version={version} />}
            </Fold>
          )}
          {g && (detail ? detail.pushes : !error && unpushed(app) > 0) && (
            <Fold title={t.unpushed} tone="push" summary={<span>{!detail ? t.scanning : push.length ? total(push) : t.noFileDiff}</span>}>
              {push.length > 0 && <Files app={app.name} source="push" files={push} version={version} />}
            </Fold>
          )}
          {!g && app.group === Group.NoGit && <p className="none">{t.notInGit}</p>}
          {app.readme && (
            <Fold
              title={app.readme}
              summary={null}
              action={<>
                <button className="update reread" onClick={() => setReads((n) => n + 1)} aria-label={t.updateReadme} title={t.updateReadme}>{UPDATE_ICON}</button>
                <button className="update" onClick={() => api.OpenDoc(app.name, reading || app.readme).catch((e) => onNotice(message(e)))} aria-label={t.openWindow} title={t.openWindow}>
                  <svg width="16" height="16" viewBox="0 0 16 16"><path d="M6.5 3H3V13H13V9.5M9 2.5H13.5V7M13.2 2.8L7.5 8.5" /></svg>
                </button>
              </>}
            >
              <Doc app={app.name} path={app.readme} version={version + reads} onNotice={onNotice} onPath={setReading} />
            </Fold>
          )}
        </div>
        <div>
          {setup.length > 0 && (
            <Fold
              title={t.setupTitle}
              summary={<>
                <span>{brief || (app.tech ?? []).join(" ") || other?.join(" ")}</span>
                {agents && <span className={agents}>AGENTS.md {kb(app.agents)}</span>}
              </>}
              action={updateButton(Part.PartSetup, t.updateSetup)}
            >
              <dl className="setup">{setup.map(([k, v]) => <div key={k}><dt>{k}</dt><dd className={"wrap " + (k === "AGENTS.md" ? agents : "")}>{v}</dd></div>)}</dl>
            </Fold>
          )}
          {(branches.length > 0 || done.length > 0 || trees.length > 0) && (
            <Fold
              title={t.branchesTitle}
              summary={<>
                <span>{t.list([branches.length && t.unmergedN(branches.length), done.length && t.mergedN(done.length), trees.length && `worktree ${trees.length}`].filter((x) => !!x).map(String))}</span>
                {loose > 0 && <span className="danger">{t.loose(loose)}</span>}
                {changes > 0 && <span className="dirty">{t.uncommittedN(changes)}</span>}
              </>}
              action={updateButton(Part.PartBranches, t.updateBranches)}
            >
              <ul className="list">
                {branches.map((b) => (
                  <li key={b.name}>
                    <span className="mono wrap">{b.name}</span>
                    <span className="end branch">{t.notMerged(b.commits)}</span>
                  </li>
                ))}
                {done.map((m) => (
                  <li key={m.name} className="merged" title={m.safe ? t.deletableHint(m.name) : m.last.subject}>
                    <span className="mono wrap">{m.name}</span>
                    <span className={"end " + (m.safe ? "safe" : "sub")}>{m.safe ? t.deletable : m.worktree && !m.worktreeMissing ? t.inUse : t.check}</span>
                    <span className="why wrap"><span className="mono">{m.last.hash}</span> {whereMerged(m)}</span>
                  </li>
                ))}
                {trees.map((w) => (
                  <li key={w.path} title={w.path}>
                    <span className="mono wrap">{baseName(w.path)}</span>
                    <span className="end">
                      {w.missing && <span className="sub">{t.missing}</span>}
                      {w.looseCommits > 0 && <span className="danger">{t.loose(w.looseCommits)}</span>}
                      {w.changes > 0 && <span className="dirty">{t.uncommittedN(w.changes)}</span>}
                      {!w.missing && !w.looseCommits && !w.changes && <span className="sub">{t.cleanTree}</span>}
                    </span>
                  </li>
                ))}
              </ul>
            </Fold>
          )}
          {noTodo && (
            <Fold title="TODO.md" path={todos.length ? app.name : ""} opened={!todos.length} summary={<span>{t.none}</span>} action={updateButton(Part.PartTodos, t.updateTodos)}>
              {app.group !== Group.Error && <AddTodo app={app} on={on} />}
            </Fold>
          )}
          {todos.map((f) => (
            <Fold
              key={f.file}
              title="TODO.md"
              path={todos.length > 1 || noTodo ? f.label : ""}
              opened
              summary={<>{!f.free && <span>{t.left(f.items?.length ?? 0)}</span>}{(f.free || listless(f)) && <span className="dirty">{t.free}</span>}</>}
              action={updateButton(Part.PartTodos, t.updateTodos)}
            >
              {(f.free || listless(f)) && <p className="none">{t.freeHint}</p>}
              {!f.free && <TodoList app={app} todo={f} items={sorted(f.items ?? [])} on={on} />}
              {editable(f) && <AddTodo app={app} todo={f} on={on} />}
              <DoneList app={app} todo={f} on={on} />
              <button className="more" onClick={() => api.OpenTodo(app.name, f.file).catch((e) => onNotice(message(e)))}>{t.openTodo}</button>
            </Fold>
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
  const parts: string[] = [];
  if (known.length) parts.push(t.filesN(known.length, sum("add"), sum("del")));
  if (added) parts.push(t.newN(added));
  return t.list(parts);
}

function originText(app: AppStatus): string {
  const g = app.git!;
  if (!g.lastCommit) return t.noCommits;
  if (!g.remote) return t.noOrigin;
  const n = unpushed(app);
  const where = g.branch || t.here;
  const behind = g.behind ? t.andBehind(g.upstream, g.behind) : "";
  if (n) return t.notOnOrigin(where, n) + behind;
  // 別の名前のブランチとしてだけ push してある
  if (g.ahead) return t.aheadOf(g.upstream, g.ahead) + behind;
  return t.allOnOrigin + behind;
}
