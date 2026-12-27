import { useEffect, useState } from "react";
import { Group, type AppStatus } from "../bindings/github.com/secondarykey/habu/status";
import type { Page } from "./App";
import { changes, shortName, todoCount, unmerged, unpushed, worktrees } from "./view";

type Props = {
  apps: AppStatus[];
  page: Page;
  selected: string; // 開いているプロジェクト。空なら page を出している
  onPage: (page: Page) => void;
  onSelect: (name: string) => void;
  onRegister: () => void;
};

export default function Sidebar({ apps, page, selected, onPage, onSelect, onRegister }: Props) {
  const [filter, setFilter] = useState("");
  const [opened, setOpened] = useState<string[]>([]); // 開いているグループ。起動したときはどれも畳んでおく
  useEffect(() => {
    const group = apps.find((a) => a.name === selected)?.category;
    if (group !== undefined) setOpened((l) => (l.includes(group) ? l : [...l, group]));
  }, [selected]); // 「作業中」や「一覧」から選んだアプリのグループを開く。そのあとは畳んでもよい
  const q = filter.trim().toLowerCase();
  const groups = new Map<string, AppStatus[]>();
  for (const a of apps) {
    if (q && !a.name.toLowerCase().includes(q)) continue;
    const list = groups.get(a.category);
    if (list) list.push(a);
    else groups.set(a.category, [a]);
  }
  const toggle = (g: string, section: HTMLElement) => {
    setOpened(opened.includes(g) ? opened.filter((x) => x !== g) : [...opened, g]);
    requestAnimationFrame(() => section.querySelector(".group")!.scrollIntoView({ block: "nearest" })); // 途中で畳んでも、見出しが見えるように
  };
  const pages: [Page, string, number][] = [
    ["work", "作業中", apps.filter((a) => a.group === Group.Doing).length],
    ["todos", "課題", apps.reduce((n, a) => n + todoCount(a), 0)],
    ["list", "一覧", apps.length],
  ];

  return (
    <nav aria-label="プロジェクト">
      {pages.map(([p, label, n]) => {
        const on = !selected && page === p;
        return (
          <button key={p} className={"page-link" + (on ? " on" : "")} aria-current={on ? "page" : undefined} onClick={() => onPage(p)}>
            <span>{label}</span>
            <span className="count">{n}</span>
          </button>
        );
      })}
      <input type="search" placeholder="名前で絞る" aria-label="名前で絞る" value={filter} onChange={(e) => setFilter(e.target.value)} />
      <div className="groups">
        {[...groups].map(([g, list]) => {
          const open = !!q || opened.includes(g); // 絞っているあいだは、畳んだグループの中も出す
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
        {q && groups.size === 0 && <p>見つかりません</p>}
      </div>
      <button className="register-link" onClick={onRegister}>プロジェクトの登録</button>
    </nav>
  );
}

/** 選んだアプリが一覧の外にあれば、見える所まで送る */
const show = (el: HTMLElement | null) => el?.scrollIntoView({ block: "nearest" });

/** 残っているものの印。畳んだグループでは、中のどれかにあれば出す */
function Marks({ apps }: { apps: AppStatus[] }) {
  const some = (f: (a: AppStatus) => boolean) => apps.some(f);
  const marks = [
    some((a) => a.group === Group.Error) && ["failed", "調べられなかった"],
    some((a) => changes(a).length > 0) && ["dirty", "未コミット"],
    some((a) => unmerged(a).length > 0 || worktrees(a).some((w) => w.looseCommits > 0)) && ["branch", "取り込んでいないコミット"],
    some((a) => unpushed(a) > 0) && ["push", "origin に無いコミット"],
  ].filter((m) => m !== false);
  return (
    <span className="marks">
      {marks.map(([kind, label]) => (
        <span key={kind} className={"mark " + kind} role="img" aria-label={label} title={label} />
      ))}
    </span>
  );
}
