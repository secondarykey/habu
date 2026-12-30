package runs

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxOutput = 256 << 10 // 画面に出す出力の大きさ

// escapes は、色を付けるなどの、文字ではないもの。
var escapes = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[@-Z\\\\^_])")

func readTail(file string) (text string, size int64, cut bool, err error) {
	f, err := os.Open(file)
	if err != nil {
		return "", 0, false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", 0, false, err
	}
	size = fi.Size()
	from := max(0, size-maxOutput)
	b, err := io.ReadAll(io.NewSectionReader(f, from, size-from))
	if err != nil {
		return "", 0, false, err
	}
	if from > 0 { // 途中から始まる行は出さない
		if _, rest, ok := bytes.Cut(b, []byte("\n")); ok {
			b = rest
		}
	}
	return clean(b), size, from > 0, nil
}

// clean は出力を、読める文にする。文字コードは行ごとに見分ける
// (Go や Node は UTF-8、Windows のコマンドは日本語なら Shift_JIS で書き、1つの出力に混ざるため)。
func clean(b []byte) string {
	var out strings.Builder
	for line := range bytes.Lines(b) {
		line, nl := bytes.CutSuffix(line, []byte("\n"))
		s := string(line)
		if !utf8.Valid(line) {
			s = decodeOEM(line)
		}
		s = escapes.ReplaceAllString(s, "")
		s = strings.TrimRight(s, "\r")
		if i := strings.LastIndexByte(s, '\r'); i >= 0 { // 同じ行を書き直していく進み具合は、最後だけ
			s = s[i+1:]
		}
		out.WriteString(strings.ReplaceAll(s, "\x00", ""))
		if nl {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
