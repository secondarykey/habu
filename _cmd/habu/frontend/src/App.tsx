import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { App as api, type Settings as Values, type State, type TodoEdited } from "../bindings/github.com/secondarykey/habu/api";
import { State as RunState, type Run } from "../bindings/github.com/secondarykey/habu/runs";
import { Group, type AppStatus, type Command, type Folder, type Project, type Report } from "../bindings/github.com/secondarykey/habu/status";
import Confirm from "./Confirm";
import { Register } from "./Register";
import type { Icons } from "./OpenerIcon";
import Repo from "./Repo";
import RunMark from "./RunMark";
import Settings, { apply } from "./Settings";
import Sidebar from "./Sidebar";
import Split from "./Split";
import { t } from "./text";
import Titlebar from "./Titlebar";
import type { OnTodo } from "./TodoList";
import Todos from "./Todos";
import Work from "./Work";
import { baseName, chooseFolder, message, runText, stamp, titleOf, todoCount } from "./view";

const UNDO_TIME = 15000; // 「元に戻す」を出しておく時間
const OK_TIME = 10000; // 成功した印を出しておく時間(ミリ秒)
const RUN_POLL = 1000; // 動いているコマンドを見に行く間隔(ミリ秒)
const FETCHES = 8; // origin をまとめて取得するときに、同時に取得する数

const GEAR =
  "M6.8 3.1L6.9 1.1L9.1 1.1L9.2 3.1L10.6 3.7L12.1 2.3L13.7 3.9L12.3 5.4L12.9 6.8L14.9 6.9L14.9 9.1L12.9 9.2L12.3 10.6L13.7 12.1L12.1 13.7L10.6 12.3L9.2 12.9L9.1 14.9L6.9 14.9L6.8 12.9L5.4 12.3L3.9 13.7L2.3 12.1L3.7 10.6L3.1 9.2L1.1 9.1L1.1 6.9L3.1 6.8L3.7 5.4L2.3 3.9L3.9 2.3L5.4 3.7Z";

export type OpenIn = (app: string, where: string) => void; // where は Opener の id か "github"

export type Failure = { name: string; error: string; at: number };

type Page = "work" | "todos";

