import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { t } from "./text";
import { message } from "./view";

type Props = {
  app: string;
  version?: number; // 変わったら探し直す
  now?: string; // 今出しているもの
  focus?: boolean; // はじめから絞れるようにしておく
  onPick: (path: string) => void;
};

/** アプリの中の Markdown の一覧。フォルダごとに分け、名前で絞れる */
export default function DocList({ app, version = 0, now, focus, onPick }: Props) {
  const [docs, setDocs] = useState<string[] | null>(null);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const list = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let mine = true; // 後から頼んだものだけを使う
    api
      .Docs(app)
      .then((d) => {
        if (!mine) return;
        setDocs(d ?? []);
        setError("");
      })
      .catch((e) => mine && setError(message(e)));
    return () => {
      mine = false;
    };
  }, [app, version]);

  const folders = useMemo(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    const out: { folder: string; docs: string[] }[] = [];
    for (const path of docs ?? []) {
      if (!words.every((w) => path.toLowerCase().includes(w))) continue;
      const folder = path.slice(0, path.lastIndexOf("/") + 1);
      if (out[out.length - 1]?.folder !== folder) out.push({ folder, docs: [] });
      out[out.length - 1].docs.push(path);
    }
    return out;
  }, [docs, query]);

  useEffect(() => {
    list.current?.querySelector("[aria-current]")?.scrollIntoView({ block: "nearest" });
  }, [now, docs]);

  // ↑↓ で欄と一覧を行き来し、欄の Enter で一番上のものを選ぶ
  const key = (e: KeyboardEvent<HTMLElement>) => {
    if (e.nativeEvent.isComposing || e.ctrlKey || e.altKey || e.shiftKey || e.metaKey) return; // 変換中のキーは候補を選ぶもの
    if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
      if (query.trim() && folders.length) onPick(folders[0].docs[0]);
      return;
    }
    const by = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    const stops = [...e.currentTarget.querySelectorAll<HTMLElement>("input, button")];
    const at = stops.indexOf(e.target as HTMLElement);
    const next = by && at >= 0 && stops[at + by];
    if (!next) return;
    e.preventDefault();
    next.focus();
  };

  return (
    <div className="doc-list" onKeyDown={key}>
      <input type="search" placeholder={t.docsSearch} aria-label={t.docsSearchLabel} value={query} onChange={(e) => setQuery(e.target.value)} autoFocus={focus} />
      <div className="docs" ref={list}>
        {error && <p className="danger wrap" role="alert">{error}</p>}
        {docs && !error && !folders.length && <p>{docs.length ? t.noMatches : t.noDocs}</p>}
        {folders.map((f) => (
          <section key={f.folder} aria-label={f.folder || t.docsRoot}>
            {f.folder && <h3 title={f.folder}><bdi>{f.folder}</bdi></h3>}
            {f.docs.map((path) => (
              <button key={path} aria-current={path === now || undefined} onClick={() => onPick(path)} title={path}><span className="line">{path.slice(f.folder.length)}</span></button>
            ))}
          </section>
        ))}
      </div>
    </div>
  );
}
