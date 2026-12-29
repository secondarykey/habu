import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, Todo } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";
import { message, todoPath } from "./view";

type Props = {
  app: string;
  path: string; // アプリのフォルダからの相対
  onNotice: (text: string) => void;
};

const open = ({ app, path, onNotice }: Props) => api.OpenDoc(app, path).catch((e) => onNotice(message(e)));

/** アプリの中の Markdown を、読むだけのウィンドウで開くリンク */
export default function DocLink(props: Props) {
  return <button className="link doc-link" onClick={() => open(props)} title={t.openWindow}>{props.path}</button>;
}

/** 見出しに置く、その TODO.md を読むだけのウィンドウで開くボタン */
export function OpenTodo({ app, todo, onNotice }: { app: AppStatus; todo: Todo; onNotice: Props["onNotice"] }) {
  const path = todoPath(app, todo);
  return <button className="button tiny" onClick={() => open({ app: app.name, path, onNotice })} aria-label={t.openTodo(path)} title={t.openTodo(path)}>{t.open}</button>;
}
