import { useEffect, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { App as api, type TodoEdited } from "../bindings/github.com/secondarykey/habu/api";
import { Part, type AppStatus, type Todo, type TodoLine, type TodoPlace, type TodoText } from "../bindings/github.com/secondarykey/habu/status";
import Confirm from "./Confirm";
import Enter from "./Enter";
import { EDIT_ICON } from "./icons";
import { t } from "./text";
import { message } from "./view";

type TodoFields = Pick<TodoPlace, "hasDetail" | "hasDocs">; // 課題の名前のほかに書ける欄

export type OnTodo = {
  onApp: (app: AppStatus) => void;
  onEdited: (edited: TodoEdited, done: string) => void; // done は、何をしたかを知らせる文
  onCommitted: (app: AppStatus | null, done: string) => void;
  onNotice: (text: string) => void;
};

/** 画面から書き換えられる形(表とチェックボックス)か */
export const editable = (todo: Todo) => (todo.sections ?? []).length > 0;

/** 読んだが、画面から直せる一覧が無い。前の版が調べた結果には sections が無いので、分からないものは含めない */
export const listless = (todo: Todo) => !!todo.sections && !editable(todo);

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

type ListProps = { app: AppStatus; todo: Todo; items: TodoLine[]; words?: string[]; on: OnTodo };
type Editing = { item: TodoLine; text: TodoText; doing: boolean | null; has: TodoFields }; // doing は、作業中の印が無い形(チェックボックス)なら null

/** 1つの TODO.md の課題。詳細と資料は、課題を押すと出す。words(絞り込みの言葉)が詳細か資料にだけあるものは、はじめから出しておく */
export default function TodoList({ app, todo, items, words = [], on }: ListProps) {
  const [busy, run] = useEdit(app, on);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [removing, setRemoving] = useState<TodoLine | null>(null);
  const [opened, setOpened] = useState<Record<string, boolean>>({});
  const query = words.join(" ");
  useEffect(() => setOpened({}), [query]); // 前に閉じたものも、新しい言葉が中にあれば開く
  const can = editable(todo);
  const start = (item: TodoLine) => {
    api
      .TodoSource(app.name, todo.file, ref(item))
      .then((x) => x && setEditing({ item, text: { title: x.title, detail: x.detail, docs: x.docs }, doing: x.doing ?? null, has: x }))
      .catch((e) => on.onNotice(message(e)));
  };
  const save = async () => {
    if (editing && (await run(() => api.SetTodo(app.name, todo.file, ref(editing.item), { ...editing.text, doing: editing.doing }), t.todoSet))) setEditing(null);
  };
  const submit = () => !busy && editing && filled(editing.text) && save();
  const form = editing && (
    <div className="editor">
      <Fields text={editing.text} has={editing.has} row={editing.item.row} focus onChange={(text) => setEditing({ ...editing, text })} onSave={submit} onCancel={() => setEditing(null)} />
      <span className="buttons">
        {editing.doing !== null && (
          <label onKeyDown={(e) => (e.key === "Enter" ? submit() : e.key === "Escape" && setEditing(null))}>
            <input type="checkbox" checked={editing.doing} onChange={(e) => setEditing({ ...editing, doing: e.target.checked })} />
            {t.inProgress}
          </label>
        )}
        <button className="button small" onClick={save} disabled={busy || !filled(editing.text)}>{t.save}</button>
        <button className="button small" onClick={() => setEditing(null)}>{t.cancel}</button>
      </span>
    </div>
  );
  return (
    <ul className="list">
      {items.map((i) => {
        const open = opened[i.key] ?? words.some((w) => !i.text.toLowerCase().includes(w) && inside(i).includes(w));
        return (
          <li key={i.number} className="todo">
            {can && <button className="check" disabled={busy} onClick={() => run(() => api.FinishTodo(app.name, todo.file, ref(i)), t.todoFinished)} aria-label={t.finish} title={t.finish} />}
            <span className={"tag" + (i.doing ? " doing" : "")}>{i.doing ? t.inProgress : i.number}</span>
            {editing?.item.key === i.key && can ? form : (
              <>
                <Text item={i} open={open} onToggle={() => setOpened({ ...opened, [i.key]: !open })} />
                {can && (
                  <span className="end tools">
                    <button disabled={busy} onClick={() => start(i)} aria-label={t.todoEdit} title={t.todoEdit}>
                      {EDIT_ICON}
                    </button>
                    <Trash disabled={busy} onClick={() => setRemoving(i)} />
                  </span>
                )}
              </>
            )}
          </li>
        );
      })}
      {/* 書いている間にほかで変わっても、書いたものが消えないようにする */}
      {editing && !items.some((i) => i.key === editing.item.key) && <li className="todo">{form}</li>}
      {removing && <Remove app={app} todo={todo} item={removing} run={run} onClose={() => setRemoving(null)} />}
    </ul>
  );
}

/** 済みにして残してある課題。はじめは数だけを出す */
export function DoneList({ app, todo, on }: { app: AppStatus; todo: Todo; on: OnTodo }) {
  const [busy, run] = useEdit(app, on);
  const [shown, setShown] = useState(false);
  const [removing, setRemoving] = useState<TodoLine | null>(null);
  const [opened, setOpened] = useState<Record<string, boolean>>({});
  const items = todo.done ?? [];
  if (!items.length) return null;
  return (
    <div className="done">
      <button className="title" aria-expanded={shown} onClick={() => setShown(!shown)}>
        {t.todoDone(items.length)}
        <Arrow open={shown} />
      </button>
      {shown && (
        <ul className="list">
          {items.map((i) => (
            <li key={i.line} className="todo">
              <button className="check on" disabled={busy} onClick={() => run(() => api.ReopenTodo(app.name, todo.file, ref(i)), t.todoReopened)} aria-label={t.reopen} title={t.reopen}>
                <svg width="14" height="14" viewBox="0 0 14 14"><path d={i.mark === "❌" ? "M4 4L10 10M10 4L4 10" : "M3 7.5L6 10L11 4"} /></svg>
              </button>
              <Text item={i} open={!!opened[i.key]} onToggle={() => setOpened({ ...opened, [i.key]: !opened[i.key] })} />
              <span className="end tools"><Trash disabled={busy} onClick={() => setRemoving(i)} /></span>
            </li>
          ))}
        </ul>
      )}
      {removing && <Remove app={app} todo={todo} item={removing} run={run} onClose={() => setRemoving(null)} />}
    </div>
  );
}

const Arrow = ({ open }: { open: boolean }) => <svg className={open ? "open" : ""} width="10" height="10" viewBox="0 0 10 10"><path d="M3 1.5L7 5L3 8.5" /></svg>;

/** 課題の名前。1行に収め、詳細か資料があれば、押すと名前の残りと一緒に出す */
function Text({ item, open, onToggle }: { item: TodoLine; open: boolean; onToggle: () => void }) {
  if (!item.detail && !item.docs) return <div className="wrap line" title={item.text}>{item.text}</div>;
  return (
    <div className="wrap">
      <button className="title" aria-expanded={open} onClick={onToggle} title={open ? undefined : item.text}>
        <span className={open ? "" : "line"}>{item.text}</span>
        <Arrow open={open} />
      </button>
      {open && (
        <div className="more-text">
          {item.detail && <p>{item.detail}</p>}
          {item.docs && <p><span>{t.todoDocs}</span>{item.docs}</p>}
        </div>
      )}
    </div>
  );
}

function Trash({ disabled, onClick }: { disabled: boolean; onClick: () => void }) {
  return (
    <button disabled={disabled} onClick={onClick} aria-label={t.todoRemove} title={t.todoRemove}>
      <svg width="16" height="16" viewBox="0 0 16 16"><path d="M2.5 4.5H13.5M6 4.5V2.5H10V4.5M4 4.5L4.6 13.5H11.4L12 4.5M6.8 7V11M9.2 7V11" /></svg>
    </button>
  );
}

type RemoveProps = { app: AppStatus; todo: Todo; item: TodoLine; run: ReturnType<typeof useEdit>[1]; onClose: () => void };

/** 消す前に聞く */
function Remove({ app, todo, item, run, onClose }: RemoveProps) {
  const remove = () => {
    onClose();
    run(() => api.RemoveTodo(app.name, todo.file, ref(item)), t.todoRemoved);
  };
  return createPortal(<Confirm title={t.todoRemoveTitle} lines={[item.text]} action={t.todoRemove} onDone={remove} onCancel={onClose} />, document.body);
}

/** 絞り込みで見る、詳細と資料 */
export const inside = (i: TodoLine) => `${i.detail ?? ""} ${i.docs ?? ""}`.toLowerCase();

const EMPTY: TodoText = { title: "", detail: "", docs: "" };
const filled = (text: TodoText) => !!text.title.trim();
const ref = (i: TodoLine) => ({ line: i.line, key: i.key });

type FieldsProps = {
  text: TodoText;
  has: TodoFields;
  row: boolean; // 表。どの欄も1行なので、詳細でも Enter で書き込む
  focus?: boolean;
  brief?: boolean; // 課題を書き始めるまで、ほかの欄を出さない
  onChange: (text: TodoText) => void;
  onSave: () => void;
  onCancel?: () => void;
  around?: (title: ReactNode) => ReactNode; // 課題の欄を包むもの
};

/** 課題・詳細・資料の欄 */
function Fields({ text, has, row, focus, brief, onChange, onSave, onCancel, around = (title) => title }: FieldsProps) {
  const field = (name: keyof TodoText, label: string, lines = false) => (
    <textarea
      rows={1}
      autoFocus={focus && name === "title"}
      value={text[name]}
      onChange={(e) => onChange({ ...text, [name]: e.target.value })}
      onKeyDown={(e: KeyboardEvent) => {
        if (e.nativeEvent.isComposing) return; // 変換を決める Enter
        if (e.key === "Escape") onCancel?.();
        if (e.key === "Enter" && (!lines || e.ctrlKey)) {
          e.preventDefault();
          onSave();
        }
      }}
      placeholder={label}
      aria-label={label}
      title={label}
    />
  );
  const rest = !brief || !!(text.title || text.detail || text.docs);
  return (
    <div className="todo-fields">
      <div>{around(field("title", t.todoTitle))}</div>
      {(has.hasDetail || text.detail) && rest && field("detail", t.todoDetail, !row)}
      {(has.hasDocs || text.docs) && rest && field("docs", t.todoDocs)}
    </div>
  );
}

type AddProps = { app: AppStatus; todo?: Todo; focus?: boolean; on: OnTodo; onAdded?: () => void };

/** 課題を1つ足す欄。todo が無ければ、TODO.md を新しく作る */
export function AddTodo({ app, todo, focus, on, onAdded }: AddProps) {
  const [busy, run] = useEdit(app, on);
  const [text, setText] = useState(EMPTY);
  const [chosen, setChosen] = useState(0);
  const places = todo?.sections ?? [];
  const at = chosen < places.length ? chosen : 0;
  const has = todo ? places[at] : { hasDetail: true, hasDocs: true };
  const ok = !busy && filled(text);
  const add = async () => {
    if (!ok) return;
    const done = await (todo ? run(() => api.AddTodo(app.name, todo.file, at, places[at], text), t.todoAdded) : run(() => api.CreateTodo(app.name, text), t.todoCreated));
    if (!done) return;
    setText(EMPTY);
    onAdded?.();
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add();
  };
  const around = (title: ReactNode) => (
    <>
      <Enter action={t.todoAdd} disabled={!ok}>{title}</Enter>
      {places.length > 1 && (
        <select value={at} onChange={(e) => setChosen(Number(e.target.value))} aria-label={t.todoPlace} title={t.todoPlace}>
          {places.map((p, i) => <option key={i} value={i}>{p.title}</option>)}
        </select>
      )}
    </>
  );
  return (
    <form className="add" onSubmit={submit}>
      <Fields text={text} has={has} row={!todo || !places[at].box} focus={focus} brief onChange={setText} onSave={add} around={around} />
    </form>
  );
}
