import { useId, useState, type FormEvent } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, Folder, Project, Report } from "../bindings/github.com/secondarykey/habu/status";
import { chooseFolder, message, shortName } from "./view";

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
        <h2 id={title}>プロジェクトの登録</h2>
        <p className="mono wrap">{folder.dir}</p>
        <ul className="picks">
          {items.map((x, i) => (
            <li key={x.dir} className={x.dir === folder.dir ? "" : "in"}>
              <label className="choice">
                <input type="checkbox" checked={x.pick} disabled={!!x.registered} onChange={(e) => set(x.dir, { pick: e.target.checked })} />
                <span className="wrap">{x.dir === folder.dir ? "このフォルダ" : x.dir.slice(folder.dir.length).replace(/^[\\/]/, "")}</span>
              </label>
              {x.registered ? (
                <span className="sub">{x.registered} として登録してある</span>
              ) : x.pick ? (
                <input value={x.name} onChange={(e) => set(x.dir, { name: e.target.value })} aria-label={`${i + 1} 番目の名前`} required />
              ) : (
                <span className="sub">{x.repo ? "" : "Git ではない"}</span>
              )}
            </li>
          ))}
        </ul>
        {error && <p className="danger wrap" role="alert">{error}</p>}
        <div className="fields">
          <GroupInput value={category} groups={groups} onChange={setCategory} />
          <button className="button" disabled={busy || picked.length === 0}>{picked.length > 1 ? `${picked.length} 個を登録` : "登録"}</button>
          <button type="button" className="button" onClick={onCancel} disabled={busy}>やめる</button>
        </div>
      </form>
    </div>
  );
}

type AskProps = {
  app: AppStatus;
  onDone: (name: string, report: Report | null) => void;
  onCancel: () => void;
};

const STATES = ["開発中", "公開中", "保守", "休止"];

/** 登録してあるアプリの、グループ・名前・フォルダと、人が書くこと(状態・概要・公開先・メモ)を変更する */
export function Edit({ app, groups, onDone, onCancel }: AskProps & { groups: string[] }) {
  const [next, setNext] = useState<Project>({
    category: app.category,
    name: shortName(app),
    dir: app.dir,
    state: app.state,
    summary: app.summary,
    release: app.release,
    memo: app.memo,
  });
  const { busy, error, run } = useEdit();
  const states = useId();
  const set = (change: Partial<Project>) => setNext({ ...next, ...change });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      const r = await api.EditProject(app.name, next);
      if (r) onDone(r.name, r.report);
    });
  };
  const choose = async () => {
    const dir = await chooseFolder("プロジェクトのフォルダを選ぶ");
    if (dir) set({ dir });
  };
  return (
    <form className="ask edit" onSubmit={submit}>
      <div className="fields">
        <GroupInput value={next.category} groups={groups} onChange={(category) => set({ category })} />
        <label>名前<input value={next.name} onChange={(e) => set({ name: e.target.value })} required /></label>
        <label>
          状態
          <input value={next.state} onChange={(e) => set({ state: e.target.value })} list={states} onFocus={(e) => e.target.select()} />
          <datalist id={states}>{STATES.map((x) => <option key={x} value={x} />)}</datalist>
        </label>
      </div>
      <div className="fields">
        <span className="folder"><span className="sub">フォルダ</span><span className="mono wrap">{next.dir}</span></span>
        <button type="button" className="button tiny" onClick={choose} disabled={busy}>選び直す</button>
      </div>
      <div className="fields wide">
        <label>概要<input value={next.summary} onChange={(e) => set({ summary: e.target.value })} /></label>
        <label>公開先<input value={next.release} onChange={(e) => set({ release: e.target.value })} /></label>
        <label>メモ<textarea rows={3} value={next.memo} onChange={(e) => set({ memo: e.target.value })} /></label>
      </div>
      {error && <p className="danger wrap" role="alert">{error}</p>}
      <span className="buttons">
        <button className="button" disabled={busy}>変更</button>
        <button type="button" className="button" onClick={onCancel} disabled={busy}>やめる</button>
      </span>
    </form>
  );
}

/** 登録を削除する */
export function Remove({ app, onDone, onCancel }: AskProps) {
  const { busy, error, run } = useEdit();
  return (
    <div className="ask">
      <p>登録を削除します。フォルダの中身はそのままですが、ここに書いた状態・概要・公開先・メモは消えます。</p>
      <span className="buttons">
        <button className="button small delete sure" onClick={() => run(async () => onDone(app.name, await api.RemoveProject(app.name)))} disabled={busy}>削除</button>
        <button className="button small" onClick={onCancel} disabled={busy}>やめる</button>
      </span>
      {error && <p className="danger wrap" role="alert">{error}</p>}
    </div>
  );
}

/** 前からあるグループを選ぶか、新しい名前を書く */
function GroupInput({ value, groups, onChange }: { value: string; groups: string[]; onChange: (v: string) => void }) {
  const list = useId();
  return (
    <label>
      グループ
      <input value={value} onChange={(e) => onChange(e.target.value)} list={list} placeholder="新しい名前も書ける" autoFocus onFocus={(e) => e.target.select()} required />
      <datalist id={list}>{groups.map((g) => <option key={g} value={g} />)}</datalist>
    </label>
  );
}
