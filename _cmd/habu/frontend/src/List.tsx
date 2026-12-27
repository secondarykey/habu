import { useState, type ReactNode } from "react";
import { Group, type AppStatus } from "../bindings/github.com/secondarykey/habu/status";
import { Name } from "./Work";
import { AGENTS_MAX, AGENTS_WARN, changes, kb, todoCount, unpushed, versions, when, workflows } from "./view";

type Props = { apps: AppStatus[]; onSelect: (name: string) => void };

type Column = {
  label: string;
  cell: (a: AppStatus) => ReactNode;
  sort: (a: AppStatus) => string | number; // 数は大きい順、文字は辞書の順に並べる
  num?: boolean;
};

const text = (label: string, of: (a: AppStatus) => string): Column => ({ label, cell: of, sort: of });
const count = (label: string, of: (a: AppStatus) => number, tone = ""): Column => ({
  label,
  num: true,
  cell: (a) => <span className={tone}>{of(a) || ""}</span>,
  sort: of,
});

const NOW: Column[] = [
  text("状態", (a) => a.state),
  text("技術", (a) => (a.tech ?? []).join(" ")),
  { label: "置き場", cell: (a) => <Place app={a} />, sort: place },
  count("未コミット", (a) => changes(a).length, "dirty"),
  count("未push", unpushed, "push"),
  count("課題", todoCount),
  { label: "動いた日", num: true, cell: (a) => when(a.lastActivity), sort: (a) => Date.parse(a.lastActivity ?? "0") },
];

const SETUP: Column[] = [
  text("版", (a) => versions(a).map((v) => v.value).join("、")),
  text("版の置き場", (a) => versions(a).map((v) => v.path).join("、")),
  text("書き写し", (a) => (a.setup?.sync ?? []).join("、")),
  text("最新タグ", (a) => a.setup?.tag ?? ""),
  text("ビルド", (a) => (a.setup?.build ?? []).join("、")),
  text(".github", workflows),
  { label: "AGENTS.md", num: true, cell: (a) => <span className={agentsTone(a)}>{a.agents < 0 ? "" : kb(a.agents)}</span>, sort: (a) => a.agents },
];

const FILTERS: [string, (a: AppStatus) => boolean][] = [
  ["見つからない・調べられない", (a) => a.group === Group.Error],
  ["未コミット", (a) => changes(a).length > 0],
  ["未push", (a) => unpushed(a) > 0],
  ["GitHub に無い", (a) => !!a.git && !a.git.github],
  ["Git 管理外", (a) => a.group !== Group.Error && !a.git],
  [`AGENTS.md が ${kb(AGENTS_WARN)} 超`, (a) => a.agents > AGENTS_WARN],
];

/** 登録したもの全部の表 */
export default function List({ apps, onSelect }: Props) {
  const [setup, setSetup] = useState(false);
  const [query, setQuery] = useState("");
  const [state, setState] = useState("");
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<{ label: string; reverse: boolean } | null>(null); // null なら、グループごとに最近動いた順

  const columns = setup ? SETUP : NOW;
  const states = [...new Set(apps.map((a) => a.state))].filter(Boolean);
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const matched = apps.filter((a) => {
    const all = [a.name, a.summary, a.release, a.memo, ...(a.tech ?? [])].join("\n").toLowerCase();
    return (!state || a.state === state) && words.every((w) => all.includes(w));
  });
  const picked = FILTERS.find(([label]) => label === filter);
  const rows = picked ? matched.filter(picked[1]) : [...matched];
  const by = columns.find((c) => c.label === sort?.label);
  if (by && sort) {
    rows.sort((a, b) => {
      const [x, y] = [by.sort(a), by.sort(b)];
      if (x === "" || y === "") return Number(x === "") - Number(y === ""); // 空のものは、いつも後ろ
      const d = typeof x === "number" ? (y as number) - x : x.localeCompare(y as string, "ja", { numeric: true });
      return sort.reverse ? -d : d;
    });
  }
  // 1回目で並べ、2回目で逆にし、3回目で元に戻す
  const sortBy = (label: string) => setSort(sort?.label !== label ? { label, reverse: false } : sort.reverse ? null : { label, reverse: true });

  return (
    <div className="page wide">
      <section>
        <div className="heading">
          <h1>一覧</h1>
          <span role="status">{rows.length === apps.length ? `${apps.length} 件` : `${apps.length} 件のうち ${rows.length} 件`}</span>
          <div className="switch end" role="group" aria-label="出す列">
            <button aria-pressed={!setup} onClick={() => setSetup(false)}>今の状態</button>
            <button aria-pressed={setup} onClick={() => setSetup(true)}>版とビルド</button>
          </div>
        </div>
        <div className="filters">
          <input type="search" placeholder="名前・概要・技術・メモで絞る" aria-label="名前・概要・技術・メモで絞る" value={query} onChange={(e) => setQuery(e.target.value)} />
          <select aria-label="状態で絞る" value={state} onChange={(e) => setState(e.target.value)}>
            <option value="">状態: すべて</option>
            {states.map((x) => <option key={x}>{x}</option>)}
          </select>
          {FILTERS.map(([label, test]) => {
            const n = matched.filter(test).length;
            if (!n && filter !== label) return null;
            return (
              <button key={label} className="chip" aria-pressed={filter === label} onClick={() => setFilter(filter === label ? "" : label)}>
                {label} <span>{n}</span>
              </button>
            );
          })}
        </div>
        <div className="scroll-x">
          <table className={setup ? "setup" : ""}>
            <thead>
              <tr>
                <th>プロジェクト</th>
                {columns.map((c) => (
                  <th key={c.label} className={c.num ? "num" : ""} aria-sort={sort?.label !== c.label ? undefined : sort.reverse === !!c.num ? "ascending" : "descending"}>
                    <button onClick={() => sortBy(c.label)}>{c.label}{sort?.label === c.label && (sort.reverse === !!c.num ? " ▴" : " ▾")}</button>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((a) => (
                <tr key={a.name}>
                  <td>
                    <button className="link" onClick={() => onSelect(a.name)}><Name app={a} /></button>
                    {!setup && a.summary && <div className="sub">{a.summary}</div>}
                    {!setup && a.release && <div className="sub">公開先: {a.release}</div>}
                    {!setup && a.memo && <div className="sub memo">{a.memo}</div>}
                  </td>
                  {columns.map((c) => <td key={c.label} className={c.num ? "num" : ""}>{c.cell(a)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows.length === 0 && <p className="none">当てはまるものはありません。</p>}
      </section>
    </div>
  );
}

function place(a: AppStatus): string {
  if (a.group === Group.Error) return "調べられない";
  if (!a.git) return "Git 管理外";
  if (a.git.github) return "GitHub";
  return a.git.remote ? "ほかのリモート" : "この PC だけ";
}

function Place({ app }: { app: AppStatus }) {
  const p = place(app);
  return <span className={p === "調べられない" ? "danger" : p === "GitHub" ? "sub" : ""} title={app.error || app.git?.github || app.git?.remote}>{p}</span>;
}

const agentsTone = (a: AppStatus) => (a.agents > AGENTS_MAX ? "danger" : a.agents > AGENTS_WARN ? "dirty" : "");
