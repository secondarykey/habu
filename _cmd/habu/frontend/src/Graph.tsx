import { Fragment, useLayoutEffect, useRef, useState } from "react";
import type { AppStatus, Graph as Data, Lane, MergedBranch, Node } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";
import { whereMerged } from "./view";

// 横に古い → 新しい。線は Go が並べた順(origin/main、今のブランチ、ほか)に上から置き、分かれた点と取り込んだ点を線でつなぐ。
const LANE = 58; // 線と線の間
const TOP = 34;
const STEP = 58; // 点と点の間(名前が入らなければ広げる)
const NEAR = 26; // 開いた点と点の間。たくさん出しても長くなりすぎないように詰める
const GAP = 14; // 名前と名前の間
const MORE = 10; // まとめた点を1回押すごとに、新しいほうから出す点の数

const LANES = 7; // 出す線の数の上限(Go の graphLanes と今のブランチ)
const LEGEND = 33; // 下の説明の高さ

const heightOf = (lanes: number) => TOP + (lanes - 1) * LANE + 26;

const seen = new Map<string, number>(); // 前に開いたときの高さ

/** 調べ終わる前に取っておく高さ。前に開いていればそのときの高さ、無ければ分かっていることから数える */
export function guessHeight(app: AppStatus): number {
  const last = seen.get(app.dir);
  if (last) return last;
  const g = app.git;
  const apart = !!g && (!!g.unpushed || g.ahead > 0 || g.behind > 0 || !/^(main|master)$/.test(g.branch)); // 今のブランチが origin/main から分かれていそうか
  const others = (g?.unmerged?.length ?? 0) + (g?.worktrees ?? []).filter((w) => w.looseCommits > 0).length;
  return heightOf(Math.min(LANES, 1 + (g?.upstream && apart ? 1 : 0) + others)) + LEGEND;
}

export const remember = (dir: string, height: number) => void seen.set(dir, height);

// 線の上に置くもの。まとめた点を開くと、残りの点(more)、まとめ直す点(close)、中身の点(near)に分かれる
type Dot = Node & { pill?: "more" | "rest" | "close"; id?: string; near?: boolean };
type Opened = Map<string, number>; // まとめた点(中身の一番古いコミット)→ 出している中身の数

const idOf = (n: Node) => n.inner?.[0]?.hash ?? "";
const sum = (nodes: Node[]) => nodes.reduce((n, x) => n + x.commits, 0);

// もう1回押したときに出す数。1つだけ残るなら、それも出す
const next = (n: Node, now: number) => {
  const all = n.inner?.length ?? 0;
  return all - now - MORE > 1 ? now + MORE : all;
};

// まとめた点を、開いている分だけ中身の点に分ける
function unfold(data: Data, opened: Opened): Data {
  const at: number[][] = []; // 元の番号 → 分けたあとの番号
  const lanes = (data.lanes ?? []).map((lane) => {
    const nodes: Dot[] = [];
    at.push((lane.nodes ?? []).map((n) => {
      const start = nodes.length;
      const id = idOf(n);
      const show = opened.get(id) ?? 0;
      const inner = show ? (n.inner ?? []).slice(-show) : [];
      const left = n.commits - sum(inner);
      if (!n.fold) nodes.push(n);
      else if (left) nodes.push({ ...n, commits: left, id, pill: inner.length < (n.inner?.length ?? 0) ? "more" : "rest" });
      if (inner.length) nodes.push({ ...n, commits: n.commits - left, id, pill: "close" }, ...inner.map((x) => ({ ...x, near: true })));
      return start;
    }));
    return { ...lane, nodes };
  });
  return { ...data, lanes: lanes.map((lane, i) => ({ ...lane, links: lane.links?.map((l) => ({ ...l, node: at[i][l.node], to: at[l.lane][l.to] })) ?? null })) };
}

const apart = (prev: Dot, n: Dot) => (n.near ? (prev.near ? NEAR : NEAR + 6) : n.pill === "close" && prev.id === n.id ? 46 : STEP);

type Placed = { node: Dot; lane: number; x: number; y: number; w: number; h: number; tone: string };

const textWidth = (s: string) => [...s].reduce((n, c) => n + (c.charCodeAt(0) > 0xff ? 11 : 6.4), 0);
const labelWidth = (n: Node | undefined) => (n?.refs?.length ? textWidth(n.refs.join(" ")) : 0);

// k 番目の点の色。今のブランチに入っているものは、今のブランチの push で送られる
const toneOf = (lane: Lane, k: number) => {
  if (!lane.nodes?.[k].local) return "shared";
  if (lane.kind === "head" || lane.links?.some((l) => l.into && l.node >= k)) return "push";
  return lane.kind === "worktree" ? "danger" : "branch";
};

