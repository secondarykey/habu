import { useState, type ReactNode } from "react";

type Props = {
  title: string;
  tone?: string;
  path?: string; // 小さく出す。渡すと見出しを1行に収め、幅が足りなければこれを前から省く
  opened?: boolean; // はじめから開いておく
  onOpen?: (open: boolean) => void; // 開け閉めした
  summary: ReactNode; // 閉じていても分かるように、見出しに出す要点
  action?: ReactNode; // 閉じていても押せるもの
  children?: ReactNode; // 無ければ、開け閉めしない
};

/** 見出しを押すと開く欄。opened で無ければ、はじめは閉じている */
export default function Fold({ title, tone, path, opened = false, onOpen, summary, action, children }: Props) {
  const [open, setOpen] = useState(opened);
  const toggle = () => {
    setOpen(!open);
    onOpen?.(!open);
  };
  const text = <><span className={"name " + (tone ?? "")}>{title}</span>{path && <span className="path" title={path}><bdi>{path}</bdi></span>}{summary}</>;
  return (
    <section>
      <div className={"heading" + (children && open ? "" : " closed")}>
        <h2 className={"folding" + (path === undefined ? "" : " line")}>
          {children ? (
            <button aria-expanded={open} onClick={toggle}>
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
