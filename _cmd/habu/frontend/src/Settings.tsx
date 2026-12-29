import { useEffect, useId, useState } from "react";
import type { Settings as Value, State } from "../bindings/github.com/secondarykey/habu/api";
import Openers from "./Openers";
import { setLanguage, t } from "./text";

/** 設定を画面に効かせる。文は、このあとに描いたものから変わる */
export function apply(state: State) {
  setLanguage(state.language);
  document.documentElement.dataset.theme = state.settings.theme; // 色は style.css が決める
}

type Props = {
  value: Value;
  terminal: string; // ターミナルの名前。開けなければ空
  onChange: (next: Value) => Promise<string>; // 変えられなければ、その理由を返す
  onClose: () => void;
};

/** アプリの設定。選ぶとすぐに変わり、残る */
export default function Settings({ value, terminal, onChange, onClose }: Props) {
  const title = useId();
  const [error, setError] = useState("");
  const set = async (next: Value) => setError(await onChange(next));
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
        <Choice
          label={t.language}
          value={value.language}
          options={[["system", t.system], ["ja", "日本語"], ["en", "English"]]}
          onChange={(language) => set({ ...value, language })}
          autoFocus
        />
        <Choice
          label={t.theme}
          value={value.theme}
          options={[["system", t.system], ["light", t.light], ["dark", t.dark]]}
          onChange={(theme) => set({ ...value, theme })}
        />
        {error && <p className="danger wrap" role="alert">{error}</p>}
        <Openers value={value.openers ?? []} terminal={terminal} onChange={(openers) => onChange({ ...value, openers })} />
      </div>
    </div>
  );
}

type ChoiceProps = { label: string; value: string; options: [string, string][]; onChange: (value: string) => void; autoFocus?: boolean };

function Choice({ label, value, options, onChange, autoFocus }: ChoiceProps) {
  const name = useId();
  return (
    <fieldset>
      <legend>{label}</legend>
      <div className="segments">
        {options.map(([v, text]) => (
          <label key={v}>
            <input type="radio" name={name} checked={v === value} onChange={() => onChange(v)} autoFocus={autoFocus && v === value} />
            <span>{text}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