// 点の x。つながっている点が、いつも右(新しいほう)に来るように決める
function place(lanes: Lane[]) {
  const xs = lanes.map((lane) => (lane.nodes ?? []).map((n) => Math.max(24, labelWidth(n) / 2 + 4)));
  let moved = true;
  const push = (i: number, k: number, x: number) => {
    if (xs[i][k] >= x) return;
    xs[i][k] = x;
    moved = true;
  };
  // つながりは古いほうから新しいほうへだけなので、点の数だけ繰り返せば必ず決まる
  for (let left = xs.flat().length; moved && left >= 0; left--) {
    moved = false;
    lanes.forEach((lane, i) => {
      const nodes = lane.nodes ?? [];
      let named = -1; // 手前の、名前の付いた点。間に名前の無い点があっても、名前どうしが重ならないようにする
      nodes.forEach((n, k) => {
        if (k) push(i, k, xs[i][k - 1] + apart(nodes[k - 1], n));
        if (!labelWidth(n)) return;
        if (named >= 0) push(i, k, xs[i][named] + (labelWidth(nodes[named]) + labelWidth(n)) / 2 + GAP);
        named = k;
      });
      lane.links?.forEach((l) => {
        const label = labelWidth(nodes[l.node]) / 2 + GAP;
        if (l.into) push(l.lane, l.to, xs[i][l.node] + Math.max(STEP / 2, label));
        else push(i, l.node, xs[l.lane][l.to] + (l.node ? STEP / 2 : Math.max(STEP, label)));
      });
    });
  }
  return xs;
}

function layout(data: Data) {
  const lanes = data.lanes ?? [];
  const xs = place(lanes);
  const placed: Placed[] = [];
  const lines: { d: string; tone: string }[] = [];
  let right = 0;

  lanes.forEach((lane, i) => {
    const y = TOP + i * LANE;
    (lane.nodes ?? []).forEach((node, k) => {
      const tone = toneOf(lane, k);
      const x = xs[i][k];
      if (k) lines.push({ d: `M${xs[i][k - 1]} ${y}H${x}`, tone });
      // どこからも分かれていない線は、まだ前があることを、短い線で示す
      else if (node.commit && !lane.links?.some((l) => !l.node && !l.into)) lines.push({ d: `M${Math.max(0, x - 24)} ${y}H${x}`, tone: "shared" });
      const close = (node as Dot).pill === "close";
      const w = close ? 24 : node.fold ? Math.max(38, textWidth("+" + node.commits) + 18) : node.local ? 16 : 14;
      placed.push({ node, lane: i, x, y, w, h: node.fold ? 20 : w, tone });
      right = Math.max(right, x + Math.max(labelWidth(node) / 2, w / 2) + 12);
    });
    lane.links?.forEach((l) => {
      const [x, to, top] = [xs[i][l.node], xs[l.lane][l.to], TOP + l.lane * LANE];
      const tone = toneOf(lane, l.node);
      // 線に沿って曲げると隣の点につながって見えるときは、点と点を直に結ぶ
      const next = xs[i][l.into ? l.node + 1 : l.node - 1];
      const passed = next !== undefined && (l.into ? next < to : next > to);
      if (passed) lines.push({ d: `M${to} ${top}C${to} ${(top + y) / 2} ${x} ${(top + y) / 2} ${x} ${y}`, tone });
      else {
        const side = l.into ? -14 : 14;
        lines.push({ d: `M${to} ${top}V${y < top ? y + 14 : y - 14}Q${to} ${y} ${to + side} ${y}H${x}`, tone });
      }
    });
  });
  return { placed, lines, width: right, height: heightOf(lanes.length) };
}

const NAME = 24; // 取り込み済みのブランチの名前は、これより長ければ縮める(全部の名前は title と一覧に出す)
const SAFE = "✓"; // 消してよいブランチの名前の前に付ける

const cut = (m: MergedBranch) => (m.safe ? SAFE : "") + (m.name.length > NAME ? m.name.slice(0, NAME - 1) + "…" : m.name);

// 点に付いた名前のうち、取り込み済みのブランチのものを、消してよいかが分かる形にする
function marked(data: Data, merged: MergedBranch[]) {
  const about = new Map<string, MergedBranch>(); // 出す名前 → ブランチ
  const name = (r: string, n: Node) => {
    const m = merged.find((x) => x.name === r && n.hash.startsWith(x.last.hash));
    if (!m) return r;
    about.set(cut(m), m);
    return cut(m);
  };
  const lanes = (data.lanes ?? []).map((l) => ({ ...l, nodes: (l.nodes ?? []).map((n) => ({ ...n, refs: n.refs?.map((r) => name(r, n)) ?? null })) }));
  return { view: { ...data, lanes } as Data, about };
}

