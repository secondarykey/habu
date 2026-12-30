import { State } from "../bindings/github.com/secondarykey/habu/runs";

const SHAPE: Partial<Record<State, string>> = {
  [State.OK]: "M2.5 7.5L5.5 10.5L11.5 3.5",
  [State.Failed]: "M3 3L11 11M11 3L3 11",
  [State.Lost]: "M3 3L11 11M11 3L3 11",
  [State.Stopped]: "M3.5 3.5H10.5V10.5H3.5Z",
};

/** コマンドが今どうなっているかの印 */
export default function RunMark({ state }: { state: State }) {
  if (state === State.Running) return <i className="spinner small" />;
  return <svg className={"run-mark " + state} width="14" height="14" viewBox="0 0 14 14" aria-hidden="true"><path d={SHAPE[state]} /></svg>;
}
