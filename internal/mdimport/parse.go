package mdimport

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

type tokenKind int

const (
	tokBlank tokenKind = iota
	tokHeading
	tokCheckbox
	tokList
	tokParagraph
	tokTable
)

type token struct {
	kind   tokenKind
	line   int
	level  int
	indent int
	mark   rune
	text   string
	raw    string
}

type document struct {
	tokens []token
	meta   map[string]string
	code   int
}

var (
	mdParser      = goldmark.New(goldmark.WithExtensions(extension.GFM))
	reFence       = regexp.MustCompile("^[ \\t]*(`{3,}|~{3,})")
	reHeading     = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	reCheckbox    = regexp.MustCompile(`^[ \t]*(?:[-*+]|[0-9]+[.)])[ \t]+\[([ xX/\-])\][ \t]+(.*)$`)
	reList        = regexp.MustCompile(`^[ \t]*(?:[-*+]|[0-9]+[.)])[ \t]+(.*)$`)
	reTable       = regexp.MustCompile(`^[ \t]*\|.*\|[ \t]*$`)
	reMeta        = regexp.MustCompile(`^\s*([\w-]+)\s*:\s*(.*)$`)
	reHeadingNote = regexp.MustCompile(`[（(][^）)]*[）)]`)
)

// plainInline uses goldmark's inline parser so emphasis, links, code spans,
// strikeouts and escapes are converted to their textual content.
func plainInline(s string) string {
	src := []byte(s)
	doc := mdParser.Parser().Parse(text.NewReader(src))
	var out bytes.Buffer
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			out.Write(v.Segment.Value(src))
			if v.SoftLineBreak() || v.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(v.Value)
		case *ast.CodeSpan:
			out.Write(v.Text(src))
			return ast.WalkSkipChildren, nil
		case *ast.AutoLink:
			out.Write(v.Label(src))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(out.String()), " ")
}

func indentOf(raw string) int {
	n := 0
	for _, ch := range raw {
		if ch == ' ' {
			n++
		} else if ch == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

func tokenize(text string) document {
	text = strings.TrimPrefix(text, "\uFEFF")
	lines := splitLines(text)
	doc := document{tokens: make([]token, 0, len(lines)), meta: map[string]string{}}
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		j := 1
		meta := map[string]string{}
		for j < len(lines) && strings.TrimSpace(lines[j]) != "---" {
			if m := reMeta.FindStringSubmatch(lines[j]); m != nil {
				key := strings.ToLower(m[1])
				val := strings.Trim(m[2], " \t\"'")
				meta[key] = val
			}
			j++
		}
		if j < len(lines) {
			doc.meta = meta
			i = j + 1
		}
	}
	inCode := false
	fenceChar := byte(0)
	fenceLen := 0
	for ; i < len(lines); i++ {
		raw := lines[i]
		ln := i + 1
		if f := reFence.FindStringSubmatch(raw); f != nil {
			doc.code++
			if inCode {
				if f[1][0] == fenceChar && len(f[1]) >= fenceLen {
					inCode = false
				}
				continue
			}
			inCode = true
			fenceChar = f[1][0]
			fenceLen = len(f[1])
			continue
		}
		if inCode {
			doc.code++
			continue
		}
		if strings.TrimSpace(raw) == "" {
			doc.tokens = append(doc.tokens, token{kind: tokBlank, line: ln})
			continue
		}
		indent := indentOf(raw)
		if m := reHeading.FindStringSubmatch(raw); m != nil {
			doc.tokens = append(doc.tokens, token{kind: tokHeading, line: ln, level: len(m[1]), text: plainInline(m[2])})
			continue
		}
		if m := reCheckbox.FindStringSubmatch(raw); m != nil {
			mark := rune(m[1][0])
			doc.tokens = append(doc.tokens, token{kind: tokCheckbox, line: ln, indent: indent, mark: mark, text: plainInline(m[2])})
			continue
		}
		if m := reList.FindStringSubmatch(raw); m != nil {
			doc.tokens = append(doc.tokens, token{kind: tokList, line: ln, indent: indent, text: plainInline(m[1]), raw: strings.TrimSpace(raw)})
			continue
		}
		if reTable.MatchString(raw) {
			doc.tokens = append(doc.tokens, token{kind: tokTable, line: ln})
			continue
		}
		doc.tokens = append(doc.tokens, token{kind: tokParagraph, line: ln, indent: indent, text: strings.TrimSpace(raw)})
	}
	return doc
}

func firstH1(doc document) string {
	for _, t := range doc.tokens {
		if t.kind == tokHeading && t.level == 1 {
			return t.text
		}
	}
	return ""
}

func atoiOr(s string, fallback int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}