/** first は、開いたときに分かっていること。読めなければ null で、理由を failure に入れる */
export default function App({ first, failure }: { first: State | null; failure: string }) {
  const [terminal, setTerminal] = useState(first?.terminal ?? ""); // ターミナルの名前。開けなければ空
  const [report, setReport] = useState<Report | null>(first?.report ?? null);
  const [scanning, setScanning] = useState(false);
  const [error, setError] = useState(failure);
  const [selected, setSelected] = useState(""); // 開いているプロジェクト。空なら page を出す
  const [page, setPage] = useState<Page>("work");
  const [folder, setFolder] = useState<Folder | null>(null); // 選んで、登録しようとしているフォルダ
  const [settings, setSettings] = useState(first?.settings);
  const [icons, setIcons] = useState<Icons>(null); // 「開く」ボタンのアイコン
  const [setting, setSetting] = useState(false); // 設定を出しているか
  const [asking, setAsking] = useState<"" | "rescan" | "fetch">(""); // 全部にすることを、始めてよいか聞いている
  const [took, setTook] = useState(0); // 前に全体を調べ直すのにかかった時間(ミリ秒)。まだなら 0
  const [notice, setNotice] = useState(first?.notice ?? "");
  const [undo, setUndo] = useState<{ id: number; done: string } | null>(null); // 最後に TODO.md を書き換えたこと
  const [todoEdits, setTodoEdits] = useState(0);
  const [fetching, setFetching] = useState<{ done: number; total: number } | null>(null); // origin をまとめて取得している
  const [failures, setFailures] = useState<Failure[]>([]); // まとめて取得したときに、取得できなかったもの

  const [runs, setRuns] = useState<Run[]>([]); // コマンドごとに、最後に動かしたもの
  const [ran, setRan] = useState(0); // コマンドを動かした回数

  const busy = useRef(false);
  const again = useRef(false); // 調べている間に登録が変わったので、終わったらもう一度調べる
  const added = useRef(""); // 登録したばかりのアプリ。調べ終わったら開く
  const main = useRef<HTMLElement>(null);
  const seen = useRef(new Set<string>()); // 終わったことに気づいた、動かしたコマンド
  const shown = useRef((dir: string) => dir); // フォルダから、画面に出す名前
  const gear = useRef<HTMLButtonElement>(null);
  const asked = useRef<HTMLElement>(null); // 聞くのをやめたときに戻る所

  const refresh = useCallback(async () => {
    if (busy.current) return;
    busy.current = true;
    setScanning(true);
    do {
      again.current = false;
      const start = performance.now();
      try {
        const r = await api.Refresh();
        if (again.current) continue; // 前の登録で調べた結果なので使わない
        if (r) {
          setReport(r);
          setTook(performance.now() - start);
          if (added.current && r.apps?.some((a) => a?.name === added.current)) setSelected(added.current);
          added.current = "";
        }
        setError("");
      } catch (e) {
        setError(message(e));
      }
    } while (again.current);
    busy.current = false;
    setScanning(false);
  }, []);
  const rescan = useCallback(() => {
    again.current = true;
    refresh();
  }, [refresh]);

  useEffect(() => {
    if (first) refresh();
  }, [first, refresh]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 5000);
    return () => clearTimeout(timer);
  }, [notice]);

  useEffect(() => {
    if (!undo) return;
    const timer = setTimeout(() => setUndo(null), UNDO_TIME);
    return () => clearTimeout(timer);
  }, [undo]);

  // コマンドは画面とは別に動くので、終わったかどうかを見に行く。Habu を閉じている間に終わったものも、ここで分かる
  const running = runs.filter((r) => r.state === RunState.Running);
  const watching = running.length > 0;
  useEffect(() => {
    if (!first) return;
    const look = () => {
      api.CommandRuns()
        .then((x) => setRuns((x.latest ?? []).map((r) => (seen.current.has(r.id) ? { ...r, unseen: false } : r))))
        .catch((e) => setNotice(message(e)));
    };
    look();
    if (!watching) return;
    const timer = setInterval(look, RUN_POLL);
    return () => clearInterval(timer);
  }, [first, watching, ran]);
  // 終わったことに気づいたので、印と知らせを消す
  const see = (r: Run) => {
    seen.current.add(r.id);
    setRuns((old) => old.map((x) => (x.id === r.id ? { ...x, unseen: false } : x)));
    api.SeenCommand(r.dir, r.id).catch((e) => setNotice(message(e)));
  };
  const ended = runs.filter((r) => r.unseen);
  // 成功は、Habu を前に出してしばらくしたら、気づいたことにする。ほかのソフトを使っている間は残す
  const succeeded = ended.filter((r) => r.state === RunState.OK);
  useEffect(() => {
    if (!succeeded.length) return;
    let timer = 0;
    const stop = () => clearTimeout(timer);
    const start = () => {
      stop();
      timer = window.setTimeout(() => succeeded.forEach(see), OK_TIME);
    };
    if (document.hasFocus()) start();
    window.addEventListener("focus", start);
    window.addEventListener("blur", stop);
    return () => {
      stop();
      window.removeEventListener("focus", start);
      window.removeEventListener("blur", stop);
    };
  }, [succeeded.map((r) => r.id).join()]);
  const run = async (app: AppStatus, c: Command) => {
    try {
      await api.RunCommand(app.name, c);
    } catch (e) {
      setNotice(message(e));
    }
    setRan((n) => n + 1);
  };
  const openLog = (dir: string, name: string) => {
    const a = apps.find((x) => x.dir === dir);
    if (!a) return;
    api.OpenLog(a.name, name).catch((e) => setNotice(message(e)));
    ended.filter((r) => r.dir === dir && r.name === name).forEach(see);
  };

  const openers = settings?.openers;
  useEffect(() => {
    let current = true;
    if (openers) api.OpenerIcons().catch(() => null).then((x) => current && setIcons(x ?? {}));
    return () => {
      current = false;
    };
  }, [openers]);

  const change = async (next: Values): Promise<string> => {
    try {
      const s = await api.SaveSettings(next);
      if (!s) return "";
      const before = document.documentElement.lang;
      apply(s);
      setSettings(s.settings);
      setTerminal(s.terminal);
      if (s.language !== before) rescan(); // 調べた結果にも、Go で作った文が入っている
      return "";
    } catch (e) {
      return message(e);
    }
  };
  const closeSettings = () => {
    setSetting(false);
    gear.current?.focus();
  };

  const select = (name: string) => {
    added.current = "";
    setSelected(name);
    main.current?.scrollTo(0, 0);
  };
  const openPage = (p: Page) => {
    setPage(p);
    select("");
  };
  const onInbox = (inbox: string[]) => {
    again.current = true; // 調べている途中のものには、足したメモが入っていない
    setReport((r) => r && { ...r, inbox });
  };
  // アプリごとの画面で調べ直した分を、ツリーや「作業中」にも出す
  const update = useCallback((next: AppStatus) => {
    setReport((r) => r && { ...r, apps: (r.apps ?? []).map((a) => (a?.name === next.name ? next : a)) });
  }, []);
  const onTodo = useCallback((e: TodoEdited, done: string) => {
    again.current = true; // 調べている途中のものには、書き換える前の課題が入っている
    if (e.app) {
      update(e.app);
      Events.Emit("todo", e.app.name); // TODO.md を開いているウィンドウも読み直す(DocWindow.tsx)
    }
    setTodoEdits((n) => n + 1);
    setUndo(e.undo ? { id: e.undo, done: [done, e.added && t.todoStaged, e.note].filter(Boolean).join(t.sentence) } : null);
    setNotice("");
  }, [update]);
  const onCommitted = useCallback((app: AppStatus | null, done: string) => {
    again.current = true; // 調べている途中のものは、コミットする前のものかもしれない
    if (app) update(app);
    setUndo(null); // コミットが元に戻るように見えないようにする
    setNotice(done);
  }, [update]);
  const favorite = async (name: string, value: boolean) => {
    try {
      const a = await api.SetFavorite(name, value);
      again.current = true; // 調べている途中のものには、変える前のものが入っている
      if (a) update(a);
    } catch (e) {
      setNotice(message(e));
    }
  };
  const moveGroup = async (group: string, before: string) => {
    try {
      const r = await api.MoveGroup(group, before);
      again.current = true; // 調べている途中のものは、前の順で並んでいる
      if (r) setReport(r);
    } catch (e) {
      setNotice(message(e));
    }
  };
  const undoTodo = async (id: number) => {
    setUndo(null);
    try {
      const e = await api.UndoTodo(id);
      if (e) onTodo(e, "");
      setNotice(t.undone);
    } catch (e) {
      setNotice(message(e));
    }
  };
  const on: OnTodo = { onApp: update, onEdited: onTodo, onCommitted, onNotice: setNotice };
  const open: OpenIn = (app, where) => {
    api.Open(app, where).catch((e) => setNotice(message(e)));
  };
  const inspect = (dir: string) => {
    api.Inspect(dir).then(setFolder).catch((e) => setNotice(message(e)));
  };
  const register = async () => {
    const dir = await chooseFolder(t.chooseToAdd);
    if (dir) inspect(dir);
  };
  // 全部を調べ直すのも取得するのも時間がかかるので、始める前に聞く
  const ask = (what: "rescan" | "fetch") => {
    if (what === "rescan" && !apps.length) return void refresh();
    if (what === "fetch" && !withOrigin.length) return setNotice(t.noOrigins);
    asked.current = document.activeElement as HTMLElement | null;
    setAsking(what);
  };
  const answer = (yes: boolean) => {
    setAsking("");
    if (yes) asking === "fetch" ? fetchAll() : refresh();
    else asked.current?.focus();
  };
  const fetchAll = async () => {
    const rest = withOrigin.map((a) => a.name);
    const total = rest.length;
    let done = 0;
    const failed: Failure[] = [];
    const worker = async () => {
      for (let name = rest.shift(); name; name = rest.shift()) {
        try {
          await api.FetchQuiet(name);
        } catch (e) {
          failed.push({ name, error: message(e), at: Date.now() });
        }
        setFetching({ done: ++done, total });
      }
    };
    setFetching({ done, total });
    await Promise.all(Array.from({ length: FETCHES }, worker));
    setFetching(null);
    setFailures(failed.sort((a, b) => a.name.localeCompare(b.name)));
    setNotice(failed.length ? t.fetchedSome(total, failed.length) : t.fetchedAll(total));
    rescan();
  };
  const onAdded = (ps: Project[]) => {
    const dirs = ps.map((p) => p.dir.toLowerCase());
    setFolder(null);
    setReport((r) => r && { ...r, found: (r.found ?? []).filter((f) => !dirs.includes(f.dir.toLowerCase())) });
    setNotice(ps.length === 1 ? t.added(titleOf(`${ps[0].category}/${ps[0].name}`)) : t.addedN(ps.length));
    if (ps.length > 0) added.current = `${ps[0].category}/${ps[0].name}`;
    rescan();
  };
  const onEdited = (name: string, next: Report | null) => {
    if (next) setReport(next);
    setSelected(name);
    rescan();
  };
  const onRemoved = (name: string, next: Report | null) => {
    if (next) setReport(next);
    select("");
    setNotice(t.removed(titleOf(name)));
    rescan();
  };
  const apps = (report?.apps ?? []).filter((a) => a !== null);
  // 登録を外したものは、フォルダの名前で出す
  shown.current = (dir) => {
    const a = apps.find((x) => x.dir === dir);
    return a ? titleOf(a.name) : baseName(dir);
  };
  const withOrigin = apps.filter((a) => a.git?.remote);
  const found = report?.found ?? [];
  const app = apps.find((a) => a.name === selected);
  const covered = !!folder || setting || !!asking; // 上に重ねて何か出しているか
  const groups = [...new Set(apps.map((a) => a.category))];
  const pages: [Page, string, number][] = [
    ["work", t.workTab, apps.filter((a) => a.group === Group.Doing).length],
    ["todos", t.todosTab, apps.reduce((n, a) => n + todoCount(a), 0)],
  ];

  return (
    <div className="window">
      <Titlebar>
        <button className="brand" title={t.showWork} onClick={() => openPage("work")} onDoubleClick={(e) => e.stopPropagation()}>Habu</button>
      </Titlebar>

      <div className="body" inert={covered}>
        {report && (
          <>
            <Sidebar apps={apps} selected={app ? selected : ""} onSelect={select} onMoveGroup={moveGroup} onRegister={register} />
            <Split name="habu.side" rest={600} />
          </>
        )}
        <main ref={main}>
          {error && (
            <div className="error" role="alert">
              <strong>{t.scanFailed}</strong>
              <span>{error}</span>
              {report && <span>{t.showingPrevious}</span>}
              <button className="link" onClick={() => ask("rescan")} disabled={scanning}>{t.rescan}</button>
              <button className="link" onClick={() => api.OpenData().catch((e) => setNotice(message(e)))}>{t.openData}</button>
            </div>
          )}
          {!report ? (
            scanning && (
              <div className="empty">
                <h1>{t.scanning}</h1>
                <p>{t.firstScan}</p>
              </div>
            )
          ) : apps.length === 0 ? (
            <div className="empty">
              <h1>{t.noProjects}</h1>
              <p>{t.noProjectsHint}</p>
              <button className="button" onClick={register}>{t.register}</button>
            </div>
          ) : (
            app && <Repo key={app.name} app={app} generated={report.generated} terminal={terminal} openers={openers ?? []} icons={icons} groups={groups} commands={apps.flatMap((x) => x.commands ?? [])} todoEdits={todoEdits} on={on} onOpen={open} runs={runs.filter((r) => r.dir === app.dir)} onRun={(c) => run(app, c)} onLog={(name) => openLog(app.dir, name)} onFavorite={favorite} onEdited={onEdited} onRemoved={onRemoved} />
          )}
          {/* 絞り込みや開いたものが、プロジェクトを開いて戻っても残るように、出したまま隠す */}
          {report && apps.length > 0 && (
            <>
              {!app && (
                <div className="tabs" role="group" aria-label={t.pages}>
                  {pages.map(([p, label, n]) => (
                    <button key={p} aria-pressed={page === p} onClick={() => openPage(p)}>{label} <span>{n}</span></button>
                  ))}
                </div>
              )}
              <div hidden={!!app || page !== "work"}><Work apps={apps} found={found} failures={failures} onSelect={select} onRegister={inspect} /></div>
              <div hidden={!!app || page !== "todos"}><Todos apps={apps} inbox={report.inbox ?? []} onSelect={select} onInbox={onInbox} on={on} /></div>
            </>
          )}
        </main>
      </div>

      {folder && <Register key={folder.dir} folder={folder} groups={groups} onAdded={onAdded} onCancel={() => setFolder(null)} />}

      {asking === "rescan" && (
        <Confirm title={t.rescanTitle(apps.length)} lines={[took ? t.rescanTook(Math.max(1, Math.round(took / 1000))) : t.rescanSlow, t.rescanOne]} action={t.rescanStart} onDone={() => answer(true)} onCancel={() => answer(false)} />
      )}
      {asking === "fetch" && (
        <Confirm title={t.fetchTitle(withOrigin.length)} lines={[t.fetchSlow, t.fetchThen]} action={t.fetchStart} onDone={() => answer(true)} onCancel={() => answer(false)} />
      )}

      {setting && settings && <Settings value={settings} terminal={terminal} icons={icons} onChange={change} onClose={closeSettings} />}

      <footer className="status">
        <span role="status">
          {fetching ? t.fetchingAll(fetching.done, fetching.total) : scanning ? (report ? t.rescanning(stamp(report.generated)) : t.scanning) : report && t.scannedAt(stamp(report.generated))}
        </span>
        {report && (
          <>
            <button onClick={() => ask("rescan")} disabled={scanning || !!folder || setting} title={t.rescanHint}>{t.rescan}</button>
            <button onClick={() => ask("fetch")} disabled={!!fetching || !!folder || setting} title={t.fetchAllHint}>{t.fetchAll}</button>
          </>
        )}
        {running.map((r) => (
          <button key={r.id} className="running" onClick={() => openLog(r.dir, r.name)} title={t.openLog(r.name)}><RunMark state={r.state} />{shown.current(r.dir)} {r.name}</button>
        ))}
        <span className="version">{first?.version}</span>
        {settings && (
          <button ref={gear} className="gear" aria-label={t.settings} title={t.settings} aria-expanded={setting} disabled={!!folder || !!asking} onClick={() => (setting ? closeSettings() : setSetting(true))}>
            <svg width="16" height="16" viewBox="0 0 16 16"><path d={GEAR} /><circle cx="8" cy="8" r="2.2" /></svg>
          </button>
        )}
      </footer>

      <div className="notices">
        {ended.map((r) => (
          <div key={r.id} className="notice" role={r.state === RunState.OK ? "status" : "alert"}>
            {t.ranAs(shown.current(r.dir), r.name, runText(r))}
            {apps.some((a) => a.dir === r.dir) && <button className="link" onClick={() => openLog(r.dir, r.name)}>{t.log}</button>}
            <button className="link" onClick={() => see(r)}>{t.close}</button>
          </div>
        ))}
        {notice && <div className="notice" role="alert">{notice}</div>}
        {undo && <div key={undo.id} className="notice" role="status">{undo.done}<button className="link" onClick={() => undoTodo(undo.id)}>{t.undo}</button></div>}
      </div>
    </div>
  );
}
