import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { t } from "./text";

const FIRST = 224;
const MIN = 160;
const MAX = 560;

type Props = {
  name: string; // 一覧の幅を覚えておく名前
  rest: number; // 右の画面に残す幅。style.css の nav と同じ
};

/** 一覧と右の画面の境目。ドラッグか左右のキーで一覧の幅を変え、ダブルクリックで元に戻す */
export default function Split({ name, rest }: Props) {
  const [width, setWidth] = useState(() => Number(localStorage.getItem(name)) || FIRST);
  const clamp = (w: number) => Math.round(Math.max(Math.min(w, MAX, document.getElementById("root")!.clientWidth - rest), MIN));

  useEffect(() => {
    document.documentElement.style.setProperty("--side-width", `${width}px`);
    localStorage.setItem(name, String(width));
  }, [name, width]);

  const grip = useRef(0); // つかんだ所と一覧の端のずれ。つかんだ瞬間に動かないようにする

  const down = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault(); // 文字を選ばせない
    e.currentTarget.setPointerCapture(e.pointerId);
    grip.current = e.clientX - e.currentTarget.previousElementSibling!.getBoundingClientRect().right;
  };
  const move = (e: PointerEvent<HTMLDivElement>) => {
    if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
    setWidth(clamp(e.clientX - e.currentTarget.parentElement!.getBoundingClientRect().left - grip.current));
  };
  const key = (e: KeyboardEvent) => {
    const step = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
    if (step) setWidth((w) => clamp(w + step));
  };

  return (
    <div
      className="split"
      role="separator"
      aria-orientation="vertical"
      aria-label={t.treeWidth}
      aria-valuenow={width}
      aria-valuemin={MIN}
      aria-valuemax={MAX}
      tabIndex={0}
      onPointerDown={down}
      onPointerMove={move}
      onKeyDown={key}
      onDoubleClick={() => setWidth(FIRST)}
    />
  );
}
