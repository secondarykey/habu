import { useCallback, useEffect, useRef, useState } from "react";
import { Window } from "@wailsio/runtime";
import { App as api, type Settings as Values, type State } from "../bindings/github.com/secondarykey/habu/api";
import { Group, type AppStatus, type Folder, type Project, type Report } from "../bindings/github.com/secondarykey/habu/status";
import { Register } from "./Register";
import Repo from "./Repo";
import Settings, { apply } from "./Settings";
import Sidebar from "./Sidebar";
import Split from "./Split";
import { t } from "./text";
import Todos from "./Todos";
import Work from "./Work";
import { chooseFolder, message, stamp, todoCount } from "./view";

const FETCHES = 8; // origin をまとめて取得するときに、同時に取得する数
const STALE_MS = 10 * 60 * 1000; // これより前に調べた結果なら、ウィンドウに戻ったときに調べ直す

const GEAR =
  "M6.8 3.1L6.9 1.1L9.1 1.1L9.2 3.1L10.6 3.7L12.1 2.3L13.7 3.9L12.3 5.4L12.9 6.8L14.9 6.9L14.9 9.1L12.9 9.2L12.3 10.6L13.7 12.1L12.1 13.7L10.6 12.3L9.2 12.9L9.1 14.9L6.9 14.9L6.8 12.9L5.4 12.3L3.9 13.7L2.3 12.1L3.7 10.6L3.1 9.2L1.1 9.1L1.1 6.9L3.1 6.8L3.7 5.4L2.3 3.9L3.9 2.3L5.4 3.7Z";

