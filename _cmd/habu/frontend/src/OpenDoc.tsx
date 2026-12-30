import { App as api } from "../bindings/github.com/secondarykey/habu/api";
import { WINDOW_ICON } from "./icons";
import { t } from "./text";
import { message } from "./view";

type Props = {
  app: string;
  path: string; // アプリのフォルダからの相対
  onNotice: (text: string) => void;
};

/** アプリの中の Markdown を、読むだけのウィンドウで開くボタン。何を開くかが分かるように、名前の横に置く */
export default function OpenDoc({ app, path, onNotice }: Props) {
  return <button className="update" onClick={() => api.OpenDoc(app, path).catch((e) => onNotice(message(e)))} aria-label={t.openDoc(path)} title={t.openDoc(path)}>{WINDOW_ICON}</button>;
}
