// Package lang は、画面に出す文を今の言語で選ぶ。
//
// 画面の決まった文は frontend/src/text.ts にある。ここは、Go で作ってそのまま画面に出す文(エラーの理由など)に使う。
// ログと habu-cli の出力は日本語のまま。
package lang

import "sync/atomic"

const (
	Japanese = "ja"
	English  = "en"
)

var english atomic.Bool // はじめは日本語

// Set はこれから作る文の言語を決める。知らない言語は英語にする。
func Set(l string) { english.Store(l != Japanese) }

// T は今の言語の文を返す。書式(%s など)は、ja と en で同じ順に並べること。
func T(ja, en string) string {
	if english.Load() {
		return en
	}
	return ja
}
