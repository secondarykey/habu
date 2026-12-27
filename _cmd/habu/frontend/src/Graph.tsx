import { useLayoutEffect, useRef } from "react";
import type { Graph as Data, Lane, Node } from "../bindings/github.com/secondarykey/habu/status";

// 横に古い → 新しい。一番上が今のブランチで、分かれているブランチは、分かれた点から下に出す。
const LANE = 58; // 線と線の間
const TOP = 34;
const STEP = 58; // 点と点の間(名前が入らなければ広げる)
const GAP = 14; // 名前と名前の間

type Placed = { node: Node; x: number; y: number; w: number; h: number; tone: string };

const textWidth = (s: string) => [...s].reduce((n, c) => n + (c.charCodeAt(0) > 0xff ? 11 : 6.4), 0);
const labelOf = (n: Node) => [n.refs?.join(" "), n.merged?.length && `${n.merged.join(" ")} を取り込み`].filter(Boolean).join("・");
const labelWidth = (n: Node | undefined) => (n ? textWidth(labelOf(n)) : 0);

const toneOf = (lane: Lane, n: Node) => (!n.local ? "shared" : lane.kind === "head" ? "push" : lane.kind === "worktree" ? "danger" : "branch");

function layout(data: Data) {
  const lanes = data.lanes ?? [];
  const placed: Placed[] = [];
  const lines: { d: string; tone: string }[] = [];
  const main: number[] = []; // 一番上の線の点の x
  let right = 0;
  lanes.forEach((lane, i) => {
    const y = TOP + i * LANE;
    const nodes = lane.nodes ?? [];
    const from = lane.from >= 0 ? main[lane.from] : undefined;
    let x = 0;
    nodes.forEach((node, k) => {
      const half = labelWidth(node) / 2;
      const prev = labelWidth(nodes[k - 1]) / 2;
      const tone = toneOf(lane, node);
      const before = x;
      if (k) {
        x += Math.max(STEP, prev && half ? prev + half + GAP : STEP);
        lines.push({ d: `M${before} ${y}H${x}`, tone });
      } else if (from !== undefined) {
        x = from + Math.max(STEP, half + GAP);
        lines.push({ d: `M${from} ${TOP}V${y - 14}Q${from} ${y} ${from + 14} ${y}H${x}`, tone });
      } else {
        x = Math.max(24, half + 4);
        // まだ前があることを、短い線で示す
        if (node.commit && i === 0) lines.push({ d: `M${Math.max(0, x - 24)} ${y}H${x}`, tone: "shared" });
      }
      const w = node.fold ? Math.max(38, textWidth("+" + node.commits) + 18) : node.local ? 16 : 14;
      placed.push({ node, x, y, w, h: node.fold ? 20 : w, tone });
      if (i === 0) main.push(x);
      right = Math.max(right, x + Math.max(half, w / 2) + 12);
    });
  });
  return { placed, lines, width: right, height: TOP + (lanes.length - 1) * LANE + 26 };
}

type Props = { data: Data; picked: string; remote: boolean; onPick: (hash: string) => void };

export default function Graph({ data, picked, remote, onPick }: Props) {
  const scroll = useRef<HTMLDivElement>(null);
  const { placed, lines, width, height } = layout(data);
  // 新しいほう(右の端)から見せる
  useLayoutEffect(() => {
    if (scroll.current) scroll.current.scrollLeft = scroll.current.scrollWidth;
  }, [width]);
  const lanes = data.lanes ?? [];

  return (
    <>
      <div className="graph">
        <div className="lanes" style={{ height }}>
          {lanes.map((l, i) => (
            <div key={i} className={"mono " + (l.kind === "worktree" ? "danger" : l.kind)} style={{ top: TOP + i * LANE - 9 }} title={l.name}>
              {l.name}
            </div>
          ))}
        </div>
        <div className="scroll" ref={scroll}>
          <div style={{ width, height }}>
            <svg width={width} height={height} aria-hidden="true">
              {lines.map((l, i) => <path key={i} d={l.d} className={l.tone} />)}
            </svg>
            {placed.map(({ node, x, y, w, h, tone }, i) => (
              <div key={i}>
                {labelOf(node) && <span className="ref" style={{ left: x, top: y - 28 }}>{labelOf(node)}</span>}
                {node.fold ? (
                  <span className={"node fold " + tone} style={{ left: x - w / 2, top: y - h / 2, width: w, height: h }} title={`${node.commits} コミットをまとめています`}>
                    +{node.commits}
                  </span>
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
        <span>点を押すと、そのコミットの中身を出します</span>
        {data.more > 0 && <span>ほかに {data.more} 本のブランチ</span>}
        {remote && (
          <span className="end">
            <i className="node shared" />origin にある <i className="node push" />この PC だけ
          </span>
        )}
      </div>
    </>
  );
}

const describe = (n: Node) =>
  `${n.commit?.hash} ${n.commit?.subject}` + (n.commits > 1 ? `(取り込んだものを含めて ${n.commits} コミット)` : "");
