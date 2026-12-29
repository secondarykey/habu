import type { ReactNode } from "react";

/** 「開く」ボタンのアイコン。Opener の id から、画像のデータ URL。まだ取り出していなければ null */
export type Icons = { [id in string]?: string } | null;

const line = (d: string) => <svg className="line-icon" width="20" height="20" viewBox="0 0 20 20" aria-hidden="true"><path d={d} /></svg>;

// 取り出せないときに代わりに出す絵
const DRAWN: Record<string, ReactNode> = {
  folder: line("M2.5 5.5V15.5H17.5V6.5H9.5L7.5 4.5H2.5Z"),
  terminal: line("M2.5 4H17.5V16H2.5ZM5.5 7.5L8.5 10L5.5 12.5M10 13H14"),
};

/** プログラムのアイコン。取り出せなければ、決まった絵か、名前の頭文字 */
export default function OpenerIcon({ id, name, icons }: { id: string; name: string; icons: Icons }) {
  const src = icons?.[id];
  return (
    <span className="opener-icon">
      {src ? <img src={src} alt="" draggable={false} /> : icons ? DRAWN[id] ?? <b aria-hidden="true">{[...name][0]?.toUpperCase()}</b> : null}
    </span>
  );
}
