import { useEffect, useLayoutEffect, useImperativeHandle, useMemo, useRef, useState, type MouseEvent, type Ref } from "react";
import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import type { Doc as File } from "../bindings/github.com/secondarykey/habu/status";
import { anchor, external, isMarkdown, render, resolve } from "./markdown";
import { t } from "./text";
import { message } from "./view";

export type Reader = {
  open: (path: string) => void; // 今のものの代わりに出す。「戻る」で前のものに戻れる
};

type Props = {
  ref?: Ref<Reader>;
  app: string;
  path: string; // はじめに出す Markdown。アプリのフォルダからの相対
  version: number; // 変わったら読み直す
  onNotice: (text: string) => void;
  onPath: (path: string) => void; // 出しているものが変わった。閉じたときは、はじめに出すものを渡す
};

type Page = {
  file: File;
  to?: string | number; // 出したあとに移る所。見出しの名前(空なら先頭)か、前に見ていた位置。読み直しただけなら無い
};

/** Markdown を読む画面。中のほかの Markdown へのリンクは、同じ所に出す */
export default function Doc({ ref, app, path, version, onNotice, onPath }: Props) {
  const [page, setPage] = useState<Page | null>(null);
  const [back, setBack] = useState<{ path: string; top: number }[]>([]); // 前に見ていたもの
  const [error, setError] = useState("");
  const root = useRef<HTMLDivElement>(null);
  const turn = useRef(0); // 後から頼んだものだけを使う
  const now = page?.file.path ?? path;
  const scroller = () => root.current?.closest("main");

  const read = async (next: string, to?: string | number) => {
    const mine = ++turn.current;
    const file = await api.Doc(app, next);
    if (!file || mine !== turn.current) return false;
    setPage({ file, to });
    setError("");
    return true;
  };
  useEffect(() => {
    read(now).catch((e) => setError(message(e)));
    return () => {
      turn.current++;
    };
    // now は、読んだ結果で変わるので見ない
  }, [app, version]);

  useEffect(() => {
    onPath(now);
    return () => onPath(path);
  }, [now, path, onPath]);

  const html = useMemo(() => page && { __html: render(page.file.text, app, page.file.path) }, [app, page?.file.text, page?.file.path]);

  const jump = (hash: string) => {
    if (root.current) (anchor(root.current, hash) ?? root.current).scrollIntoView();
  };
  useLayoutEffect(() => {
    if (typeof page?.to === "number") scroller()?.scrollTo(0, page.to);
    else if (page?.to !== undefined) jump(page.to);
  }, [page]);

  const move = async (next: string, hash: string) => {
    const top = scroller()?.scrollTop ?? 0;
    if (await read(next, hash)) setBack((b) => [...b, { path: now, top }]);
  };
  const follow = (href: string) => {
    if (external(href)) return api.OpenURL(href.startsWith("//") ? "https:" + href : href);
    const to = resolve(now, href);
    if (!to) throw new Error(t.outside(href));
    if (to.path === now) return jump(to.hash);
    if (!isMarkdown(to.path)) return api.OpenFile(app, to.path);
    return move(to.path, to.hash);
  };
  useImperativeHandle(ref, () => ({
    open: (next) => {
      if (next === now && !error) jump("");
      else move(next, "").catch((e) => onNotice(message(e)));
    },
  }));
  const click = async (e: MouseEvent) => {
    const a = (e.target as Element).closest("a");
    if (!a) return;
    e.preventDefault(); // 画面そのものが、リンクの先に変わってしまう
    const href = a.getAttribute("href");
    if (!href || e.type !== "click") return;
    try {
      await follow(href);
    } catch (e) {
      onNotice(message(e));
    }
  };
  const goBack = () => {
    const last = back[back.length - 1];
    read(last.path, last.top)
      .then((ok) => ok && setBack((b) => b.slice(0, -1)))
      .catch((e) => onNotice(message(e)));
  };

  return (
    <div className="doc" ref={root}>
      {back.length > 0 && (
        <div className="where">
          <button className="button tiny" onClick={goBack}>{t.back}</button>
          <span className="mono wrap">{now}</span>
        </div>
      )}
      {error && <p className="danger">{error}</p>}
      {/* リンクや画像を持って画面に落とすと、画面がそれに変わってしまうので、持てないようにする */}
      {html && <div className="markdown" onClick={click} onAuxClick={click} onDragStart={(e) => e.target instanceof Element && e.preventDefault()} dangerouslySetInnerHTML={html} />}
    </div>
  );
}
