import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { App as api, type Opener } from "../bindings/github.com/secondarykey/habu/api";
import { Group, Part, type AppStatus, type Command, type CommitDetail, type Detail, type Forward, type MergedBranch, type Report, type Worktree } from "../bindings/github.com/secondarykey/habu/status";
import { State as RunState, type Run } from "../bindings/github.com/secondarykey/habu/runs";
import type { OpenIn } from "./App";
import CommitTodo from "./CommitTodo";
import Confirm from "./Confirm";
import DocPicker from "./DocPicker";
import Files from "./Files";
import Fold from "./Fold";
import Graph, { guessHeight, remember } from "./Graph";
import { EDIT_ICON, GITHUB_ICON, LOG_ICON, RUN_ICON, STAR_ICON, UPDATE_ICON, WINDOW_ICON } from "./icons";
import { Edit } from "./Register";
import RunMark from "./RunMark";
import OpenDoc from "./OpenDoc";
import OpenerIcon, { type Icons } from "./OpenerIcon";
import { t } from "./text";
import TodoList, { AddTodo, DoneList, editable, listless, sorted, type OnTodo } from "./TodoList";
import { Name } from "./Work";
import { AGENTS_MAX, AGENTS_WARN, baseName, chooseFolder, folderOf, kb, mainKept, merged, message, openerName, runText, splitBranches, stamp, titleOf, todoPath, total, unmerged, unpushed, versions, when, whereMerged, workflows, worktrees } from "./view";

const SHOW = "habu.show"; // 下に出すものを覚えておく。どのプロジェクトでも同じ
type Show = "both" | "changes" | "todos";
const savedShow = (): Show => {
  const s = localStorage.getItem(SHOW);
  return s === "changes" || s === "todos" ? s : "both";
};

const OLD_FETCH = 7 * 24 * 60 * 60 * 1000; // これより前の origin と比べているときは、色を付けて知らせる

type Props = {
  app: AppStatus;
  generated: string; // 全体を調べ直した時刻。変わったら、ここも調べ直す
  terminal: string; // ターミナルを開くボタンの名前。空なら出さない
  openers: Opener[]; // フォルダを開くボタン
  icons: Icons;
  groups: string[];
  commands: Command[]; // どれかのプロジェクトに登録してあるコマンド。書くときの候補
  todoEdits: number; // TODO.md を書き換えた回数。変わったら、未コミットも調べ直す
  on: OnTodo;
  onOpen: OpenIn;
  runs: Run[]; // このプロジェクトで、コマンドごとに最後に動かしたもの
  onRun: (c: Command) => void;
  onLog: (command: string) => void;
  onFavorite: (name: string, value: boolean) => Promise<void>;
  onEdited: (name: string, report: Report | null) => void;
  onRemoved: (name: string, report: Report | null) => void;
};

