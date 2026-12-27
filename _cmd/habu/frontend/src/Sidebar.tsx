import { useEffect, useState, type KeyboardEvent } from "react";
import { Group, type AppStatus } from "../bindings/github.com/secondarykey/habu/status";
import Filter, { active, matches, NONE, type Conditions } from "./Filter";
import { t } from "./text";
import { changes, shortName, unmerged, unpushed, worktrees } from "./view";

type Props = {
  apps: AppStatus[];
  selected: string; // 開いているプロジェクト。空なら「作業中」か「課題」を出している
  onSelect: (name: string) => void;
  onRegister: () => void;
};

export default function Sidebar({ apps, selected, onSelect, onRegister }: Props) {
  const [filter, setFilter] = useState(NONE);
  const [opened, setOpened] = useState<string[]>([]); // 開いているグループ。起動したときはどれも畳んでおく
  const [folded, setFolded] = useState<string[]>([]); // 絞っているあいだは、はじめから全部開いておき、畳んだものを覚える
  const narrow = active(filter);
  const change = (next: Conditions) => {
    setFilter(next);
    setFolded([]);
  };
  useEffect(() => {
    const app = apps.find((a) => a.name === selected);
    if (!app) return;
    setOpened((l) => (l.includes(app.category) ? l : [...l, app.category]));
    setFolded((l) => l.filter((g) => g !== app.category));
    if (!matches(app, filter)) change(NONE); // 絞り込みに隠れていると、どれを選んだのか分からない
  }, [selected]); // 「作業中」や「課題」から選んだアプリのグループを開く。そのあとは畳んでもよい
  const groups = new Map<string, AppStatus[]>();
  for (const a of apps) {
    if (!matches(a, filter)) continue;
    const list = groups.get(a.category);
    if (list) list.push(a);
    else groups.set(a.category, [a]);
  }
  const flip = (l: string[], g: string) => (l.includes(g) ? l.filter((x) => x !== g) : [...l, g]);
  const toggle = (g: string, section: HTMLElement) => {
    if (narrow) setFolded(flip(folded, g));
    else setOpened(flip(opened, g));
    requestAnimationFrame(() => section.querySelector(".group")!.scrollIntoView({ block: "nearest" })); // 途中で畳んでも、見出しが見えるように
  };
  // ↑↓ で、検索の欄とその下のツリーを行き来する。絞っているあいだは、見出しを飛ばしてプロジェクトだけを動く
  const move = (e: KeyboardEvent<HTMLElement>) => {
    const by = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    if (!by || e.nativeEvent.isComposing || e.ctrlKey || e.altKey || e.shiftKey || e.metaKey) return; // 変換中の ↑↓ は候補を選ぶもの
    const stops = [...e.currentTarget.querySelectorAll<HTMLElement>("input[type=search], .groups button")];
    let i = stops.indexOf(e.target as HTMLElement);
    if (i < 0) return;
    do i += by;
    while (narrow && stops[i]?.matches(".group"));
    if (!stops[i]) return;
    e.preventDefault();
    stops[i].focus();
  };

  return (
    <nav aria-label={t.projects} onKeyDown={move}>
      <Filter apps={apps} value={filter} onChange={change} />
      <div className="groups">
        {[...groups].map(([g, list]) => {
          const open = narrow ? !folded.includes(g) : opened.includes(g);
          const inside = !open && list.some((a) => a.name === selected); // 見ているアプリが畳んだ中にある
          return (
            <section key={g}>
              <button className={"group" + (inside ? " on" : "")} aria-expanded={open} onClick={(e) => toggle(g, e.currentTarget.parentElement!)}>
                <svg width="10" height="10" viewBox="0 0 10 10" className={open ? "open" : ""}><path d="M3 1l4 4-4 4" /></svg>
                <span className="name">{g}</span>
                {open ? <span className="count">{list.length}</span> : <Marks apps={list} />}
              </button>
              {open && (
                <div className="members">
                  {list.map((a) => (
                    <button
                      key={a.name}
                      ref={a.name === selected ? show : undefined}
                      className={"app" + (a.name === selected ? " on" : "") + (a.group === Group.Stale ? " stale" : "")}
                      aria-current={a.name === selected ? "page" : undefined}
                      onClick={() => onSelect(a.name)}
                    >
                      <span className="name">{shortName(a)}</span>
                      <Marks apps={[a]} />
                    </button>
                  ))}
                </div>
              )}
            </section>
          );
        })}
        {narrow && groups.size === 0 && <p>{t.notFound}</p>}
      </div>
      <button className="register-link" onClick={onRegister}>{t.register}</button>
    </nav>
  );
}

/** 選んだアプリがツリーの見えない所にあれば、見える所まで送る */
const show = (el: HTMLElement | null) => el?.scrollIntoView({ block: "nearest" });

/** 残っているものの印。畳んだグループでは、中のどれかにあれば出す */
function Marks({ apps }: { apps: AppStatus[] }) {
  const some = (f: (a: AppStatus) => boolean) => apps.some(f);
  const marks = [
    some((a) => a.group === Group.Error) && ["failed", t.markFailed],
    some((a) => changes(a).length > 0) && ["dirty", t.uncommitted],
    some((a) => unmerged(a).length > 0 || worktrees(a).some((w) => w.looseCommits > 0)) && ["branch", t.markUnmerged],
    some((a) => unpushed(a) > 0) && ["push", t.markUnpushed],
  ].filter((m) => m !== false);
  return (
    <span className="marks">
      {marks.map(([kind, label]) => (
        <span key={kind} className={"mark " + kind} role="img" aria-label={label} title={label} />
      ))}
    </span>
  );
}