export type OpenIn = (app: string, where: "claude" | "code" | "folder" | "terminal" | "github") => void;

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
  const [setting, setSetting] = useState(false); // 設定を出しているか
  const [notice, setNotice] = useState(first?.notice ?? "");
  const [fetching, setFetching] = useState<{ done: number; total: number } | null>(null); // origin をまとめて取得している
  const [failures, setFailures] = useState<Failure[]>([]); // まとめて取得したときに、取得できなかったもの

  const busy = useRef(false);
  const again = useRef(false); // 調べている間に登録が変わったので、終わったらもう一度調べる
  const added = useRef(""); // 登録したばかりのアプリ。調べ終わったら開く
  const failed = useRef(false);
  const generated = useRef(first?.report?.generated ?? "");
  const main = useRef<HTMLElement>(null);
  const gear = useRef<HTMLButtonElement>(null);

  const refresh = useCallback(async () => {
    if (busy.current) return;
    busy.current = true;
    setScanning(true);
    do {
      again.current = false;
      try {
        const r = await api.Refresh();
        if (again.current) continue; // 前の登録で調べた結果なので使わない
        if (r) {
          setReport(r);
          generated.current = r.generated;
          if (added.current && r.apps?.some((a) => a?.name === added.current)) setSelected(added.current);
          added.current = "";
        }
        failed.current = false;
        setError("");
      } catch (e) {
        failed.current = true;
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
    const onFocus = () => {
      // 調べられなかったときは、原因を直して戻ってきたのかもしれない
      if (failed.current || (generated.current && Date.now() - Date.parse(generated.current) > STALE_MS)) refresh();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "F5" || (e.ctrlKey && e.key === "r")) {
        e.preventDefault(); // 画面の読み込み直しではなく、調べ直す
        refresh();
      }
    };
    window.addEventListener("focus", onFocus);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("keydown", onKey);
    };
  }, [refresh]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 5000);
    return () => clearTimeout(timer);
  }, [notice]);

  const change = async (next: Values) => {
    try {
      const s = await api.SaveSettings(next);
      if (!s) return;
      const before = document.documentElement.lang;
      apply(s);
      setSettings(s.settings);
      setTerminal(s.terminal);
      if (s.language !== before) rescan(); // 調べた結果にも、Go で作った文が入っている
    } catch (e) {
      setNotice(message(e));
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
  const fetchAll = async () => {
    const rest = apps.filter((a) => a.git?.remote).map((a) => a.name);
    const total = rest.length;
    if (!total) return setNotice(t.noOrigins);
    let done = 0;
    const failed: Failure[] = [];
    const worker = async () => {
      for (let name = rest.shift(); name; name = rest.shift()) {
        try {
          await api.FetchOnly(name);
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
    setNotice(ps.length === 1 ? t.added(`${ps[0].category}/${ps[0].name}`) : t.addedN(ps.length));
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
    setNotice(t.removed(name));
    rescan();
  };
  const apps = (report?.apps ?? []).filter((a) => a !== null);
  const found = report?.found ?? [];
  const app = apps.find((a) => a.name === selected);
  const groups = [...new Set(apps.map((a) => a.category))];
  const pages: [Page, string, number][] = [
    ["work", t.workTab, apps.filter((a) => a.group === Group.Doing).length],
    ["todos", t.todosTab, apps.reduce((n, a) => n + todoCount(a), 0)],
  ];

  return (
    <div className="window">
      <header className="titlebar" onDoubleClick={() => Window.ToggleMaximise()}>
        <button className="brand" title={t.showWork} onClick={() => openPage("work")} onDoubleClick={(e) => e.stopPropagation()}>habu</button>
        <div className="controls" onDoubleClick={(e) => e.stopPropagation()}>
          <button aria-label={t.minimise} onClick={() => Window.Minimise()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 6h10" /></svg>
          </button>
          <button aria-label={t.maximise} onClick={() => Window.ToggleMaximise()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1.5 1.5h9v9h-9z" /></svg>
          </button>
          <button aria-label={t.close} className="close" onClick={() => Window.Close()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 1l10 10M11 1L1 11" /></svg>
          </button>
        </div>
      </header>

      <div className="body" inert={!!folder || setting}>
        {report && (
          <>
            <Sidebar apps={apps} selected={app ? selected : ""} onSelect={select} onRegister={register} />
            <Split />
          </>
        )}
        <main ref={main}>
          {error && (
            <div className="error" role="alert">
              <strong>{t.scanFailed}</strong>
              <span>{error}</span>
              {report && <span>{t.showingPrevious}</span>}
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
            app && <Repo key={app.name} app={app} generated={report.generated} terminal={terminal} groups={groups} onApp={update} onOpen={open} onNotice={setNotice} onEdited={onEdited} onRemoved={onRemoved} />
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
              <div hidden={!!app || page !== "todos"}><Todos apps={apps} inbox={report.inbox ?? []} onSelect={select} onInbox={onInbox} onNotice={setNotice} /></div>
            </>
          )}
        </main>
      </div>

      {folder && <Register key={folder.dir} folder={folder} groups={groups} onAdded={onAdded} onCancel={() => setFolder(null)} />}

      {setting && settings && <Settings value={settings} onChange={change} onClose={closeSettings} />}

      <footer className="status">
        <span role="status">
          {fetching ? t.fetchingAll(fetching.done, fetching.total) : scanning ? (report ? t.rescanning(stamp(report.generated)) : t.scanning) : report && t.scannedAt(stamp(report.generated))}
        </span>
        {report && (
          <>
            <button onClick={refresh} disabled={scanning} title="F5">{t.rescan}</button>
            <button onClick={fetchAll} disabled={!!fetching} title={t.fetchAllHint}>{t.fetchAll}</button>
          </>
        )}
        <span className="version">{first?.version}</span>
        {settings && (
          <button ref={gear} className="gear" aria-label={t.settings} title={t.settings} aria-expanded={setting} disabled={!!folder} onClick={() => (setting ? closeSettings() : setSetting(true))}>
            <svg width="16" height="16" viewBox="0 0 16 16"><path d={GEAR} /><circle cx="8" cy="8" r="2.2" /></svg>
          </button>
        )}
      </footer>

      {notice && <div className="notice" role="alert">{notice}</div>}
    </div>
  );
}