// 1つのリポジトリ。アプリを切り替えるたびに作り直される(App.tsx の key)。
export default function Repo({ app, generated, terminal, openers, icons, groups, commands, todoEdits, on, onOpen, runs, onRun, onLog, onFavorite, onEdited, onRemoved }: Props) {
  const { onApp, onNotice } = on;
  const [detail, setDetail] = useState<Detail | null>(null);
  const [comparing, setComparing] = useState(false); // 「ブランチ」を開いている。グラフは、開いているときだけ調べる
  const graph = detail?.graph;
  const shownGraph = useRef(graph); // 開いて見ているグラフ
  shownGraph.current = comparing ? graph : null;
  const drawn = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (graph && drawn.current) remember(app.dir, drawn.current.offsetHeight);
  }, [app.dir, graph]);
  const [version, setVersion] = useState(0);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [updating, setUpdating] = useState<Part[]>([]); // 調べ直している欄
  const [fetchError, setFetchError] = useState<{ text: string; at: number } | null>(null); // origin から取得できなかった理由
  const [graphError, setGraphError] = useState(""); // グラフを調べ直せなかった理由。前のグラフを出したままにしている
  const [picked, setPicked] = useState("");
  const pickedNow = useRef("");
  const [editing, setEditing] = useState(""); // 登録を変更しているときの、はじめに入れておくフォルダ
  const [commit, setCommit] = useState<CommitDetail | null>(null);
  const [asking, setAsking] = useState<MergedBranch | null>(null); // 消してよいか聞いているブランチ
  const [deleting, setDeleting] = useState(""); // 消しているブランチ
  const [moving, setMoving] = useState(false); // 手元の main か今のブランチを進めている
  const [forwarding, setForwarding] = useState<Forward | null>(null); // 進めてよいか聞いている、今のブランチ
  const [deleted, setDeleted] = useState<{ name: string; hash: string }[]>([]); // ここで消したブランチ。作り直せるように、画面を離れるまで出しておく
  const [show, setShow] = useState(savedShow); // 下に、未コミット・未push と TODO.md のどちらを出すか
  const [starring, setStarring] = useState(false); // お気に入りを変えている
  const turn = useRef(0); // 後から頼んだものだけを使う
  const shown = useRef(true); // まだこのアプリを出しているか

  // 全部を調べ直した結果を出す
  const showDetail = (d: Detail) => {
    const last = shownGraph.current;
    setDetail({ ...d, graph: d.graph ?? last ?? null });
    if (!d.graph && last) update(Part.PartGraph); // 調べ直すあいだも、前のものを出しておく
    setVersion((v) => v + 1);
    setError("");
    if (d.app) onApp(d.app);
  };

  const load = useCallback(async () => {
    const mine = ++turn.current;
    setLoading(true);
    try {
      const d = await api.Detail(app.name);
      if (d && mine === turn.current) showDetail(d);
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

  // 1つの欄だけを調べ直す。origin との差は、origin から取得してから。quiet なら、取得のときに名前やパスワードを聞かない
  const update = async (part: Part, quiet = false) => {
    setUpdating((p) => [...p, part]);
    try {
      if (part === Part.PartOrigin && app.git?.remote) {
        try {
          await (quiet ? api.FetchQuiet(app.name) : api.Fetch(app.name));
          setFetchError(null);
        } catch (e) {
          // 取得できなくても、手元で変わった分は出す
          setFetchError({ text: message(e), at: Date.now() });
          if (!quiet && shown.current) onNotice(message(e));
        }
      }
      if (!shown.current) return;
      const d = await api.Update(app.name, part);
      if (!d || !shown.current) return;
      setDetail((old) => (old ? { ...old, app: d.app, work: d.work ?? old.work, graph: d.graph ?? old.graph, ...(d.push && { push: d.push, pushes: d.pushes }) } : old));
      if (d.work || d.push) setVersion((v) => v + 1);
      if (d.graph) setGraphError("");
      if (d.app) onApp(d.app);
    } catch (e) {
      if (part === Part.PartOrigin || part === Part.PartGraph) setGraphError(message(e));
      if (shown.current) onNotice(message(e));
    } finally {
      setUpdating((p) => p.filter((x) => x !== part));
    }
  };
  // 開いたときに出ているものを最新だと思うので、開くたびに origin から取得して調べ直す
  const openBranches = (open: boolean) => {
    setComparing(open);
    if (open && app.git && !updating.includes(Part.PartOrigin)) update(Part.PartOrigin, true);
  };
  // 取得には時間がかかるので、まだグラフが無ければ、手元で分かる分を先に出す
  useEffect(() => {
    if (comparing && detail && !graph && app.git && (app.git.remote || !updating.includes(Part.PartOrigin))) update(Part.PartGraph);
  }, [comparing, detail, graph]);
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
  const unfetched = fetchError && !(Date.parse(app.git?.fetchedAt ?? "") > fetchError.at) ? fetchError.text : ""; // あとでほかから取得できていれば、もう出さない
  const renewing = loading || updating.includes(Part.PartOrigin); // 「ブランチ」の、グラフのほかも調べ直している
  const redrawing = renewing || updating.includes(Part.PartGraph);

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

  const deleteBranch = async (name: string) => {
    setAsking(null);
    setDeleting(name);
    try {
      const r = await api.DeleteBranch(app.name, name);
      if (!r || !shown.current) return;
      setDeleted((d) => [...d, { name, hash: r.hash }]);
      if (r.app) onApp(r.app);
      update(Part.PartGraph);
    } catch (e) {
      if (!shown.current) return;
      onNotice(message(e));
      await update(Part.PartBranches); // 前に調べたときと変わっている
      if (shown.current) update(Part.PartGraph);
    } finally {
      if (shown.current) setDeleting("");
    }
  };

  const updateMain = async () => {
    setMoving(true);
    try {
      const next = await api.UpdateMain(app.name);
      if (!shown.current) return;
      if (next) onApp(next);
      update(Part.PartGraph);
    } catch (e) {
      if (!shown.current) return;
      onNotice(message(e));
      await update(Part.PartBranches); // 前に調べたときと変わっている
    } finally {
      if (shown.current) setMoving(false);
    }
  };

  const updateCurrent = async (name: string) => {
    setForwarding(null);
    setMoving(true);
    try {
      const d = await api.UpdateCurrent(app.name, name);
      if (d && shown.current) showDetail(d); // ファイルも変わっている
    } catch (e) {
      if (!shown.current) return;
      onNotice(message(e));
      await load(); // 前に調べたときと変わっている
    } finally {
      if (shown.current) setMoving(false);
    }
  };

  const choose = (next: Show) => {
    localStorage.setItem(SHOW, next);
    setShow(next);
  };
  const star = async () => {
    setStarring(true);
    await onFavorite(app.name, !app.favorite);
    if (shown.current) setStarring(false);
  };
  // フォルダを移したか名前を変えたとき。選んだものを入れて編集を開き、名前なども直してから保存できるようにする
  const relocate = async () => {
    const dir = await chooseFolder(t.chooseProject);
    if (dir && shown.current) setEditing(dir);
  };
  const starHint = (app.favorite ? t.unfavorite : t.favorite)(titleOf(app.name));

  const edited = (name: string, next: Report | null) => {
    setEditing("");
    onEdited(name, next);
    if (name === app.name) load(); // 変える前に頼んでいた分は使わない
  };
  const g = app.git;
  const main = g?.main && (!g.main.current || g.main.ahead > 0) ? g.main : null; // 今のブランチとして進められるなら、そちらの行に出す
  const todos = app.todos ?? [];
  const noTodo = !todos.some((f) => f.label === app.name); // すぐ下に TODO.md が無い(中のフォルダにはあるかもしれない)
  const trees = worktrees(app);
  const { branches, done } = splitBranches(app);
  const others = branches.length + done.length;
  const agents = app.agents > AGENTS_MAX ? "danger" : app.agents > AGENTS_WARN ? "dirty" : "";
  const written: [string, ReactNode][] = [
    [t.summary, app.summary],
    [t.state, app.state],
    [t.release, app.release],
    [t.memo, app.memo && <span className="memo">{app.memo}</span>],
    [t.lastActivity, app.lastActivity && when(app.lastActivity)],
    [t.folder, <span className="mono">{app.dir}</span>],
  ];
  const setup = ([
    [t.tech, (app.tech ?? []).join(" ")],
    [t.version, versions(app).length > 0 && <span className="versions">{versions(app).map((v, i) => <span key={i}><span>{v.value}</span><span className="sub">{v.path}</span></span>)}</span>],
    [t.copies, t.list(app.setup?.sync ?? [])],
    [t.latestTag, app.setup?.tag],
    [t.build, t.list(app.setup?.build ?? [])],
    [".github", workflows(app)],
    ["AGENTS.md", app.agents >= 0 && <span className={agents}>{kb(app.agents)}</span>],
  ] as [string, ReactNode][]).filter(([, v]) => v);
  const brief = t.list([versions(app)[0]?.value, app.summary].filter((x) => !!x).map(String));
  const loose = trees.reduce((n, w) => n + w.looseCommits, 0);
  const changes = trees.reduce((n, w) => n + w.changes, 0);
  const work = detail?.work ?? [];
  const push = detail?.push ?? [];
  const oldFetch = !g?.fetchedAt || Date.now() - Date.parse(g.fetchedAt) > OLD_FETCH;
  // いつの origin と比べているか。開くと取得し直すので、更新ボタンは開いた中にだけ、これと並べて置く
  const fetched = g?.remote && <span className={(oldFetch || unfetched) && !fetching ? "dirty" : ""}>{fetching ? t.fetching : unfetched ? t.fetchFailed(when(g.fetchedAt)) : g.fetchedAt ? t.fetchedAt(when(g.fetchedAt)) : t.neverFetched}</span>;

  return (
    <div className="page">
      <header className="repo-head">
        <div className="title-row">
          <div className="named">
            <h1><Name app={app} /></h1>
            <button className="star" aria-pressed={app.favorite} onClick={star} disabled={starring} aria-label={t.favorites} title={starHint}>{STAR_ICON}</button>
            {g?.github && <button className="github" onClick={() => onOpen(app.name, "github")} aria-label={t.openGitHub(g.github)} title={t.openGitHub(g.github)}>{GITHUB_ICON}</button>}
          </div>
          <div className="reads">
            {app.readme && <span className="beside">{app.readme}<OpenDoc app={app.name} path={app.readme} onNotice={onNotice} /></span>}
            {app.group !== Group.Error && <span className="beside">{t.docs}<DocPicker app={app.name} onNotice={onNotice} /></span>}
            {g?.lastCommit && <span className="beside">{t.news}<button className="update" onClick={() => api.OpenNews(app.name).catch((e) => onNotice(message(e)))} aria-label={t.openNews} title={t.openNews}>{WINDOW_ICON}</button></span>}
          </div>
        </div>
        <div className="buttons">
          {(app.commands ?? []).map((c) => {
            const r = runs.find((x) => x.name === c.name);
            const news = r && (r.state === RunState.Running || r.unseen); // 終わったことに気づいたら、成否は出さない
            const hint = news ? `${runText(r)} ${when(r.end ?? r.start)}\n${t.openLog(c.name)}` : t.openLog(c.name);
            return (
              <span key={c.name} className="command">
                <button className="button run" onClick={() => onRun(c)} disabled={r?.state === RunState.Running} title={c.command}>{RUN_ICON}<span className="line">{c.name}</span></button>
                {r && <button className="button icon" onClick={() => onLog(c.name)} aria-label={hint} title={hint}>{news ? <RunMark state={r.state} /> : LOG_ICON}</button>}
              </span>
            );
          })}
          {openers.filter((o) => o.id !== "terminal" || terminal).map((o) => {
            const name = openerName(o, terminal);
            return <button key={o.id} className="button icon" onClick={() => onOpen(app.name, o.id)} aria-label={t.openIn(name)} title={t.openIn(name)}><OpenerIcon id={o.id} name={name} icons={icons} /></button>;
          })}
        </div>
      </header>

      {(error || app.group === Group.Error) && (
        <div className="error" role="alert">
          <strong>{t.scanFailed}</strong><span>{error || app.error}</span>
          <button className="link" onClick={load} disabled={loading}>{t.retry}</button>
          {app.missing && !editing && <button className="link" onClick={relocate} title={t.relocateHint}>{t.relocate}</button>}
        </div>
      )}

      <div className="panel folds">
        <Fold
          title={t.about}
          path=""
          summary={<>
            {brief && <span className="text" title={app.summary}>{brief}</span>}
            {agents && <span className={agents}>AGENTS.md {kb(app.agents)}</span>}
          </>}
          action={
            <span className="buttons">
              <button className="update" onClick={() => setEditing(editing ? "" : app.dir)} aria-expanded={!!editing} aria-label={t.editHint} title={t.editHint}>{EDIT_ICON}</button>
              {setup.length > 0 && updateButton(Part.PartSetup, t.updateSetup)}
            </span>
          }
        >
          <dl className="about">
            {[...written.filter(([, v]) => v), ...setup].map(([k, v]) => <div key={k}><dt>{k}</dt><dd className="wrap">{v}</dd></div>)}
          </dl>
        </Fold>
        {editing && <Edit key={editing} app={app} dir={editing} groups={groups} known={commands} onDone={edited} onRemoved={onRemoved} onCancel={() => setEditing("")} />}
        {g && (
          <Fold
            title={t.originTitle}
            onOpen={openBranches}
            summary={<>
              <span className="strong">{originText(app)}</span>
              {!comparing && others > 0 && <span>{t.branchesN(others)}</span>}
              {!comparing && trees.length > 0 && <span>worktree {trees.length}</span>}
              {!comparing && loose > 0 && <span className="danger">{t.loose(loose)}</span>}
              {!comparing && changes > 0 && <span className="dirty">{t.treeChanges(changes)}</span>}
            </>}
            action={!comparing && fetched}
          >
            <div className="remotes">
              <div className="mono sub wrap">
                {(g.remotes ?? []).map((r) => (
                  <div key={r.name}>
                    {r.name}: {r.url}
                    {(r.push ?? []).map((u) => <div key={u}>{r.name}(push): {u}</div>)}
                  </div>
                ))}
              </div>
              <div className="fetch">
                {fetched}
                {updateButton(Part.PartOrigin, g.remote ? t.updateOrigin : t.updateGraph)}
              </div>
            </div>
            {unfetched && !fetching && (
              <div className="unfresh" role="alert">
                <span>{unfetched}</span>
                <button className="link" onClick={() => update(Part.PartOrigin)} disabled={loading} title={t.updateOrigin}>{t.retry}</button>
              </div>
            )}
            {graphError && !redrawing && (
              <div className="unfresh" role="alert">
                <strong>{t.graphFailed}</strong>
                <span>{graphError}</span>
              </div>
            )}
            {(main || g.forward) && (
              <div className={"unfresh behind" + (renewing ? " old" : "")} role="status">
                <strong>{t.notCaughtUp((main ?? g.forward)!.upstream)}</strong>
                {main && (
                  <div>
                    <span className="mono">{main.name}</span>
                    <span>{t.behindN(main.behind)}</span>
                    {main.movable
                      ? <button className="button tiny" onClick={updateMain} disabled={moving || renewing} title={t.mainForwardHint(main.name, main.upstream)}>{t.forward(main.name)}</button>
                      : <span className="sub">{mainKept(main)}</span>}
                  </div>
                )}
                {g.forward && (
                  <div>
                    <span className="mono">{g.forward.name}</span>
                    <span>{g.forward.merges === g.forward.behind ? t.mergeMissing : t.behindN(g.forward.behind)}</span>
                    <button className="button tiny" onClick={() => setForwarding(g.forward)} disabled={moving || renewing} title={t.forwardHint(g.forward.upstream)}>{t.forward(g.forward.name)}</button>
                  </div>
                )}
              </div>
            )}
            {!graph && (loading || updating.includes(Part.PartGraph)) && g.lastCommit && (
              <div className="loading" role="status" style={{ height: guessHeight(app) }}>
                <i className="spinner" />
                {t.scanning}
              </div>
            )}
            {graph && (graph.lanes ?? []).length > 0 && (
              <div className={"drawn" + (redrawing || graphError ? " old" : "")} ref={drawn}>
                <Graph data={graph} merged={merged(app)} picked={picked} remote={!!g.remote} onPick={pick} />
                {redrawing && <div className="redrawing" role="status"><i className="spinner" />{fetching ? t.fetching : t.scanning}</div>}
              </div>
            )}
            {g.lastCommit && (
              <div className={"last-commit" + (renewing ? " old" : "")}>
                <span className="mono">{g.lastCommit.hash}</span>
                <span>{when(g.lastCommit.time)}</span>
                <span className="text" title={g.lastCommit.subject}>{g.lastCommit.subject}</span>
              </div>
            )}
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
            {(others > 0 || trees.length > 0 || deleted.length > 0) && (
              <div className={"branches" + (renewing ? " old" : "")}>
                <div className="halves">
                  <Fold
                    title={t.branchesTitle}
                    opened
                    summary={<span>{t.list([branches.length && t.unmergedN(branches.length), done.length && t.mergedN(done.length)].filter((x) => !!x).map(String)) || t.none}</span>}
                  >
                    {others > 0 && (
                      <ul className="list">
                        {branches.map((b) => (
                          <li key={b.name} title={b.last.subject}>
                            <span className="mono wrap">{b.name}</span>
                            <span className="end branch">{t.notMerged(b.commits)}</span>
                          </li>
                        ))}
                        {done.map((m) => (
                          <li key={m.name} className="merged" title={m.safe ? t.deletableHint(m.name) : m.last.subject}>
                            <span className="mono wrap">{m.name}</span>
                            <span className={"end " + (m.safe ? "safe" : "sub")}>{m.safe ? t.deletable : t.check}</span>
                            {m.safe && <button className="button tiny delete" onClick={() => setAsking(m)} disabled={!!deleting} aria-label={t.branchDeleteOf(m.name)}>{t.branchDelete}</button>}
                            <span className="why wrap"><span className="mono">{m.last.hash}</span> {whereMerged(m)}</span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </Fold>
                  <Fold
                    title="worktree"
                    opened
                    summary={<>
                      <span>{trees.length ? t.items(trees.length) : t.none}</span>
                      {loose > 0 && <span className="danger">{t.loose(loose)}</span>}
                      {changes > 0 && <span className="dirty">{t.uncommittedN(changes)}</span>}
                    </>}
                  >
                    {trees.length > 0 && <ul className="list">{trees.map((w) => <Tree key={w.path} app={app} tree={w} />)}</ul>}
                  </Fold>
                </div>
                <div className="deleted" role="status">{deleted.map((d) => <p key={d.name + d.hash} className="sub wrap">{t.branchDeleted(d.name, d.hash)}</p>)}</div>
              </div>
            )}
          </Fold>
        )}
      </div>

      {asking && createPortal(
        <Confirm
          title={t.branchDeleteTitle(asking.name)}
          lines={[asking.notIn ? t.branchOnlyHere(asking.in, asking.notIn) : t.branchKept(asking.in), ...(g?.remote ? [t.branchOriginStays] : [])]}
          action={t.branchDelete}
          danger
          onDone={() => deleteBranch(asking.name)}
          onCancel={() => setAsking(null)}
        />,
        document.body,
      )}

      {forwarding && createPortal(
        <Confirm
          title={t.forwardTitle(forwarding.name, forwarding.upstream)}
          lines={[
            t.forwardFiles(forwarding.upstream),
            ...((g?.changes ?? []).length ? [t.forwardKeeps] : []),
            forwarding.upstream === `origin/${forwarding.name}` ? t.forwardNoPush : t.forwardAhead(forwarding.name),
          ]}
          action={t.forward(forwarding.name)}
          onDone={() => updateCurrent(forwarding.name)}
          onCancel={() => setForwarding(null)}
        />,
        document.body,
      )}

      <div className="shows" role="group" aria-label={t.shows}>
        {([["both", t.showBoth], ["changes", t.showChanges], ["todos", "TODO"]] as [Show, string][]).map(([x, label]) => (
          <button key={x} className="chip" aria-pressed={show === x} onClick={() => choose(x)}>{label}</button>
        ))}
      </div>

      {/* 書きかけの課題が残るように、出したまま隠す */}
      <div className={"columns" + (show === "both" ? "" : " one")}>
        <div hidden={show === "todos"} key={show === "changes" ? "changes" : "both"}>
          {g && (detail || !error) && (
            <Fold title={t.uncommitted} opened={show === "changes"} tone={(detail ? work : g.changes ?? []).length ? "dirty" : ""} summary={<span>{!detail ? t.scanning : work.length ? total(work) : t.none}</span>} action={updateButton(Part.PartWork, t.updateWork)}>
              {work.length > 0 && <Files app={app.name} source="work" files={work} version={version} />}
            </Fold>
          )}
          {g && (detail ? detail.pushes : !error && unpushed(app) > 0) && (
            <Fold title={t.unpushed} opened={show === "changes"} tone="push" summary={<span>{!detail ? t.scanning : push.length ? total(push) : t.noFileDiff}</span>}>
              {push.length > 0 && <Files app={app.name} source="push" files={push} version={version} />}
            </Fold>
          )}
          {!g && app.group === Group.NoGit && <p className="none">{t.notInGit}</p>}
        </div>
        <div hidden={show === "changes"}>
          {noTodo && (
            <Fold title="TODO.md" path={todos.length ? titleOf(app.name) : ""} opened={!todos.length} summary={<span>{t.none}</span>} action={updateButton(Part.PartTodos, t.updateTodos)}>
              {app.group !== Group.Error && <AddTodo app={app} on={on} />}
            </Fold>
          )}
          {todos.map((f) => (
            <Fold
              key={f.file}
              title="TODO.md"
              path={todos.length > 1 || noTodo ? folderOf(app, f) || titleOf(app.name) : ""}
              opened
              beside={<CommitTodo app={app} todo={f} on={on} onDone={load} />}
              summary={<>{!f.free && <span>{t.left(f.items?.length ?? 0)}</span>}{(f.free || listless(f)) && <span className="dirty">{t.free}</span>}</>}
              action={<span className="buttons"><OpenDoc app={app.name} path={todoPath(app, f)} onNotice={onNotice} />{updateButton(Part.PartTodos, t.updateTodos)}</span>}
            >
              {(f.free || listless(f)) && <p className="none">{t.freeHint}</p>}
              {!f.free && <TodoList app={app} todo={f} items={sorted(f.items ?? [])} on={on} />}
              {editable(f) && <AddTodo app={app} todo={f} on={on} />}
              <DoneList app={app} todo={f} on={on} />
            </Fold>
          ))}
        </div>
      </div>
    </div>
  );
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

/** worktree 1つと、そこで使っているブランチ */
function Tree({ app, tree: w }: { app: AppStatus; tree: Worktree }) {
  const open = unmerged(app).find((b) => b.name === w.branch);
  const m = merged(app).find((b) => b.name === w.branch);
  const state = open ? t.notMerged(open.commits) : m && whereMerged({ ...m, worktree: w.missing ? m.worktree : "" }); // 使っている worktree は、この行のもの
  return (
    <li className="merged" title={w.path}>
      <span className="mono wrap">{baseName(w.path)}</span>
      <span className="end">
        {w.missing && <span className="sub">{t.missing}</span>}
        {w.looseCommits > 0 && <span className="danger">{t.loose(w.looseCommits)}</span>}
        {w.changes > 0 && <span className="dirty">{t.uncommittedN(w.changes)}</span>}
        {!w.missing && !w.looseCommits && !w.changes && <span className="sub">{t.cleanTree}</span>}
      </span>
      {w.branch && <span className="why wrap"><span className="mono">{w.branch}</span> {state && <span className={open ? "branch" : ""}>{state}</span>}</span>}
    </li>
  );
}
