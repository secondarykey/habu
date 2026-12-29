import { useRef, useState } from "react";
import { Group, type AppStatus } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";
import { AGENTS_WARN, behind, changes, kb, titleOf, todoCount, unmerged, unpushed } from "./view";

export type Conditions = { query: string; state: string; marks: Mark[] };
export const NONE: Conditions = { query: "", state: "", marks: [] };

const MARKS = {
  uncommitted: (a: AppStatus) => changes(a).length > 0,
  unpushed: (a: AppStatus) => unpushed(a) > 0,
  behind: (a: AppStatus) => behind(a) > 0,
  unmerged: (a: AppStatus) => unmerged(a).length > 0,
  hasTodos: (a: AppStatus) => todoCount(a) > 0,
  notOnGitHub: (a: AppStatus) => !!a.git && !a.git.github,
  noGit: (a: AppStatus) => a.group !== Group.Error && !a.git,
  failed: (a: AppStatus) => a.group === Group.Error,
  bigAgents: (a: AppStatus) => a.agents > AGENTS_WARN,
};
type Mark = keyof typeof MARKS;
const ALL = Object.keys(MARKS) as Mark[];
const label = (m: Mark) => (m === "bigAgents" ? t.bigAgents(kb(AGENTS_WARN)) : t[m]);

export const active = (c: Conditions) => c.query.trim() !== "" || c.state !== "" || c.marks.length > 0;

/** 条件のすべてに当てはまるか */
export function matches(a: AppStatus, c: Conditions): boolean {
  const all = [a.name, titleOf(a.name), a.summary, a.release, a.memo, ...(a.tech ?? [])].join("\n").toLowerCase();
  const words = c.query.toLowerCase().split(/\s+/).filter(Boolean);
  return words.every((w) => all.includes(w)) && (!c.state || a.state === c.state) && c.marks.every((m) => MARKS[m](a));
}

type Props = { apps: AppStatus[]; value: Conditions; onChange: (c: Conditions) => void };

/** ツリーの絞り込み。条件は、ふだんは畳んでおく */
export default function Filter({ apps, value, onChange }: Props) {
  const [open, setOpen] = useState(false);
  const entering = useRef(false); // 検索の欄の外から押してきた
  const rows = apps.filter((a) => matches(a, value));
  const states = [...new Set(apps.map((a) => a.state))].filter(Boolean);
  const toggle = (mark: Mark) => {
    onChange({ ...value, marks: value.marks.includes(mark) ? value.marks.filter((m) => m !== mark) : [...value.marks, mark] });
  };
  return (
    <div className="filter">
      <div className="row">
        <input
          type="search"
          placeholder={t.search}
          aria-label={t.searchLabel}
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
        <button className="open" aria-expanded={open} aria-label={t.conditions} title={t.conditions} onClick={() => setOpen(!open)}>
          <svg width="14" height="14" viewBox="0 0 14 14"><path d="M1.5 2h11L8.5 7v5l-3-1.5V7z" /></svg>
        </button>
      </div>
      {open && (
        <div className="conditions">
          <select aria-label={t.stateFilter} value={value.state} onChange={(e) => onChange({ ...value, state: e.target.value })}>
            <option value="">{t.anyState}</option>
            {states.map((x) => <option key={x}>{x}</option>)}
          </select>
          {ALL.map((m) => {
            const on = value.marks.includes(m);
            const n = rows.filter(MARKS[m]).length; // 今の絞り込みに、これを足したときの数
            if (!n && !on) return null;
            return <button key={m} className="chip" aria-pressed={on} onClick={() => toggle(m)}>{label(m)} <span>{n}</span></button>;
          })}
        </div>
      )}
      {active(value) && (
        <div className="result">
          <span role="status">
            {!open && t.joinFilters([value.state, ...value.marks.map(label)].filter(Boolean))}
            {t.of(apps.length, rows.length)}
          </span>
          <button onClick={() => onChange(NONE)}>{t.clear}</button>
        </div>
      )}
    </div>
  );
}
