import type { ReactNode } from "react";
import { Window } from "@wailsio/runtime";
import { t } from "./text";

/** 枠の無いウィンドウの、上の帯。children は左に出す */
export default function Titlebar({ children }: { children: ReactNode }) {
  return (
    <header className="titlebar" onDoubleClick={() => Window.ToggleMaximise()}>
      {children}
      <div className="controls" onDoubleClick={(e) => e.stopPropagation()}>
        <button aria-label={t.minimise} onClick={() => Window.Minimise()}>
          <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 6h10" /></svg>
        </button>
        <button aria-label={t.maximise} onClick={() => Window.ToggleMaximise()}>
          <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1.5 1.5h9v9h-9z" /></svg>
        </button>
        <button aria-label={t.close} className="close" onClick={() => Window.Close()}>
          <svg width="12" height="12" viewBox="0 0 12 12"><path d="M1 1l10 10M11 1L1 11" /></svg>
        </button>
      </div>
    </header>
  );
}
