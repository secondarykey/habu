import { useEffect, useId, useState } from "react";
import { createPortal } from "react-dom";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import DocList from "./DocList";
import { LIST_ICON } from "./icons";
import { t } from "./text";
import { message, titleOf } from "./view";

type Props = {
  app: string;
  onNotice: (text: string) => void;
};

/** アプリの中の Markdown の一覧を出し、選んだものを読むだけのウィンドウで開くボタン */
export default function DocPicker({ app, onNotice }: Props) {
  const [open, setOpen] = useState(false);
  const pick = (path: string) => {
    setOpen(false);
    api.OpenDoc(app, path).catch((e) => onNotice(message(e)));
  };
  return (
    <>
      <button className="update" onClick={() => setOpen(true)} aria-haspopup="dialog" aria-label={t.findDocs} title={t.findDocs}>{LIST_ICON}</button>
      {open && createPortal(<Dialog app={app} onPick={pick} onClose={() => setOpen(false)} />, document.body)}
    </>
  );
}

function Dialog({ app, onPick, onClose }: { app: string; onPick: (path: string) => void; onClose: () => void }) {
  const title = useId();
  useEffect(() => {
    const close = (e: KeyboardEvent) => e.key === "Escape" && !e.isComposing && onClose();
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [onClose]);
  return (
    <div className="over" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="register find-docs" role="dialog" aria-modal="true" aria-labelledby={title}>
        <div className="heading">
          <h2 id={title}>{t.docsOf(titleOf(app))}</h2>
          <button className="button tiny end" onClick={onClose}>{t.close}</button>
        </div>
        <DocList app={app} focus onPick={onPick} />
      </div>
    </div>
  );
}
