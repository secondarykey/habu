import { useId } from "react";
import { t } from "./text";

type Props = {
  title: string;
  lines: string[];
  quote?: string; // 書いてあるまま、改行も残して見せる文
  action: string;
  danger?: boolean;
  onDone: () => void;
  onCancel: () => void;
};

/** 時間のかかることや、消すことの前に聞く。はじめは「やめる」を選んでおく */
export default function Confirm({ title, lines, quote, action, danger, onDone, onCancel }: Props) {
  const id = useId();
  return (
    <div className="over" onKeyDown={(e) => e.key === "Escape" && onCancel()} onClick={(e) => e.target === e.currentTarget && onCancel()}>
      <div className="register confirm" role="alertdialog" aria-modal="true" aria-labelledby={id} aria-describedby={id + "text"}>
        <h2 id={id}>{title}</h2>
        <div id={id + "text"}>
          {lines.map((x) => <p key={x}>{x}</p>)}
          {quote && <p className="quote">{quote}</p>}
        </div>
        <span className="buttons">
          <button className={"button" + (danger ? " delete sure" : "")} onClick={onDone}>{action}</button>
          <button className="button" onClick={onCancel} autoFocus>{t.cancel}</button>
        </span>
      </div>
    </div>
  );
}
