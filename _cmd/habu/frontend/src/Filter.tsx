import { useRef, useState } from "react";
import { Group, type AppStatus } from "../bindings/github.com/secondarykey/habu/status";
import { AGENTS_WARN, behind, changes, kb, todoCount, unmerged, unpushed } from "./view";

export type Conditions = { query: string; state: string; marks: string[] };
export const NONE: Conditions = { query: "", state: "", marks: [] };

const MARKS: [string, (a: AppStatus) => boolean][] = [
  ["未コミット", (a) => changes(a).length > 0],
  ["未push", (a) => unpushed(a) > 0],
  ["origin が進んでいる", (a) => behind(a) > 0],
  ["取り込み前", (a) => unmerged(a).length > 0],
  ["課題あり", (a) => todoCount(a) > 0],
  ["GitHub に無い", (a) => !!a.git && !a.git.github],
  ["Git 管理外", (a) => a.group !== Group.Error && !a.git],
  ["調べられない", (a) => a.group === Group.Error],
  [`AGENTS.md が ${kb(AGENTS_WARN)} 超`, (a) => a.agents > AGENTS_WARN],
];

export const active = (c: Conditions) => c.query.trim() !== "" || c.state !== "" || c.marks.length > 0;

/** 条件のすべてに当てはまるか */
export function matches(a: AppStatus, c: Conditions): boolean {
  const all = [a.name, a.summary, a.release, a.memo, ...(a.tech ?? [])].join("\n").toLowerCase();
  const words = c.query.toLowerCase().split(/\s+/).filter(Boolean);
  return words.every((w) => all.includes(w)) && (!c.state || a.state === c.state) && MARKS.every(([label, test]) => !c.marks.includes(label) || test(a));
}

type Props = { apps: AppStatus[]; value: Conditions; onChange: (c: Conditions) => void };

/** ツリーの絞り込み。条件は、ふだんは畳んでおく */
export default function Filter({ apps, value, onChange }: Props) {
  const [open, setOpen] = useState(false);
  const entering = useRef(false); // 検索の欄の外から押してきた
  const rows = apps.filter((a) => matches(a, value));
  const states = [...new Set(apps.map((a) => a.state))].filter(Boolean);
  const toggle = (label: string) => {
    onChange({ ...value, marks: value.marks.includes(label) ? value.marks.filter((m) => m !== label) : [...value.marks, label] });
  };
  return (
    <div className="filter">
      <div className="row">
        <input
          type="search"
          placeholder="名前・メモで絞る"
          aria-label="名前・概要・技術・メモで絞る"
          value={value.query}
          onChange={(e) => onChange({ ...value, query: e.target.value })}
          // 戻ってきたら全部を選んでおき、すぐ別の言葉に打ち替えられるようにする
          onFocus={(e) => e.currentTarget.select()}
          onMouseDown={(e) => (entering.current = document.activeElement !== e.currentTarget)}
          onClick={(e) => {
            const box = e.currentTarget;
            if (entering.current && box.selectionStart === box.selectionEnd) box.select(); // 押した所にカーソルが入り、選んだのが外れるので
          }}
        />
        <button className="open" aria-expanded={open} aria-label="条件で絞る" title="条件で絞る" onClick={() => setOpen(!open)}>
          <svg width="14" height="14" viewBox="0 0 14 14"><path d="M1.5 2h11L8.5 7v5l-3-1.5V7z" /></svg>
        </button>
      </div>
      {open && (
        <div className="conditions">
          <select aria-label="状態で絞る" value={value.state} onChange={(e) => onChange({ ...value, state: e.target.value })}>
            <option value="">状態: すべて</option>
            {states.map((x) => <option key={x}>{x}</option>)}
          </select>
          {MARKS.map(([label, test]) => {
            const on = value.marks.includes(label);
            const n = rows.filter(test).length; // 今の絞り込みに、これを足したときの数
            if (!n && !on) return null;
            return <button key={label} className="chip" aria-pressed={on} onClick={() => toggle(label)}>{label} <span>{n}</span></button>;
          })}
        </div>
      )}
      {active(value) && (
        <div className="result">
          <span role="status">
            {!open && [value.state, ...value.marks].filter(Boolean).map((x) => <span key={x}>{x}・</span>)}
            {apps.length} 件のうち {rows.length} 件
          </span>
          <button onClick={() => onChange(NONE)}>解除</button>
        </div>
      )}
    </div>
  );
}