type Props = { data: Data; merged: MergedBranch[]; picked: string; remote: boolean; onPick: (hash: string) => void };

export default function Graph({ data, merged, picked, remote, onPick }: Props) {
  const scroll = useRef<HTMLDivElement>(null);
  const { view, about } = marked(data, merged);
  const [opened, setOpened] = useState<Opened>(new Map());
  const { placed, lines, width, height } = layout(unfold(view, opened));
  const folded = layout(view).width;
  const open = (id: string, n: number) => setOpened((old) => new Map(old).set(id, n));
  const press = (node: Dot) => {
    if (node.pill === "close") return open(node.id!, 0);
    const whole = (data.lanes ?? []).flatMap((l) => l.nodes ?? []).find((n) => n.fold && idOf(n) === node.id);
    if (whole) open(node.id!, next(whole, opened.get(node.id!) ?? 0));
  };
  const hint = (m: MergedBranch) => `${m.name}: ${m.safe ? t.deletable + t.stop : ""}${whereMerged(m)}`;
  // 新しいほう(右の端)から見せる。まとめた点を開け閉めしたときは、押した所が動かないように、そのままにする
  useLayoutEffect(() => {
    if (scroll.current) scroll.current.scrollLeft = scroll.current.scrollWidth;
  }, [folded]);
  const lanes = data.lanes ?? [];

  return (
    <>
      <div className="graph">
        <div className="lanes" style={{ height }}>
          {lanes.map((l, i) => {
            const m = l.kind === "merged" ? merged.find((x) => x.name === l.name) : undefined;
            return (
              <div key={i} className={"mono " + (l.kind === "worktree" ? "danger" : l.kind)} style={{ top: TOP + i * LANE - 9 }} title={m ? hint(m) : l.name}>
                {m?.safe && <span className="safe">{SAFE}</span>}
                {l.name}
              </div>
            );
          })}
        </div>
        <div className="scroll" ref={scroll}>
          <div style={{ width, height }}>
            <svg width={width} height={height} aria-hidden="true">
              {lines.map((l, i) => <path key={i} d={l.d} className={l.tone} />)}
            </svg>
            {placed.map(({ node, lane, x, y, w, h, tone }, i) => (
              // 全部開くと、まとめた点と同じ所がまとめ直す点になる。key も同じにして、キーボードで続けて押せるようにする
              <div key={node.id ? `${lane} ${node.id} ${i && placed[i - 1].node.id === node.id ? 1 : 0}` : `${lane} ${node.hash || i}`}>
                {!!node.refs?.length && (
                  <span className="ref" style={{ left: x, top: y - 28 }}>
                    {node.refs.map((r, k) => {
                      const m = about.get(r);
                      return <Fragment key={r}>{k > 0 && " "}{m ? <span className={m.safe ? "safe" : ""} title={hint(m)}>{r}</span> : r}</Fragment>;
                    })}
                  </span>
                )}
                {node.fold ? (
                  <button
                    className={"node fold " + tone}
                    style={{ left: x - w / 2, top: y - h / 2, width: w, height: h }}
                    title={node.pill === "close" ? t.foldAgain(node.commits) : node.pill === "more" ? t.unfold(node.commits) : t.folded(node.commits)}
                    disabled={node.pill === "rest"}
                    onClick={() => press(node)}
                  >
                    <span>{node.pill === "close" ? "−" : "+" + node.commits}</span>
                  </button>
                ) : (
                  <button
                    className={`node ${tone}${node.hash === picked ? " on" : ""}`}
                    style={{ left: x - w / 2, top: y - h / 2, width: w, height: h }}
                    title={describe(node)}
                    aria-label={describe(node)}
                    aria-pressed={node.hash === picked}
                    onClick={() => onPick(node.hash)}
                  />
                )}
              </div>
            ))}
          </div>
        </div>
      </div>
      <div className="legend">
        <span>{t.graphHint}</span>
        {merged.some((m) => m.safe) && <span><span className="safe">{SAFE}</span> {t.deletableBranch}</span>}
        {data.more > 0 && <span>{t.moreBranches(data.more)}</span>}
        {remote && (
          <span className="end">
            <i className="node shared" />{t.onOrigin} <i className="node push" />{t.onlyHere}
          </span>
        )}
      </div>
    </>
  );
}

const describe = (n: Node) =>
  `${n.commit?.hash} ${n.commit?.subject}` + (n.commits > 1 ? t.withMerged(n.commits) : "");
