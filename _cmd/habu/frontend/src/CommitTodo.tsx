import { useState } from "react";
import { createPortal } from "react-dom";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { Part, type AppStatus, type Todo } from "../bindings/github.com/secondarykey/habu/status";
import Confirm from "./Confirm";
import { COMMIT_ICON } from "./icons";
import { t } from "./text";
import type { OnTodo } from "./TodoList";
import { message, titleOf, todoPath, uncommittedTodo } from "./view";

type Props = {
  app: AppStatus;
  todo: Todo;
  on: OnTodo;
  onDone?: () => void; // コミットしたあとで、ほかにも調べ直すもの
};

/** TODO.md だけを、確かめてからコミットするボタン。コミットしていない変更があるときだけ出す。開く・更新とは重さが違うので、離して名前の横に置く */
export default function CommitTodo({ app, todo, on, onDone }: Props) {
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(""); // コミットしてよいか聞いているメッセージ
  if (!busy && !uncommittedTodo(app, todo)) return null;
  const path = todoPath(app, todo);
  const ask = () => {
    api
      .Settings()
      .then((s) => setAsking(s.commitMessage || t.commitMessageDefault))
      .catch((e) => on.onNotice(message(e)));
  };
  const commit = async () => {
    setAsking("");
    setBusy(true);
    try {
      const c = await api.CommitTodo(app.name, todo.file);
      on.onCommitted(c?.app ?? null, t.todoCommitted(path, c?.hash ?? ""));
      onDone?.();
    } catch (e) {
      on.onNotice(message(e));
      // ほかでコミットしたのかもしれないので、調べ直す
      api.Update(app.name, Part.PartWork).then((d) => d?.app && on.onApp(d.app)).catch(() => {});
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <button className="update commit-todo" onClick={ask} disabled={busy} aria-label={t.todoCommit(path)} title={t.todoCommit(path)}>{COMMIT_ICON}</button>
      {asking && createPortal(<Confirm title={t.todoCommitTitle(titleOf(app.name), path)} lines={[]} quote={asking} action={t.todoCommitDone} onDone={commit} onCancel={() => setAsking("")} />, document.body)}
    </>
  );
}
