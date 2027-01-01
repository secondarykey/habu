import { Fragment, useId, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, Command, Folder, Project, Report } from "../bindings/github.com/secondarykey/habu/status";
import Confirm from "./Confirm";
import { REMOVE_ICON } from "./icons";
import { t } from "./text";
import { chooseFolder, message, shortName, titleOf } from "./view";

/** 登録を書き換えるあいだの、待ちとエラー */
function useEdit() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const run = async (edit: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await edit();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, run };
}

type RegisterProps = { folder: Folder; groups: string[]; onAdded: (added: Project[]) => void; onCancel: () => void };

/** 選んだフォルダを登録する。今の画面の上に重ねて出す */
export function Register({ folder, groups, onAdded, onCancel }: RegisterProps) {
  const [category, setCategory] = useState(folder.category);
  const [items, setItems] = useState(folder.items ?? []);
  const { busy, error, run } = useEdit();
  const title = useId();
  const picked = items.filter((x) => x.pick);
  const set = (dir: string, change: { pick?: boolean; name?: string }) => setItems(items.map((x) => (x.dir === dir ? { ...x, ...change } : x)));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(async () => onAdded((await api.AddProjects(picked.map((x) => ({ category, name: x.name, dir: x.dir })))) ?? []));
  };

  return (
    <div className="over" onKeyDown={(e) => e.key === "Escape" && !busy && onCancel()}>
      <form className="register" role="dialog" aria-modal="true" aria-labelledby={title} onSubmit={submit}>
        <h2 id={title}>{t.register}</h2>
        <p className="mono wrap">{folder.dir}</p>
        <ul className="picks">
          {items.map((x, i) => (
            <li key={x.dir} className={x.dir === folder.dir ? "" : "in"}>
              <label className="choice">
                <input type="checkbox" checked={x.pick} disabled={!!x.registered} onChange={(e) => set(x.dir, { pick: e.target.checked })} />
                <span className="wrap">{x.dir === folder.dir ? t.thisFolder : x.dir.slice(folder.dir.length).replace(/^[\\/]/, "")}</span>
              </label>
              {x.registered ? (
                <span className="sub">{t.addedAs(titleOf(x.registered))}</span>
              ) : x.pick ? (
                <input value={x.name} onChange={(e) => set(x.dir, { name: e.target.value })} aria-label={t.nthName(i + 1)} required />
              ) : (
                <span className="sub">{x.repo ? "" : t.notGit}</span>
              )}
            </li>
          ))}
        </ul>
        {error && <p className="danger wrap" role="alert">{error}</p>}
        <div className="fields">
          <GroupInput value={category} groups={groups} onChange={setCategory} />
          <button className="button" disabled={busy || picked.length === 0}>{t.addN(picked.length)}</button>
          <button type="button" className="button" onClick={onCancel} disabled={busy}>{t.cancel}</button>
        </div>
      </form>
    </div>
  );
}

type EditProps = {
  app: AppStatus;
  dir: string; // はじめに入れておくフォルダ
  groups: string[];
  known: Command[]; // コマンドの候補
  onDone: (name: string, report: Report | null) => void;
  onRemoved: (name: string, report: Report | null) => void;
  onCancel: () => void;
};

