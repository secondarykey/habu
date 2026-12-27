import { useCallback, useEffect, useRef, useState } from "react";
import { Window } from "@wailsio/runtime";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { Group, type AppStatus, type Folder, type Project, type Report } from "../bindings/github.com/secondarykey/habu/status";
import { Register } from "./Register";
import Repo from "./Repo";
import Sidebar from "./Sidebar";
import Split from "./Split";
import Todos from "./Todos";
import Work from "./Work";
import { chooseFolder, message, stamp, todoCount } from "./view";

const FETCHES = 8; // origin をまとめて取得するときに、同時に取得する数
const STALE_MS = 10 * 60 * 1000; // これより前に調べた結果なら、ウィンドウに戻ったときに調べ直す

export type OpenIn = (app: string, where: "claude" | "code" | "folder" | "terminal" | "github") => void;

export type Failure = { name: string; error: string; at: number };

type Page = "work" | "todos";

export default function App() {
  const [version, setVersion] = useState("");
  const [terminal, setTerminal] = useState(""); // ターミナルの名前。開けなければ空
  const [report, setReport] = useState<Report | null>(null);
  const [scanning, setScanning] = useState(false);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState(""); // 開いているプロジェクト。空なら page を出す
  const [page, setPage] = useState<Page>("work");
  const [folder, setFolder] = useState<Folder | null>(null); // 選んで、登録しようとしているフォルダ
  const [notice, setNotice] = useState("");
  const [fetching, setFetching] = useState<{ done: number; total: number } | null>(null); // origin をまとめて取得している
  const [failures, setFailures] = useState<Failure[]>([]); // まとめて取得したときに、取得できなかったもの

  const busy = useRef(false);
  const again = useRef(false); // 調べている間に登録が変わったので、終わったらもう一度調べる
  const added = useRef(""); // 登録したばかりのアプリ。調べ終わったら開く
  const failed = useRef(false);
  const generated = useRef("");
  const main = useRef<HTMLElement>(null);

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
    api
      .State()
      .then((s) => {
        setVersion(s.version);
        setTerminal(s.terminal);
        setNotice(s.notice);
        setReport(s.report);
        generated.current = s.report?.generated ?? "";
        refresh();
      })
      .catch((e) => setError(message(e)));
  }, [refresh]);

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
    const t = setTimeout(() => setNotice(""), 5000);
    return () => clearTimeout(t);
  }, [notice]);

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
    const dir = await chooseFolder("登録するフォルダを選ぶ");
    if (dir) inspect(dir);
  };
  const fetchAll = async () => {
    const rest = apps.filter((a) => a.git?.remote).map((a) => a.name);
    const total = rest.length;
    if (!total) return setNotice("origin のあるプロジェクトがありません");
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
    setNotice(failed.length ? `${total} 件のうち ${failed.length} 件の origin を取得できませんでした。「作業中」に理由を出しています` : `${total} 件の origin を取得しました`);
    rescan();
  };
  const onAdded = (ps: Project[]) => {
    const dirs = ps.map((p) => p.dir.toLowerCase());
    setFolder(null);
    setReport((r) => r && { ...r, found: (r.found ?? []).filter((f) => !dirs.includes(f.dir.toLowerCase())) });
    setNotice(ps.length === 1 ? `${ps[0].category}/${ps[0].name} を登録しました` : `${ps.length} 個を登録しました`);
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
    setNotice(`${name} の登録を削除しました`);
    rescan();
  };
  const apps = (report?.apps ?? []).filter((a) => a !== null);
  const found = report?.found ?? [];
  const app = apps.find((a) => a.name === selected);
  const groups = [...new Set(apps.map((a) => a.category))];
  const pages: [Page, string, number][] = [
    ["work", "作業中", apps.filter((a) => a.group === Group.Doing).length],
    ["todos", "課題", apps.reduce((n, a) => n + todoCount(a), 0)],
  ];

  return (
    <div className="window">
      <header className="titlebar" onDoubleClick={() => Window.ToggleMaximise()}>
        <button className="brand" title="作業中を出す" onClick={() => openPage("work")} onDoubleClick={(e) => e.stopPropagation()}>habu</button>
        <div className="controls" onDoubleClick={(e) => e.stopPropagation()}>
          <button aria-label="最小化" onClick={() => Window.Minimise()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 6h10" /></svg>
          </button>
          <button aria-label="最大化" onClick={() => Window.ToggleMaximise()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1.5 1.5h9v9h-9z" /></svg>
          </button>
          <button aria-label="閉じる" className="close" onClick={() => Window.Close()}>
            <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 1l10 10M11 1L1 11" /></svg>
          </button>
        </div>
      </header>

      <div className="body" inert={!!folder}>
        {report && (
          <>
            <Sidebar apps={apps} selected={app ? selected : ""} onSelect={select} onRegister={register} />
            <Split />
          </>
        )}
        <main ref={main}>
          {error && (
            <div className="error" role="alert">
              <strong>調べられませんでした</strong>
              <span>{error}</span>
              {report && <span>前に調べた結果を出しています。</span>}
              <button className="link" onClick={() => api.OpenData().catch((e) => setNotice(message(e)))}>データのフォルダを開く</button>
            </div>
          )}
          {!report ? (
            scanning && (
              <div className="empty">
                <h1>調べています</h1>
                <p>はじめは 10 秒あまりかかります。次からは、前の結果を先に出します。</p>
              </div>
            )
          ) : apps.length === 0 ? (
            <div className="empty">
              <h1>まだプロジェクトがありません</h1>
              <p>プロジェクトのフォルダか、プロジェクトが並んでいるフォルダを選ぶと、まとめて登録できます。</p>
              <button className="button" onClick={register}>プロジェクトの登録</button>
            </div>
          ) : (
            app && <Repo key={app.name} app={app} generated={report.generated} terminal={terminal} groups={groups} onApp={update} onOpen={open} onNotice={setNotice} onEdited={onEdited} onRemoved={onRemoved} />
          )}
          {/* 絞り込みや開いたものが、プロジェクトを開いて戻っても残るように、出したまま隠す */}
          {report && apps.length > 0 && (
            <>
              {!app && (
                <div className="tabs" role="group" aria-label="画面">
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

      <footer className="status">
        <span role="status">
          {fetching ? `origin を取得しています(${fetching.done} / ${fetching.total})` : scanning ? (report ? `調べ直しています(今の表示は ${stamp(report.generated)} のもの)` : "調べています") : report && `${stamp(report.generated)} に調べた状態`}
        </span>
        {report && (
          <>
            <button onClick={refresh} disabled={scanning} title="F5">調べ直す</button>
            <button onClick={fetchAll} disabled={!!fetching} title="登録したもの全部で git fetch origin をする。手元のブランチとファイルは変わらない">origin をまとめて取得</button>
          </>
        )}
        <span className="version">{version}</span>
      </footer>

      {notice && <div className="notice" role="alert">{notice}</div>}
    </div>
  );
}
