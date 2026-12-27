import { useEffect, useState } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { Diff, File } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";
import { changeLabel, message } from "./view";

const FIRST = 30; // はじめに出すファイルの数

type Props = {
  app: string;
  source: string; // work / push / コミットのハッシュ
  files: File[];
  version: number; // 調べ直すたびに変わる。開いている diff も取り直す
};

export default function Files({ app, source, files, version }: Props) {
  const [all, setAll] = useState(false);
  const [open, setOpen] = useState<string[]>([]);
  const shown = all ? files : files.slice(0, FIRST);
  const toggle = (path: string) => setOpen(open.includes(path) ? open.filter((p) => p !== path) : [...open, path]);

  return (
    <>
      <ul className="list files">
        {shown.map((f) => {
          const on = open.includes(f.path);
          return (
            <li key={f.path}>
              <button aria-expanded={on} onClick={() => toggle(f.path)} title={f.old ? `${f.old} → ${f.path}` : f.path}>
                <span className="tag">{changeLabel(f.status)}</span>
                <span className="mono path">{f.path}</span>
                <span className="add">{f.add ? `+${f.add}` : ""}</span>
                <span className="del">{f.del ? `−${f.del}` : ""}</span>
              </button>
              {on && <Body app={app} source={source} file={f} version={version} />}
            </li>
          );
        })}
      </ul>
      {files.length > shown.length && (
        <button className="more" onClick={() => setAll(true)}>{t.moreFiles(files.length - shown.length)}</button>
      )}
    </>
  );
}

function Body({ app, source, file, version }: { app: string; source: string; file: File; version: number }) {
  const [diff, setDiff] = useState<Diff | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    api
      .Diff(app, source, file)
      .then((d) => {
        if (!live) return;
        setDiff(d);
        setError("");
      })
      .catch((e) => live && setError(message(e)));
    return () => {
      live = false;
    };
    // file は調べ直すたびに別のものになるので、中身の代わりに version を見る
  }, [app, source, file.path, version]);

  if (error) return <div className="diff"><p className="danger">{error}</p></div>;
  if (!diff) return null;
  return (
    <div className="diff">
      {(diff.lines ?? []).map((l, i) => (
        <div key={i} className={l[0] === "+" ? "plus" : l[0] === "-" ? "minus" : l.startsWith("@@") ? "hunk" : ""}>
          {l.replace(/\t/g, "  ") || " "}
        </div>
      ))}
      {diff.note && <p>{diff.note}</p>}
      {diff.cut && <p>{t.cut}</p>}
    </div>
  );
}