/** 登録してあるアプリの、グループ・名前・フォルダと、人が書くこと(状態・概要・公開先・メモ・コマンド)を変更する。登録の削除もここから */
export function Edit({ app, dir, groups, known, onDone, onRemoved, onCancel }: EditProps) {
  const [next, setNext] = useState<Project>({
    category: app.category,
    name: shortName(app),
    dir,
    state: app.state,
    summary: app.summary,
    release: app.release,
    memo: app.memo,
    commands: app.commands,
  });
  const { busy, error, run } = useEdit();
  const [removing, setRemoving] = useState(false); // 削除してよいか聞いている
  const states = useId();
  const set = (change: Partial<Project>) => setNext({ ...next, ...change });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      const r = await api.EditProject(app.name, next);
      if (r) onDone(r.name, r.report);
    });
  };
  const remove = () => {
    setRemoving(false);
    run(async () => onRemoved(app.name, await api.RemoveProject(app.name)));
  };
  const choose = async () => {
    const dir = await chooseFolder(t.chooseProject);
    if (dir) set({ dir });
  };
  return (
    <form className="ask edit" onSubmit={submit}>
      <div className="fields">
        <GroupInput value={next.category} groups={groups} onChange={(category) => set({ category })} />
        <label>{t.name}<input value={next.name} onChange={(e) => set({ name: e.target.value })} required /></label>
        <label>
          {t.state}
          <input value={next.state} onChange={(e) => set({ state: e.target.value })} list={states} onFocus={(e) => e.target.select()} />
          <datalist id={states}>{t.states.map((x) => <option key={x} value={x} />)}</datalist>
        </label>
      </div>
      <div className="fields">
        <span className="folder"><span className="sub">{t.folder}</span><span className="mono wrap">{next.dir}</span></span>
        <button type="button" className="button tiny" onClick={choose} disabled={busy}>{t.chooseAgain}</button>
      </div>
      <div className="fields wide">
        <label>{t.summary}<input value={next.summary} onChange={(e) => set({ summary: e.target.value })} /></label>
        <label>{t.release}<input value={next.release} onChange={(e) => set({ release: e.target.value })} /></label>
        <label>{t.memo}<textarea rows={3} value={next.memo} onChange={(e) => set({ memo: e.target.value })} /></label>
      </div>
      <Commands value={next.commands ?? []} known={known} onChange={(commands) => set({ commands })} />
      {error && <p className="danger wrap" role="alert">{error}</p>}
      <span className="buttons">
        <button className="button" disabled={busy}>{t.save}</button>
        <button type="button" className="button" onClick={onCancel} disabled={busy}>{t.cancel}</button>
        <button type="button" className="button delete" onClick={() => setRemoving(true)} disabled={busy} title={t.removeHint}>{t.remove}</button>
      </span>
      {removing && createPortal(<Confirm title={t.removeTitle(titleOf(app.name))} lines={[t.removeConfirm]} action={t.remove} danger onDone={remove} onCancel={() => setRemoving(false)} />, document.body)}
    </form>
  );
}

/** 画面のボタンで動かすコマンド。ほかのプロジェクトに書いたものを候補に出し、選んでから直せる */
function Commands({ value, known, onChange }: { value: Command[]; known: Command[]; onChange: (v: Command[]) => void }) {
  const list = useId();
  const set = (i: number, change: Partial<Command>) => onChange(value.map((c, n) => (n === i ? { ...c, ...change } : c)));
  const write = (i: number, command: string) => {
    const same = known.find((k) => k.command === command);
    set(i, { command, ...(same && !value[i].name && { name: same.name }) });
  };
  return (
    <div className="commands">
      {value.length > 0 && <><span className="sub">{t.commandName}</span><span className="sub">{t.command}</span><i /></>}
      {value.map((c, i) => (
        <Fragment key={i}>
          <input value={c.name} onChange={(e) => set(i, { name: e.target.value })} aria-label={t.commandName} />
          {/* 選ぶと名前も入るので、足したらここから書く */}
          <input className="mono" value={c.command} onChange={(e) => write(i, e.target.value)} list={list} spellCheck={false} autoFocus={!c.name && !c.command} aria-label={t.command} />
          <button type="button" className="update" onClick={() => onChange(value.filter((_, n) => n !== i))} aria-label={t.commandRemove(c.name)} title={t.commandRemove(c.name)}>{REMOVE_ICON}</button>
        </Fragment>
      ))}
      <button type="button" className="button tiny" onClick={() => onChange([...value, { name: "", command: "" }])}>{t.commandAdd}</button>
      <datalist id={list}>{[...new Set(known.map((k) => k.command))].map((x) => <option key={x} value={x} />)}</datalist>
    </div>
  );
}

/** 前からあるグループを選ぶか、新しい名前を書く */
function GroupInput({ value, groups, onChange }: { value: string; groups: string[]; onChange: (v: string) => void }) {
  const list = useId();
  return (
    <label>
      {t.groupLabel}
      <input value={value} onChange={(e) => onChange(e.target.value)} list={list} placeholder={t.groupPlaceholder} autoFocus onFocus={(e) => e.target.select()} required />
      <datalist id={list}>{groups.map((g) => <option key={g} value={g} />)}</datalist>
    </label>
  );
}
