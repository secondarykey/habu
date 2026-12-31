import type { ReactNode } from "react";
import { ENTER_ICON } from "./icons";
import { t } from "./text";

type Props = {
  action: string; // 押すと何をするか
  disabled: boolean;
  children: ReactNode; // 書く欄
};

/** 書く欄の右端に、Enter キーの形の送信ボタンを埋め込む。押しても書く欄から離れないので、続けて書ける */
export default function Enter({ action, disabled, children }: Props) {
  return (
    <span className="with-enter">
      {children}
      <button className="enter" disabled={disabled} onMouseDown={(e) => e.preventDefault()} aria-label={action} title={t.byEnter(action)}>{ENTER_ICON}</button>
    </span>
  );
}
