import { useId, useState, type FormEvent } from "react";
import type { Opener } from "../bindings/github.com/secondarykey/habu/api";
import { DOWN_ICON, EDIT_ICON, REMOVE_ICON, UP_ICON } from "./icons";
import OpenerIcon, { type Icons } from "./OpenerIcon";
import { t } from "./text";
import { baseName, chooseProgram, openerName } from "./view";

const BUILT_IN = ["claude", "code", "folder", "terminal"]; // api の OpenClaude など

type Props = {
  value: Opener[];
  terminal: string;
  icons: Icons;
  onChange: (next: Opener[]) => Promise<string>; // 変えられなければ、その理由を返す
};

/** プロジェクトの画面の「開く」ボタンを、並べ替え、外し、プログラムを足す */
export default function Openers({ value, terminal, icons, onChange }: Props) {
  const [editing, setEditing] = useState<Opener | null>(null); // 足すときは id が空
  const [error, setError] = useState("");
  const change = async (next: Opener[]) => {
    const failed = await onChange(next);
    setError(failed);
    if (!failed) setEditing(null);
  };
  const move = (i: number, to: number) => {
    const next = [...value];
    next.splice(to, 0, ...next.splice(i, 1));
    change(next);
  };
  const edit = (o: Opener | null) => {
    setError("");
    setEditing(o);
  };
  const form = editing && (
    <Form
      key={editing.id}
      first={editing}
      error={error}
      onDone={(o) => change(o.id ? value.map((x) => (x.id === o.id ? o : x)) : [...value, o])}
      onCancel={() => edit(null)}
    />
  );
  const gone = BUILT_IN.filter((id) => (id !== "terminal" || terminal) && !value.some((o) => o.id === id));
  const tool = (icon: typeof UP_ICON, hint: string, act: () => void, disabled = false) => (
    <button onClick={act} disabled={disabled || !!editing} aria-label={hint} title={hint}>{icon}</button>
  );
  return (
    <div className="openers">
      <p className="sub">{t.openersHint}</p>
      <ul className="list">
        {value.map((o, i) => {
          const name = openerName(o, terminal);
          if (o.id && o.id === editing?.id) return <li key={o.id}>{form}</li>;
          return (
            <li key={o.id}>
              <OpenerIcon id={o.id} name={name} icons={icons} />
              <span className="wrap">{name}</span>
              <span className="mono sub line" title={o.program}>{o.program && baseName(o.program)}</span>
              <span className="tools">
                {tool(UP_ICON, t.moveUp(name), () => move(i, i - 1), i === 0)}
                {tool(DOWN_ICON, t.moveDown(name), () => move(i, i + 1), i === value.length - 1)}
                {o.program ? tool(EDIT_ICON, t.openerEdit(name), () => edit(o)) : <i />}
                {tool(REMOVE_ICON, t.openerRemove(name), () => change(value.filter((x) => x !== o)))}
              </span>
            </li>
          );
        })}
      </ul>
      {editing && !editing.id ? form : (
        <span className="buttons">
          <button className="button small" disabled={!!editing} onClick={() => edit({ id: "", name: "", program: "", args: "{dir}" })}>{t.openerAdd}</button>
          {gone.map((id) => {
            const o = { id, name: "", program: "", args: "" };
            return <button key={id} className="button small" disabled={!!editing} onClick={() => change([...value, o])}>{t.openerBack(openerName(o, terminal))}</button>;
          })}
        </span>
      )}
      {error && !editing && <p className="danger wrap" role="alert">{error}</p>}
    </div>
  );
}

type FormProps = { first: Opener; error: string; onDone: (o: Opener) => void; onCancel: () => void };

function Form({ first, error, onDone, onCancel }: FormProps) {
  const [next, setNext] = useState(first);
  const hint = useId();
  const set = (change: Partial<Opener>) => setNext((o) => ({ ...o, ...change }));
  const choose = async () => {
    const program = await chooseProgram(t.chooseProgram);
    if (program) setNext((o) => ({ ...o, program, name: o.name || baseName(program).replace(/\.[^.]*$/, "") }));
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    onDone(next);
  };
  return (
    <form className="opener" onSubmit={submit} onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); onCancel(); } }}>
      <label>
        {t.program}
        <span className="pick">
          <input className="mono" value={next.program} onChange={(e) => set({ program: e.target.value })} spellCheck={false} autoFocus required />
          <button type="button" className="button small" onClick={choose}>{t.choose}</button>
        </span>
      </label>
      <label>{t.openerName}<input value={next.name} onChange={(e) => set({ name: e.target.value })} required /></label>
      <label>{t.args}<input className="mono" value={next.args} onChange={(e) => set({ args: e.target.value })} spellCheck={false} aria-describedby={hint} /></label>
      <p id={hint} className="sub">{t.argsHint}</p>
      {error && <p className="danger wrap" role="alert">{error}</p>}
      <span className="buttons">
        <button className="button small">{first.id ? t.save : t.openerAdd}</button>
        <button type="button" className="button small" onClick={onCancel}>{t.cancel}</button>
      </span>
    </form>
  );
}
