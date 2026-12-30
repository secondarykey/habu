import { useEffect, useId, useRef, useState } from "react";
import type { Settings as Value, State } from "../bindings/github.com/secondarykey/habu/api";
import Openers from "./Openers";
import type { Icons } from "./OpenerIcon";
import { setLanguage, t } from "./text";

/** 設定を画面に効かせる。文は、このあとに描いたものから変わる */
export function apply(state: State) {
  setLanguage(state.language);
  document.documentElement.dataset.theme = state.settings.theme; // 色は style.css が決める
}

type Props = {
  value: Value;
  terminal: string; // ターミナルの名前。開けなければ空
  icons: Icons;
  onChange: (next: Value) => Promise<string>; // 変えられなければ、その理由を返す
  onClose: () => void;
};

/** アプリの設定。選ぶとすぐに変わり、残る */
export default function Settings({ value, terminal, icons, onChange, onClose }: Props) {
  const title = useId();
  const [page, setPage] = useState<"basic" | "programs">("basic");
  const [error, setError] = useState("");
  const latest = useRef(value); // 続けて変えたときに、前に変えたものを戻さないようにする
  useEffect(() => {
    latest.current = value;
  }, [value]);
  const change = async (part: Partial<Value>) => {
    latest.current = { ...latest.current, ...part };
    const failed = await onChange(latest.current);
    if (failed) latest.current = value;
    return failed;
  };
  const set = async (part: Partial<Value>) => setError(await change(part));
  // 押したボタンが消えたり押せなくなったりしても閉じられるように、フォーカスの場所によらず受け取る
  useEffect(() => {
    const close = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [onClose]);
  return (
    <div className="over" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="register settings" role="dialog" aria-modal="true" aria-labelledby={title}>
        <div className="heading">
          <h2 id={title}>{t.settings}</h2>
          <button className="button tiny end" onClick={onClose}>{t.close}</button>
        </div>
        <div className="tabs" role="group" aria-label={t.settings}>
          <button aria-pressed={page === "basic"} onClick={() => setPage("basic")} autoFocus>{t.basicTab}</button>
          <button aria-pressed={page === "programs"} onClick={() => setPage("programs")}>{t.programs}</button>
        </div>
        {/* 書きかけのものが残るように、出したまま隠す */}
        <div className="choices" hidden={page !== "basic"}>
          <Choice
            label={t.language}
            value={value.language}
            options={[["system", t.system], ["ja", "日本語"], ["en", "English"]]}
            onChange={(language) => set({ language })}
          />
          <Choice
            label={t.theme}
            value={value.theme}
            options={[["system", t.system], ["light", t.light], ["dark", t.dark]]}
            onChange={(theme) => set({ theme })}
          />
          <Message value={value.commitMessage} onChange={(commitMessage) => set({ commitMessage })} />
          {error && <p className="danger wrap" role="alert">{error}</p>}
        </div>
        <div hidden={page !== "programs"}>
          <Openers value={value.openers ?? []} terminal={terminal} icons={icons} onChange={(openers) => change({ openers })} />
        </div>
      </div>
    </div>
  );
}

/** TODO.md のコミットメッセージ。空なら、薄く出している決まった文になる。欄を離れるか、設定を閉じると残る */
function Message({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const [text, setText] = useState(value);
  useEffect(() => setText(value), [value]);
  const save = () => {
    if (text.trim() !== value) onChange(text);
  };
  const last = useRef(save);
  last.current = save;
  useEffect(() => () => last.current(), []); // Esc で閉じると、欄を離れたことにならない
  return (
    <label className="message">
      {t.commitMessage}
      <textarea rows={3} value={text} onChange={(e) => setText(e.target.value)} onBlur={save} placeholder={t.commitMessageDefault} />
    </label>
  );
}

type ChoiceProps = { label: string; value: string; options: [string, string][]; onChange: (value: string) => void };

function Choice({ label, value, options, onChange }: ChoiceProps) {
  const name = useId();
  return (
    <fieldset>
      <legend>{label}</legend>
      <div className="segments">
        {options.map(([v, text]) => (
          <label key={v}>
            <input type="radio" name={name} checked={v === value} onChange={() => onChange(v)} />
            <span>{text}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
