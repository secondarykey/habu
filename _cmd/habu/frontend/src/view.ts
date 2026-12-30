// status.Report を画面に出す形に直す。分け方(group)は Go 側で決まっていて、ここでは決めない。
import { State as RunState, type Run } from "../bindings/github.com/secondarykey/habu/runs";
import { Dialogs } from "@wailsio/runtime";
import type { Opener } from "../bindings/github.com/secondarykey/habu/api";
import type { AppStatus, File, MainBranch, MergedBranch, Todo, TodoLine } from "../bindings/github.com/secondarykey/habu/status";
import { t } from "./text";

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
export const merged = (a: AppStatus) => a.git?.merged ?? [];
export const worktrees = (a: AppStatus) => a.git?.worktrees ?? [];

/** 最後に動いたものから並べる */
export const newest = (a: AppStatus, b: AppStatus) => Date.parse(b.lastActivity ?? "0") - Date.parse(a.lastActivity ?? "0");

export const todoCount = (a: AppStatus) => (a.todos ?? []).reduce((n, t) => n + (t.items?.length ?? 0), 0);
export const versions = (a: AppStatus) => a.setup?.versions ?? [];

/** .github にあるもの */
export const workflows = (a: AppStatus) => {
  const s = a.setup;
  return t.list([...(s?.workflows ?? []), s?.variables && "variables", s?.others && t.others(s.others)].filter((x) => !!x).map(String));
};

export const AGENTS_WARN = 24 * 1024; // ルートの AGENTS.md がこれを超えたら縮めたい
export const AGENTS_MAX = 32 * 1024; // Codex が AGENTS.md を読む上限(project_doc_max_bytes の既定)。超えた分は読まれない
export const kb = (n: number) => `${(n / 1024).toFixed(1).replace(".0", "")}KB`;

/** グループを除いた名前(Apps/shop → shop) */
export const shortName = (a: AppStatus) => (a.name.startsWith(a.category + "/") ? a.name.slice(a.category.length + 1) : a.name);

/** 画面に出す名前(Apps/shop → shop :Apps)。/ でつなぐと、フォルダの場所に見える */
export const titleOf = (name: string) => {
  const [group, short] = name.split("/"); // どちらにも / は使えない
  return `${short} :${group}`;
};

/** アプリの中のフォルダにある TODO.md なら、その場所(server/)。すぐ下なら空 */
export const folderOf = (a: AppStatus, todo: Todo) => (todo.label === a.name ? "" : todo.label.slice(a.name.length + 1) + "/");

/** TODO.md の、アプリのフォルダからの相対 */
export const todoPath = (a: AppStatus, todo: Todo) => folderOf(a, todo) + baseName(todo.file);

/** コミットしていない変更が TODO.md にあるか。git status のパスも、アプリのフォルダからの相対 */
export const uncommittedTodo = (a: AppStatus, todo: Todo) => {
  const path = todoPath(a, todo).toLowerCase();
  return changes(a).some((c) => c.path.toLowerCase() === path);
};

export const baseName = (path: string) => path.split(/[\\/]/).filter(Boolean).pop() ?? path;

/** 今のブランチのほかの手元のブランチを、worktree で使っているもの(その worktree と一緒に出す)と、残りに分ける */
export function splitBranches(a: AppStatus) {
  const used = new Set(worktrees(a).map((w) => w.branch));
  const free = <T extends { name: string }>(bs: T[]) => bs.filter((b) => !used.has(b.name));
  return { branches: free(unmerged(a)), done: free(merged(a)) };
}

const usedBy = (b: { worktree: string; worktreeMissing: boolean }) => (b.worktreeMissing ? t.usedByGone : t.usedBy)(b.worktree);

/** 手元の main を、画面から進められない理由 */
export const mainKept = (m: MainBranch) => (m.ahead ? t.mainAhead(m.upstream, m.ahead) : m.current ? t.mainCurrent : usedBy(m));

/** 取り込み済みのブランチがどこに入っているかと、すぐには消せない理由 */
export const whereMerged = (m: MergedBranch) =>
  t.list(
    [
      m.merges ? t.mergesOnly(m.in, m.merges) : m.commits ? t.copiedIn(m.in) : m.same ? t.sameAs(m.in) : t.isIn(m.in),
      m.notIn && t.notYetIn(m.notIn),
      m.worktree && usedBy(m),
      m.refused && t.refused(m.commits ? "" : m.refused),
    ].filter((x) => !!x).map(String),
  );

