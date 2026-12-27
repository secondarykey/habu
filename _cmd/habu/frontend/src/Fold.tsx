import { useState, type ReactNode } from "react";

type Props = {
  title: string;
  tone?: string;
  summary: ReactNode; // 閉じていても分かるように、見出しに出す要点
  action?: ReactNode; // 閉じていても押せるもの
  children?: ReactNode; // 無ければ、開け閉めしない
};

/** 見出しを押すと開く欄。はじめは閉じている */
export default function Fold({ title, tone, summary, action, children }: Props) {
  const [open, setOpen] = useState(false);
  const text = <><span className={"name " + (tone ?? "")}>{title}</span>{summary}</>;
  return (
    <section>
      <div className={"heading" + (children && open ? "" : " closed")}>
        <h2 className="folding">
          {children ? (
            <button aria-expanded={open} onClick={() => setOpen(!open)}>
              <svg className={open ? "open" : ""} width="10" height="10" viewBox="0 0 10 10"><path d="M3 1.5L7 5L3 8.5" /></svg>
              {text}
            </button>
          ) : text}
        </h2>
        {action}
      </div>
      {open && children}
    </section>
  );
}
