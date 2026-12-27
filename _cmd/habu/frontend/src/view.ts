// status.Report を画面に出す形に直す。分け方(group)は Go 側で決まっていて、ここでは決めない。
import { Dialogs } from "@wailsio/runtime";
import type { AppStatus, TodoLine } from "../bindings/github.com/secondarykey/habu/status";

export type Tone = "plain" | "dirty" | "branch" | "danger";
export type Remain = { kind: string; tone: Tone; text: string };

const MAX_TODOS = 2;
const MAX_FILES = 3;

export const doingTodos = (a: AppStatus): TodoLine[] => (a.todos ?? []).flatMap((t) => (t.items ?? []).filter((i) => i.doing));

export const unpushed = (a: AppStatus) => a.git?.unpushed ?? 0;
/** 今のブランチの origin 側にあって、手元に無いコミットの数 */
export const behind = (a: AppStatus) => a.git?.behind ?? 0;
export const changes = (a: AppStatus) => a.git?.changes ?? [];
export const unmerged = (a: AppStatus) => a.git?.unmerged ?? [];
export const worktrees = (a: AppStatus) => a.git?.worktrees ?? [];

export const todoCount = (a: AppStatus) => (a.todos ?? []).reduce((n, t) => n + (t.items?.length ?? 0), 0);
export const versions = (a: AppStatus) => a.setup?.versions ?? [];

/** .github にあるもの */
export const workflows = (a: AppStatus) => {
  const s = a.setup;
  return [...(s?.workflows ?? []), s?.variables && "variables", s?.others && `ほか ${s.others}`].filter(Boolean).join("、");
};

export const AGENTS_WARN = 24 * 1024; // ルートの AGENTS.md がこれを超えたら縮めたい
export const AGENTS_MAX = 32 * 1024; // Codex が AGENTS.md を読む上限(project_doc_max_bytes の既定)。超えた分は読まれない
export const kb = (n: number) => `${(n / 1024).toFixed(1).replace(".0", "")}KB`;

/** グループを除いた名前(Apps/shop → shop) */
export const shortName = (a: AppStatus) => (a.name.startsWith(a.category + "/") ? a.name.slice(a.category.length + 1) : a.name);

export const baseName = (path: string) => path.split(/[\\/]/).filter(Boolean).pop() ?? path;

/** 手が途中のアプリに、何が残っているか */
export function remains(a: AppStatus): Remain[] {
  const out: Remain[] = [];
  const todos = doingTodos(a);
  // 1件だけの「ほか 1 件」にするくらいなら、そのまま出す
  const shown = todos.length > MAX_TODOS + 1 ? MAX_TODOS : todos.length;
  for (const t of todos.slice(0, shown)) out.push({ kind: "作業中", tone: "plain", text: t.text });
  if (todos.length > shown) out.push({ kind: "作業中", tone: "plain", text: `ほか ${todos.length - shown} 件` });

  const files = changes(a);
  if (files.length) {
    const names = files.slice(0, MAX_FILES).map((c) => c.path + (c.status === "??" ? "(新しい)" : ""));
    const rest = files.length - names.length;
    out.push({ kind: "未コミット", tone: "dirty", text: names.join("、") + (rest ? ` ほか ${rest} 件` : "") });
  }
  for (const b of unmerged(a)) {
    out.push({ kind: "取り込み前", tone: "branch", text: `${b.name} に ${b.commits} コミット` });
  }
  for (const w of worktrees(a)) {
    const name = baseName(w.path);
    if (w.looseCommits) out.push({ kind: "worktree", tone: "danger", text: `${name} に、どのブランチにも無い ${w.looseCommits} コミット(消すと失われる)` });
    if (w.changes) out.push({ kind: "worktree", tone: "dirty", text: `${name} に未コミット ${w.changes} 件` });
  }
  return out;
}

const pad = (n: number) => String(n).padStart(2, "0");
const day = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

/** 今日 07:37 / 昨日 21:05 / 12/20 / 2025/07 */
export function when(iso: string | null | undefined, now = new Date()): string {
  if (!iso) return "";
  const d = new Date(iso);
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const days = Math.round((day(now) - day(d)) / 86400000);
  if (days === 0) return `今日 ${time}`;
  if (days === 1) return `昨日 ${time}`;
  if (d.getFullYear() === now.getFullYear()) return `${d.getMonth() + 1}/${pad(d.getDate())}`;
  return `${d.getFullYear()}/${pad(d.getMonth() + 1)}`;
}

/** 12/26 10:55 */
export function stamp(iso: string): string {
  const d = new Date(iso);
  return `${d.getMonth() + 1}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

const STATUS: Record<string, string> = { "??": "新しい", A: "追加", M: "変更", D: "削除", R: "名前", C: "写し", U: "衝突", T: "種類" };

/** git status --porcelain の2文字を言葉にする */
export function changeLabel(status: string): string {
  if (status === "??") return STATUS["??"];
  if (status.includes("U") || status === "AA" || status === "DD") return STATUS.U;
  return STATUS[status.trim()[0]] ?? status;
}

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** フォルダを選ぶ。取り消したら空 */
export async function chooseFolder(title: string): Promise<string> {
  try {
    return await Dialogs.OpenFile({ CanChooseDirectories: true, CanChooseFiles: false, Title: title });
  } catch {
    return ""; // Windows では、取り消すとエラーになる
  }
}