/** 作業途中のアプリに、何が残っているか */
export function remains(a: AppStatus): Remain[] {
  const out: Remain[] = [];
  const todos = doingTodos(a);
  // 1件だけの「ほか 1 件」にするくらいなら、そのまま出す
  const shown = todos.length > MAX_TODOS + 1 ? MAX_TODOS : todos.length;
  for (const todo of todos.slice(0, shown)) out.push({ kind: t.inProgress, tone: "plain", text: todo.text });
  if (todos.length > shown) out.push({ kind: t.inProgress, tone: "plain", text: t.more(todos.length - shown) });

  const files = changes(a);
  if (files.length) {
    const names = files.slice(0, MAX_FILES).map((c) => (c.status === "??" ? t.newFile(c.path) : c.path));
    out.push({ kind: t.uncommitted, tone: "dirty", text: t.files(names, files.length - names.length) });
  }
  for (const b of unmerged(a)) {
    out.push({ kind: t.unmerged, tone: "branch", text: t.unmergedIn(b.name, b.commits) });
  }
  for (const w of worktrees(a)) {
    const name = baseName(w.path);
    if (w.looseCommits) out.push({ kind: "worktree", tone: "danger", text: t.looseIn(name, w.looseCommits) });
    if (w.changes) out.push({ kind: "worktree", tone: "dirty", text: t.changesIn(name, w.changes) });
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
  if (days === 0) return t.today(time);
  if (days === 1) return t.yesterday(time);
  if (d.getFullYear() === now.getFullYear()) return t.day(d);
  return t.month(d);
}

/** 成功 / 失敗(終了コード 1) */
export const runText = (r: Run) => t.runState[r.state] + (r.state === RunState.Failed ? ` (${t.exitCode(r.code)})` : "");

/** 動いていた時間 */
export function took(r: Run): string {
  const s = Math.max(0, Math.round((Date.parse(r.end ?? r.start) - Date.parse(r.start)) / 1000));
  return s < 60 ? t.seconds(s) : t.minutes(Math.floor(s / 60), s % 60);
}

/** 12/26 10:55 */
export function stamp(iso: string): string {
  const d = new Date(iso);
  return `${t.day(d)} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** git status --porcelain の2文字を言葉にする */
export function changeLabel(status: string): string {
  if (status === "??") return t.change["??"];
  if (status.includes("U") || status === "AA" || status === "DD") return t.change.U;
  return t.change[status.trim()[0]] ?? status;
}

/** 変更したファイルの数と、足した行・消した行の数 */
export function total(files: File[]): string {
  const known = files.filter((f) => f.status !== "??");
  const added = files.length - known.length; // Git にまだ入れていないので、行数は分からない
  const sum = (k: "add" | "del") => known.reduce((n, f) => n + f[k], 0);
  const parts: string[] = [];
  if (known.length) parts.push(t.filesN(known.length, sum("add"), sum("del")));
  if (added) parts.push(t.newN(added));
  return t.list(parts);
}

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

let choosing = false;

/** 選ぶ画面を出す。取り消したら空。出る前に続けて押しても、2つ目は開かない */
async function choose(options: Dialogs.OpenFileDialogOptions & { AllowsMultipleSelection?: false }): Promise<string> {
  if (choosing) return "";
  choosing = true;
  try {
    return await Dialogs.OpenFile(options);
  } catch {
    return ""; // Windows では、取り消すとエラーになる
  } finally {
    choosing = false;
  }
}

/** フォルダを選ぶ。取り消したら空 */
export const chooseFolder = (title: string) => choose({ CanChooseDirectories: true, CanChooseFiles: false, Title: title });

/** プログラムを選ぶ。取り消したら空 */
export const chooseProgram = (title: string) =>
  choose({ CanChooseFiles: true, Title: title, Filters: [{ DisplayName: t.programs, Pattern: "*.exe;*.cmd;*.bat;*.lnk" }] });

/** 「開く」ボタンの名前。はじめからあるものは、ここで決める */
export const openerName = (o: Opener, terminal: string) =>
  ({ claude: "Claude Code", code: "VS Code", folder: t.folder, terminal: terminal || t.terminal })[o.id] ?? o.name;
