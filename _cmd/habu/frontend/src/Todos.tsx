import { useState, type FormEvent } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, Todo } from "../bindings/github.com/secondarykey/habu/status";
import CommitTodo from "./CommitTodo";
import Enter from "./Enter";
import { ADD_ICON } from "./icons";
import OpenDoc from "./OpenDoc";
import { t } from "./text";
import TodoList, { AddTodo, DoneList, editable, inside, listless, sorted, type OnTodo } from "./TodoList";
import { Name } from "./Work";
import { doingTodos, folderOf, message, titleOf, todoCount, todoPath, uncommittedTodo } from "./view";

const FIRST = 8; // 1つの TODO.md で、はじめに出す数

type Props = {
  apps: AppStatus[];
  inbox: string[];
  onSelect: (name: string) => void;
  onInbox: (inbox: string[]) => void;
  on: OnTodo;
};

// 状態は人が書くものなので、どちらの言語で書いてあっても読む
const rank = (a: AppStatus) => (doingTodos(a).length ? 0 : /休止|paused/i.test(a.state) ? 3 : /保守|maintenance/i.test(a.state) ? 2 : 1);
const usual = (state: string) => !state || /開発中|^active$/i.test(state);

/** 全部の TODO.md の終わっていない課題と、INBOX.md のメモ */
export default function Todos({ apps, inbox, onSelect, onInbox, on }: Props) {
  const { onNotice } = on;
  const [query, setQuery] = useState("");
  const [memo, setMemo] = useState("");
  const [busy, setBusy] = useState(false);
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const files = apps
    .map((app) => ({ app, at: Date.parse(app.lastActivity ?? "0") }))
    .sort((a, b) => rank(a.app) - rank(b.app) || b.at - a.at)
    .flatMap(({ app }) => (app.todos ?? []).map((todo) => ({ app, todo, items: pick(app, todo, words) })));
  // 最後の課題を済みにしても、コミットするまでは出しておく
  const listed = files.filter((f) => f.items.length > 0 || (!words.length && !f.todo.free && uncommittedTodo(f.app, f.todo)));
  const free = words.length ? [] : files.filter((f) => f.todo.free);
  const total = apps.reduce((n, a) => n + todoCount(a), 0);
  const shown = listed.reduce((n, f) => n + f.items.length, 0);

  const add = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      onInbox((await api.AddInbox(memo)) ?? []);
      setMemo("");
    } catch (e) {
      onNotice(message(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page">
      <section>
        <div className="heading">
          <h2>INBOX.md</h2>
          <span>{t.inboxHint}</span>
          {inbox.length > 0 && <button className="button tiny end" onClick={() => api.OpenInbox().catch((e) => onNotice(message(e)))}>{t.openFile}</button>}
        </div>
        {inbox.length > 0 && <ul className="inbox">{inbox.map((x, i) => <li key={i} className="wrap">{x}</li>)}</ul>}
        <form className="add" onSubmit={add}>
          <Enter action={t.inboxAdd} disabled={busy || !memo.trim()}>
            <input value={memo} onChange={(e) => setMemo(e.target.value)} placeholder={t.inboxPlaceholder} aria-label={t.inboxLabel} />
          </Enter>
        </form>
      </section>

      <section>
        <div className="heading">
          <h1>{t.todosTitle}</h1>
          <span role="status">{words.length ? t.of(total, shown) : t.items(total)}</span>
        </div>
        <div className="filters">
          <input type="search" placeholder={t.todosSearch} aria-label={t.todosSearchLabel} value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
        <div className="todo-files">
          {listed.map(({ app, todo, items }) => (
            <TodoFile key={todo.file} app={app} todo={todo} items={items} all={words.length > 0} words={words} on={on} onSelect={onSelect} />
          ))}
        </div>
        {listed.length === 0 && <p className="none">{words.length ? t.noMatches : t.none}</p>}
      </section>

      {free.length > 0 && (
        <section>
          <div className="heading">
            <h2>{t.freeTitle}</h2>
            <span>{t.freeHint}</span>
          </div>
          <ul className="list">
            {free.map(({ app, todo }) => (
              <li key={todo.file}>
                <button className="link" onClick={() => onSelect(app.name)}><Name app={app} /></button>
                <Sub app={app} todo={todo} />
                <CommitTodo app={app} todo={todo} on={on} />
                <span className="end"><OpenDoc app={app.name} path={todoPath(app, todo)} onNotice={onNotice} /></span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

/** 作業中を先にした課題。プロジェクトの名前が当てはまれば全部、そうでなければ中身が当てはまるものだけ */
function pick(app: AppStatus, todo: Todo, words: string[]) {
  const name = `${titleOf(app.name)} ${todo.label}`.toLowerCase();
  return sorted((todo.items ?? []).filter((i) => words.every((w) => name.includes(w) || i.text.toLowerCase().includes(w) || inside(i).includes(w))));
}

type FileProps = { app: AppStatus; todo: Todo; items: ReturnType<typeof pick>; all: boolean; words: string[]; on: OnTodo; onSelect: (name: string) => void };

function TodoFile({ app, todo, items, all, words, on, onSelect }: FileProps) {
  const [adding, setAdding] = useState(false);
  const [more, setMore] = useState(false);
  const shown = all || more || items.length <= FIRST + 1 ? items : items.slice(0, FIRST); // 「ほか 1 件」にするくらいなら、そのまま出す
  return (
    <section>
      <div className="heading">
        <button className="link" onClick={() => onSelect(app.name)}><Name app={app} /></button>
        <Sub app={app} todo={todo} />
        <CommitTodo app={app} todo={todo} on={on} />
        <span>{t.items(items.length)}{!usual(app.state) && ` · ${app.state}`}</span>
        {listless(todo) && <span className="dirty" title={t.freeHint}>{t.free}</span>}
        <span className="end buttons">
          {editable(todo) && <button className="update" aria-expanded={adding} onClick={() => setAdding(!adding)} aria-label={t.todoAdd} title={t.todoAdd}>{ADD_ICON}</button>}
          <OpenDoc app={app.name} path={todoPath(app, todo)} onNotice={on.onNotice} />
        </span>
      </div>
      <TodoList app={app} todo={todo} items={shown} words={words} on={on} />
      {shown.length < items.length && <button className="more" onClick={() => setMore(true)}>{t.more(items.length - shown.length)}</button>}
      {adding && editable(todo) && <AddTodo app={app} todo={todo} focus on={on} onAdded={() => setMore(true)} />}
      {!all && <DoneList app={app} todo={todo} on={on} />}
    </section>
  );
}

/** プロジェクトの中のフォルダにある TODO.md なら、その場所 */
function Sub({ app, todo }: { app: AppStatus; todo: Todo }) {
  const sub = folderOf(app, todo);
  return sub ? <span className="mono">{sub}</span> : null;
}
