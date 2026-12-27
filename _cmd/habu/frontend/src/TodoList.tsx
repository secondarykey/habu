import { useState, type FormEvent, type KeyboardEvent } from "react";
import { App as api, type TodoEdited } from "../bindings/github.com/secondarykey/habu/api";
import { Part, type AppStatus, type Todo, type TodoLine } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";
import { message } from "./view";

export type OnTodo = {
  onApp: (app: AppStatus) => void;
  onEdited: (edited: TodoEdited, done: string) => void; // done は、何をしたかを知らせる文
  onNotice: (text: string) => void;
};

/** 画面から書き換えられる形(表とチェックボックス)か */
export const editable = (todo: Todo) => (todo.places ?? []).length > 0;

/** 読んだが、画面から直せる一覧が無い。前の版が調べた結果には places が無いので、分からないものは含めない */
export const listless = (todo: Todo) => !!todo.places && !editable(todo);

/** 作業中を先にした課題 */
export const sorted = (items: TodoLine[]) => [...items].sort((a, b) => Number(b.doing) - Number(a.doing));

/** 書き換えて、うまくいったかを返す。断られたら、ほかで変わったのかもしれないので読み直す */
function useEdit(app: AppStatus, { onApp, onEdited, onNotice }: OnTodo) {
  const [busy, setBusy] = useState(false);
  const run = async (edit: () => Promise<TodoEdited | null>, done: string) => {
    setBusy(true);
    try {
      const e = await edit();
      if (e) onEdited(e, done);
      return true;
    } catch (e) {
      onNotice(message(e));
      api.Update(app.name, Part.PartTodos).then((d) => d?.app && onApp(d.app)).catch(() => {});
      return false;
    } finally {
      setBusy(false);
    }
  };
  return [busy, run] as const;
}

type ListProps = { app: AppStatus; todo: Todo; items: TodoLine[]; on: OnTodo };

/** 1つの TODO.md の課題 */
export default function TodoList({ app, todo, items, on }: ListProps) {
  const [busy, run] = useEdit(app, on);
  const [editing, setEditing] = useState<{ item: TodoLine; text: string } | null>(null);
  const can = editable(todo);
  const start = (item: TodoLine) => {
    api
      .TodoSource(app.name, todo.file, ref(item))
      .then((text) => setEditing({ item, text }))
      .catch((e) => on.onNotice(message(e)));
  };
  const save = async () => {
    if (editing && (await run(() => api.SetTodo(app.name, todo.file, ref(editing.item), editing.text), t.todoSet))) setEditing(null);
  };
  const form = editing && (
    <Editor text={editing.text} busy={busy} oneLine={editing.item.row} onChange={(text) => setEditing({ ...editing, text })} onSave={save} onCancel={() => setEditing(null)} />
  );
  return (
    <ul className="list">
      {items.map((i) => (
        <li key={i.number} className="todo">
          {can && <button className="check" disabled={busy} onClick={() => run(() => api.FinishTodo(app.name, todo.file, ref(i)), todo.drop ? t.todoDropped : t.todoFinished)} aria-label={todo.drop ? t.finishDrop : t.finish} title={todo.drop ? t.finishDrop : t.finish} />}
          <span className={"tag" + (i.doing ? " doing" : "")}>{i.doing ? t.inProgress : i.number}</span>
          {editing?.item.key === i.key && can ? form : (
            <>
              <span className="wrap">{i.text}</span>
              {can && (
                <span className="end tools">
                  <button disabled={busy} onClick={() => start(i)} aria-label={t.todoEdit} title={t.todoEdit}>
                    <svg width="16" height="16" viewBox="0 0 16 16"><path d="M2.5 13.5L3.2 10.6L10.8 3L13 5.2L5.4 12.8ZM9.4 4.4L11.6 6.6" /></svg>
                  </button>
                  <button disabled={busy} onClick={() => run(() => api.RemoveTodo(app.name, todo.file, ref(i)), t.todoRemoved)} aria-label={t.todoRemove} title={t.todoRemove}>
                    <svg width="16" height="16" viewBox="0 0 16 16"><path d="M2.5 4.5H13.5M6 4.5V2.5H10V4.5M4 4.5L4.6 13.5H11.4L12 4.5M6.8 7V11M9.2 7V11" /></svg>
                  </button>
                </span>
              )}
            </>
          )}
        </li>
      ))}
      {/* 書いている間にほかで変わっても、書いたものが消えないようにする */}
      {editing && !items.some((i) => i.key === editing.item.key) && <li className="todo">{form}</li>}
    </ul>
  );
}

const ref = (i: TodoLine) => ({ line: i.line, key: i.key });

type EditorProps = { text: string; busy: boolean; oneLine: boolean; onChange: (text: string) => void; onSave: () => void; onCancel: () => void };

function Editor({ text, busy, oneLine, onChange, onSave, onCancel }: EditorProps) {
  const ok = !busy && !!text.trim();
  const key = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing) return; // 変換を決める Enter
    if (e.key === "Escape") onCancel();
    if (e.key === "Enter" && (oneLine || e.ctrlKey)) {
      e.preventDefault();
      if (ok) onSave();
    }
  };
  return (
    <div className="editor">
      <textarea autoFocus value={text} onChange={(e) => onChange(e.target.value)} onKeyDown={key} aria-label={t.todoText} />
      <span className="buttons">
        <button className="button small" onClick={onSave} disabled={!ok}>{t.save}</button>
        <button className="button small" onClick={onCancel}>{t.cancel}</button>
      </span>
    </div>
  );
}

type AddProps = { app: AppStatus; todo?: Todo; focus?: boolean; on: OnTodo; onAdded?: () => void };

/** 課題を1つ足す欄。todo が無ければ、TODO.md を新しく作る */
export function AddTodo({ app, todo, focus, on, onAdded }: AddProps) {
  const [busy, run] = useEdit(app, on);
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState(0);
  const places = todo?.places ?? [];
  const place = chosen < places.length ? chosen : 0;
  const add = async (e: FormEvent) => {
    e.preventDefault();
    const done = await (todo ? run(() => api.AddTodo(app.name, todo.file, place, places[place], text), t.todoAdded) : run(() => api.CreateTodo(app.name, text), t.todoCreated));
    if (!done) return;
    setText("");
    onAdded?.();
  };
  return (
    <form className="add" onSubmit={add}>
      {places.length > 1 && (
        <select value={place} onChange={(e) => setChosen(Number(e.target.value))} aria-label={t.todoPlace} title={t.todoPlace}>
          {places.map((p, i) => <option key={i} value={i}>{p}</option>)}
        </select>
      )}
      <input autoFocus={focus} value={text} onChange={(e) => setText(e.target.value)} placeholder={t.todoPlaceholder} aria-label={t.todoText} />
      <button className="button small" disabled={busy || !text.trim()}>{t.todoAdd}</button>
    </form>
  );
}
