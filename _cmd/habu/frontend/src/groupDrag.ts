import { useRef, useState, type MouseEvent, type PointerEvent as Press } from "react";

const SLOP = 5; // これだけ動かすまでは、押しただけとみなす
const EDGE = 24; // 一覧の上下の端から、これだけ内側に入ったら送る
const SPEED = 8;

/** ドラッグしているグループと、入れる所。before はすぐ下になるグループで、一番下なら空。離しても動かない所なら null */
export type Drag = { group: string; before: string | null };

/** グループの見出しをドラッグして並び替える。グループの section に data-group を付けておく */
export function useGroupDrag(onMove: (group: string, before: string) => void) {
  const list = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<Drag | null>(null);
  const dragged = useRef(false); // 離したときの click で、見出しを開け閉めしない

  const place = (group: string, y: number): string | null => {
    const sections = [...list.current!.querySelectorAll<HTMLElement>("section[data-group]")];
    const next = sections.findIndex((s) => {
      const r = s.getBoundingClientRect();
      return y < r.top + r.height / 2;
    });
    const at = next < 0 ? sections.length : next;
    const now = sections.findIndex((s) => s.dataset.group === group);
    return at === now || at === now + 1 ? null : (sections[at]?.dataset.group ?? "");
  };

  const start = (group: string) => (e: Press<HTMLElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture(e.pointerId); // ウィンドウの外で離しても分かるように
    const id = e.pointerId;
    const from = e.clientY;
    let y = from;
    let timer = 0;
    const listen = new AbortController();
    const follow = () => {
      const box = list.current!.getBoundingClientRect();
      if (y < box.top + EDGE) list.current!.scrollTop -= SPEED;
      else if (y > box.bottom - EDGE) list.current!.scrollTop += SPEED;
      const before = place(group, y);
      setDrag((d) => (d?.group === group && d.before === before ? d : { group, before }));
    };
    const end = () => {
      listen.abort();
      clearInterval(timer);
      setDrag(null);
    };
    const on = <K extends keyof WindowEventMap>(type: K, f: (e: WindowEventMap[K]) => void) =>
      window.addEventListener(type, f, { signal: listen.signal, capture: true });
    on("pointermove", (e) => {
      if (e.pointerId !== id) return;
      y = e.clientY;
      if (timer || Math.abs(y - from) < SLOP) return;
      dragged.current = true;
      timer = window.setInterval(follow, 16); // 端で止めていても、送り続ける
    });
    on("pointerup", (e) => {
      if (e.pointerId !== id) return;
      const before = timer ? place(group, e.clientY) : null;
      end();
      if (before !== null) onMove(group, before);
    });
    on("pointercancel", (e) => e.pointerId === id && end());
    on("keydown", (e) => {
      if (e.key !== "Escape" || !timer) return;
      e.preventDefault();
      e.stopPropagation();
      end();
    });
  };

  /** list に付ける。ドラッグを終えたときの click を止める */
  const onClickCapture = (e: MouseEvent) => {
    if (dragged.current && e.detail > 0) e.stopPropagation(); // キーボードで押したものは 0
  };
  const onPointerDownCapture = () => {
    dragged.current = false;
  };
  return { drag, start, bind: { ref: list, onClickCapture, onPointerDownCapture } };
}
