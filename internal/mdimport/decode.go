package mdimport

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const gbkNote = "这个文件不是 UTF-8 编码，已自动按 GBK 读取"

// DecodeText prefers strict UTF-8 and falls back to GBK for legacy Notepad files.
func DecodeText(data []byte) (text, note string) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(data) {
		return string(data), ""
	}
	if decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(data); err == nil {
		return string(decoded), gbkNote
	}
	return strings.ToValidUTF8(string(data), "\uFFFD"), "文件编码无法识别，部分文字可能是乱码"
}
