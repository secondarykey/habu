import { useLayoutEffect, useRef } from "react";
import type { Graph as Data, Lane, Node } from "../bindings/github.com/secondarykey/habu/status";

// 横に古い → 新しい。一番上が今のブランチで、ほかの線は、分かれた点から下に出す。取り込んだものは、マージの点へ戻す。
const LANE = 58; // 線と線の間
const TOP = 34;
const STEP = 58; // 点と点の間(名前が入らなければ広げる)
const GAP = 14; // 名前と名前の間

type Placed = { node: Node; x: number; y: number; w: number; h: number; tone: string };

const last = <T,>(l: T[]): T | undefined => l[l.length - 1];
const textWidth = (s: string) => [...s].reduce((n, c) => n + (c.charCodeAt(0) > 0xff ? 11 : 6.4), 0);
const labelWidth = (n: Node | undefined) => (n?.refs?.length ? textWidth(n.refs.join(" ")) : 0);
const step = (a: Node, b: Node) => {
  const [p, q] = [labelWidth(a) / 2, labelWidth(b) / 2];
  return Math.max(STEP, p && q ? p + q + GAP : STEP);
};

const toneOf = (lane: Lane, n: Node) =>
  !n.local ? "shared" : lane.kind === "head" || lane.into >= 0 ? "push" : lane.kind === "worktree" ? "danger" : "branch";

function layout(data: Data) {
  const lanes = data.lanes ?? [];
  const placed: Placed[] = [];
  const lines: { d: string; tone: string }[] = [];
  let right = 0;

  // ほかの線の点の、分かれた所から測った位置。取り込んだマージの点は、その線が収まる所まで右に置く
  const offsets = lanes.map((lane) => {
    const nodes = lane.nodes ?? [];
    let x = 0;
    return nodes.map((n, k) => (x += k ? step(nodes[k - 1], n) : Math.max(STEP, labelWidth(n) / 2 + GAP)));
  });
  const main: number[] = []; // 一番上の線の点の x
  (lanes[0]?.nodes ?? []).forEach((n, k, nodes) => {
    let x = k ? main[k - 1] + step(nodes[k - 1], n) : Math.max(24, labelWidth(n) / 2 + 4);
    lanes.forEach((lane, i) => {
      if (!i || lane.into !== k) return;
      const tail = labelWidth(last(lane.nodes ?? [])) / 2;
      x = Math.max(x, (main[lane.from] ?? 0) + last(offsets[i])! + Math.max(STEP / 2, tail + GAP));
    });
    main.push(x);
  });

  lanes.forEach((lane, i) => {
    const y = TOP + i * LANE;
    const from = i ? main[lane.from] : undefined;
    let x = 0;
    (lane.nodes ?? []).forEach((node, k) => {
      const tone = toneOf(lane, node);
      const before = x;
      x = i ? (from ?? 0) + offsets[i][k] : main[k];
      if (k) lines.push({ d: `M${before} ${y}H${x}`, tone });
      else if (from !== undefined) lines.push({ d: `M${from} ${TOP}V${y - 14}Q${from} ${y} ${from + 14} ${y}H${x}`, tone });
      // まだ前があることを、短い線で示す
      else if (node.commit && !i) lines.push({ d: `M${Math.max(0, x - 24)} ${y}H${x}`, tone: "shared" });
      const w = node.fold ? Math.max(38, textWidth("+" + node.commits) + 18) : node.local ? 16 : 14;
      placed.push({ node, x, y, w, h: node.fold ? 20 : w, tone });
      right = Math.max(right, x + Math.max(labelWidth(node) / 2, w / 2) + 12);
    });
    const into = main[lane.into];
    if (i && into !== undefined) lines.push({ d: `M${x} ${y}H${into - 14}Q${into} ${y} ${into} ${y - 14}V${TOP}`, tone: last(placed)!.tone });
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
                {!!node.refs?.length && <span className="ref" style={{ left: x, top: y - 28 }}>{node.refs.join(" ")}</span>}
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
