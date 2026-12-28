// Markdown を、画面に出してよい HTML にする。README にはどんな HTML も書けるので、marked の作ったものを DOMPurify に通す。
import DOMPurify, { type Config } from "dompurify";
import { Marked } from "marked";

const marked = new Marked({ gfm: true });

const IMAGES = "/repo-image"; // api.ImageRoute
const ID = "user-content-"; // DOMPurify が id と name の前に付けるもの

const CONFIG: Config = {
  // 出してよいものだけを並べる。class・style と、押すと Wails が動くもの(wml-*・data-wml-*)は、habu の画面に手を出せるので通さない
  ALLOWED_TAGS: (
    "h1 h2 h3 h4 h5 h6 p br hr div span center blockquote pre code kbd samp var a img ul ol li dl dt dd " +
    "table caption thead tbody tfoot tr th td details summary b strong i em u s del ins sub sup small mark q cite abbr dfn time ruby rt rp " +
    "figure figcaption picture input"
  ).split(" "),
  ALLOWED_ATTR: "href src alt title width height align valign id name colspan rowspan start value reversed type checked open lang dir".split(" "),
  ALLOW_DATA_ATTR: false,
  ALLOW_ARIA_ATTR: false,
  SANITIZE_NAMED_PROPS: true,
};

const ALERT = /^\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][^\S\n]*\n?/;

/** app の path にある Markdown の text を HTML にする */
export function render(text: string, app: string, path: string): string {
  const slugs = new Map<string, number>();
  const purify = DOMPurify(window);
  // ここで見るものは、まだ画面に入っていない。画像は、正しい場所に直してから初めて読み込まれる
  purify.addHook("afterSanitizeAttributes", (node) => {
    if (node instanceof HTMLImageElement) image(node, app, path);
    else if (node instanceof HTMLAnchorElement) {
      const href = node.getAttribute("href");
      if (href && !href.startsWith("#") && !node.title) node.title = decode(href);
    } else if (node instanceof HTMLInputElement) {
      if (node.type === "checkbox") node.disabled = true;
      else node.remove();
    } else if (/^H[1-6]$/.test(node.nodeName) && !node.id) {
      const slug = slugOf(node.textContent ?? "");
      const n = slugs.get(slug) ?? 0;
      slugs.set(slug, n + 1);
      node.id = ID + slug + (n ? `-${n}` : "");
    } else if (node.nodeName === "BLOCKQUOTE") alert(node);
  });
  return purify.sanitize(marked.parse(frontMatter(text), { async: false }), CONFIG);
}

/** 先頭の --- で囲んだ設定(スキルなどにある)。そのまま渡すと見出しになってしまう */
const frontMatter = (text: string) => text.replace(/^---[^\S\n]*\r?\n([\s\S]*?\n)---[^\S\n]*(?:\r?\n|$)/, "```yaml\n$1```\n");

function image(img: HTMLImageElement, app: string, path: string) {
  const src = img.getAttribute("src") ?? "";
  if (src.startsWith("//")) img.src = "https:" + src;
  else if (!external(src)) {
    const to = resolve(path, src);
    if (to) img.setAttribute("src", `${IMAGES}?app=${encodeURIComponent(app)}&path=${encodeURIComponent(to.path)}`);
    else img.removeAttribute("src");
  }
  img.setAttribute("loading", "lazy");
  img.setAttribute("referrerpolicy", "no-referrer");
}

/** GitHub の > [!NOTE] */
function alert(quote: Element) {
  const first = quote.querySelector("p")?.firstChild;
  const kind = first?.nodeValue?.match(ALERT);
  if (!first || !kind) return;
  first.nodeValue = first.nodeValue!.slice(kind[0].length);
  const title = quote.ownerDocument.createElement("strong");
  title.textContent = kind[1][0] + kind[1].slice(1).toLowerCase();
  quote.prepend(title);
}

/** GitHub と同じ、見出しへのリンクの名前 */
const slugOf = (s: string) => s.trim().toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu, "").replace(/ /g, "-");

const decode = (s: string) => {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
};

/** Web などへのリンクか。違えば、アプリの中のファイルを指している */
export const external = (href: string) => /^([a-z][a-z0-9+.-]*:|\/\/)/i.test(href);

export const isMarkdown = (path: string) => /\.(md|markdown)$/i.test(path);

/** アプリの中のファイル from に書いてある href の指すもの。path はアプリのフォルダからの相対で、フォルダの外を指していたら null */
export function resolve(from: string, href: string): { path: string; hash: string } | null {
  const [, file, hash = ""] = href.match(/^([^?#]*)(?:\?[^#]*)?(?:#(.*))?$/s) ?? [];
  if (!file) return { path: from, hash: decode(hash) };
  const parts = file.startsWith("/") ? [] : from.split("/").slice(0, -1);
  for (const p of decode(file).split(/[\\/]/)) {
    if (p === "..") {
      if (!parts.length) return null;
      parts.pop();
    } else if (p && p !== ".") parts.push(p);
  }
  return { path: parts.join("/") || ".", hash: decode(hash) };
}

/** root の中の、#hash の指す所 */
export function anchor(root: Element, hash: string): Element | undefined {
  const want = (ID + hash).toLowerCase();
  return [...root.querySelectorAll("[id], [name]")].find((e) => [e.id, e.getAttribute("name")].some((x) => x?.toLowerCase() === want));
}
