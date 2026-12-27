import { useState, type FormEvent } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, Todo } from "../bindings/github.com/secondarykey/habu/status";
import { Name } from "./Work";
import { doingTodos, message, todoCount } from "./view";

const FIRST = 8; // 1つの TODO.md で、はじめに出す数

type Props = {
  apps: AppStatus[];
  inbox: string[];
  onSelect: (name: string) => void;
  onInbox: (inbox: string[]) => void;
  onNotice: (text: string) => void;
};

const rank = (a: AppStatus) => (doingTodos(a).length ? 0 : a.state.includes("休止") ? 3 : a.state.includes("保守") ? 2 : 1);

/** 全部の TODO.md の終わっていない課題と、INBOX.md のメモ */
export default function Todos({ apps, inbox, onSelect, onInbox, onNotice }: Props) {
  const [query, setQuery] = useState("");
  const [memo, setMemo] = useState("");
  const [busy, setBusy] = useState(false);
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const files = apps
    .map((app) => ({ app, at: Date.parse(app.lastActivity ?? "0") }))
    .sort((a, b) => rank(a.app) - rank(b.app) || b.at - a.at)
    .flatMap(({ app }) => (app.todos ?? []).map((todo) => ({ app, todo, items: pick(app, todo, words) })));
  const listed = files.filter((f) => f.items.length > 0);
  const free = words.length ? [] : files.filter((f) => f.todo.free);
  const total = apps.reduce((n, a) => n + todoCount(a), 0);
  const shown = listed.reduce((n, f) => n + f.items.length, 0);

  const open = (app: AppStatus, todo: Todo) => {
    api.OpenTodo(app.name, todo.file).catch((e) => onNotice(message(e)));
  };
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
          <span>どのプロジェクトの話か決まっていないメモ</span>
          {inbox.length > 0 && <button className="button tiny end" onClick={() => api.OpenInbox().catch((e) => onNotice(message(e)))}>ファイルを開く</button>}
        </div>
        {inbox.length > 0 && <ul className="inbox">{inbox.map((x, i) => <li key={i} className="wrap">{x}</li>)}</ul>}
        <form className="add" onSubmit={add}>
          <input value={memo} onChange={(e) => setMemo(e.target.value)} placeholder="思いついたことを1行で" aria-label="INBOX.md に足すメモ" />
          <button className="button small" disabled={busy || !memo.trim()}>足す</button>
        </form>
      </section>

      <section>
        <div className="heading">
          <h1>課題</h1>
          <span role="status">{words.length ? `${total} 件のうち ${shown} 件` : `${total} 件`}</span>
        </div>
        <div className="filters">
          <input type="search" placeholder="名前・中身で絞る" aria-label="課題を名前・中身で絞る" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
        <div className="todo-files">
          {listed.map(({ app, todo, items }) => (
            <TodoFile key={todo.file} app={app} todo={todo} items={items} all={words.length > 0} onSelect={onSelect} onOpen={() => open(app, todo)} />
          ))}
        </div>
        {listed.length === 0 && <p className="none">{words.length ? "当てはまるものはありません。" : "ありません。"}</p>}
      </section>

      {free.length > 0 && (
        <section>
          <div className="heading">
            <h2>自由な書き方の TODO.md</h2>
            <span>課題を1つずつ拾えないので、ファイルを直接見てください</span>
          </div>
          <ul className="list">
            {free.map(({ app, todo }) => (
              <li key={todo.file}>
                <button className="link" onClick={() => onSelect(app.name)}><Name app={app} /></button>
                <Sub app={app} todo={todo} />
                <button className="button tiny end" onClick={() => open(app, todo)}>ファイルを開く</button>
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
  const name = `${app.name} ${todo.label}`.toLowerCase();
  const items = (todo.items ?? []).filter((i) => words.every((w) => name.includes(w) || i.text.toLowerCase().includes(w)));
  return items.sort((a, b) => Number(b.doing) - Number(a.doing));
}

type FileProps = { app: AppStatus; todo: Todo; items: ReturnType<typeof pick>; all: boolean; onSelect: (name: string) => void; onOpen: () => void };

function TodoFile({ app, todo, items, all, onSelect, onOpen }: FileProps) {
  const [more, setMore] = useState(false);
  const shown = all || more || items.length <= FIRST + 1 ? items : items.slice(0, FIRST); // 「ほか 1 件」にするくらいなら、そのまま出す
  return (
    <section>
      <div className="heading">
        <button className="link" onClick={() => onSelect(app.name)}><Name app={app} /></button>
        <Sub app={app} todo={todo} />
        <span>{items.length} 件{app.state && !app.state.includes("開発中") && `・${app.state}`}</span>
        <button className="button tiny end" onClick={onOpen}>TODO.md を開く</button>
      </div>
      <ul className="list">
        {shown.map((i) => (
          <li key={i.number}>
            <span className={"tag" + (i.doing ? " doing" : "")}>{i.doing ? "作業中" : i.number}</span>
            <span className="wrap">{i.text}</span>
          </li>
        ))}
      </ul>
      {shown.length < items.length && <button className="more" onClick={() => setMore(true)}>ほか {items.length - shown.length} 件</button>}
    </section>
  );
}

/** プロジェクトの中のフォルダにある TODO.md なら、その場所 */
function Sub({ app, todo }: { app: AppStatus; todo: Todo }) {
  const sub = todo.label.slice(app.name.length + 1);
  return sub ? <span className="mono">{sub}/</span> : null;
}
