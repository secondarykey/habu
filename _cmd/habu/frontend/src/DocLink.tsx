import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { t } from "./text";
import { message } from "./view";

type Props = {
  app: string;
  path: string; // アプリのフォルダからの相対
  text?: string; // 無ければ path
  onNotice: (text: string) => void;
};

/** アプリの中の Markdown を、読むだけのウィンドウで開くリンク */
export default function DocLink({ app, path, text = path, onNotice }: Props) {
  return <button className="link doc-link" onClick={() => api.OpenDoc(app, path).catch((e) => onNotice(message(e)))} title={t.openWindow}>{text}</button>;
}
