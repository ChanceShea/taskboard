package mdimport

import (
	"strings"

	"taskboard/internal/model"
)

const (
	ModeGroup  = "group"
	ModeParent = "parent"
)

type headingInfo struct {
	id          string
	level       int
	text        string
	status      model.Status
	parentGroup string
	line        int
	title       bool
}

type subtaskCandidate struct {
	title string
	done  bool
	doing bool
	line  int
}

type rawItem struct {
	title     string
	status    model.Status
	group     string
	desc      []string
	subtasks  []subtaskCandidate
	line      int
	direct    *headingInfo
	flattened bool
	isParent  bool
}

type builtItem struct {
	title     string
	status    model.Status
	group     string
	desc      []string
	subtasks  []subtaskCandidate
	line      int
	duplicate bool
	include   bool
	isParent  bool
	flattened bool
}

type stackEntry struct {
	indent int
	root   *rawItem
}

func headingStatus(text string) model.Status {
	text = reHeadingNote.ReplaceAllString(text, "")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch r {
		case '：', ':', ' ', '\t':
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	switch s {
	case "待办", "待处理", "未开始", "todo", "backlog":
		return model.StatusTodo
	case "进行中", "处理中", "正在处理", "doing", "inprogress", "wip":
		return model.StatusDoing
	case "已完成", "完成", "已处理", "done", "finished":
		return model.StatusDone
	}
	return ""
}

func buildFromDoc(doc document, mode string) (items []builtItem, unrec []model.Unrecognized, prose, hint, subCount int) {
	rawItems := make([]*rawItem, 0)
	unrec = make([]model.Unrecognized, 0)
	headings := make([]*headingInfo, 0)
	stack := make([]stackEntry, 0)
	titleUsed := false
	tableStart, tableCount := 0, 0
	flushTable := func() {
		if tableCount > 0 {
			unrec = append(unrec, model.Unrecognized{Line: tableStart, EndLine: tableStart + tableCount - 1,
				Text: "表格（" + itoa(tableCount) + " 行）", Reason: "表格写法暂不支持"})
			tableCount = 0
		}
	}
	ctx := func() (status model.Status, group string) {
		for i := len(headings) - 1; i >= 0; i-- {
			h := headings[i]
			if h.title {
				continue
			}
			if h.status != "" {
				if status == "" {
					status = h.status
				}
				continue
			}
			if group == "" {
				group = h.text
			}
		}
		return
	}
	for _, k := range doc.tokens {
		if k.kind != tokTable {
			flushTable()
		}
		if k.kind == tokBlank {
			continue
		}
		if k.kind == tokHeading {
			stack = stack[:0]
			if k.level == 1 && !titleUsed && len(rawItems) == 0 && len(headings) == 0 {
				titleUsed = true
				headings = append(headings, &headingInfo{id: "h" + itoa(k.line), level: 1, text: k.text, title: true, line: k.line})
				continue
			}
			for len(headings) > 0 && headings[len(headings)-1].level >= k.level {
				headings = headings[:len(headings)-1]
			}
			_, parentGroup := ctx()
			headings = append(headings, &headingInfo{id: "h" + itoa(k.line), level: k.level, text: k.text,
				status: headingStatus(k.text), parentGroup: parentGroup, line: k.line})
			continue
		}
		if k.kind == tokCheckbox {
			for len(stack) > 0 && stack[len(stack)-1].indent >= k.indent {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				if k.mark == '-' {
					unrec = append(unrec, model.Unrecognized{Line: k.line, Text: k.text, Reason: "已取消（[-]）的任务不导入"})
					stack = append(stack, stackEntry{indent: k.indent, root: nil})
					continue
				}
				if k.text == "" {
					continue
				}
				status, group := ctx()
				if status == "" {
					switch k.mark {
					case '/':
						status = model.StatusDoing
					case ' ', 'x', 'X':
						if k.mark == ' ' {
							status = model.StatusTodo
						} else {
							status = model.StatusDone
						}
					default:
						status = model.StatusDone
					}
				}
				node := &rawItem{title: k.text, status: status, group: group, line: k.line}
				if len(headings) > 0 {
					top := headings[len(headings)-1]
					if !top.title && top.status == "" {
						node.direct = top
					}
				}
				rawItems = append(rawItems, node)
				stack = append(stack, stackEntry{indent: k.indent, root: node})
			} else {
				root := stack[0].root
				if root != nil && k.mark != '-' && k.text != "" {
					if len(stack) >= 2 {
						root.flattened = true
					}
					root.subtasks = append(root.subtasks, subtaskCandidate{title: k.text, done: k.mark == 'x' || k.mark == 'X', doing: k.mark == '/', line: k.line})
				}
				stack = append(stack, stackEntry{indent: k.indent, root: root})
			}
			continue
		}
		if k.kind == tokList || k.kind == tokParagraph {
			if len(stack) > 0 && k.indent > stack[0].indent {
				if root := stack[0].root; root != nil {
					if k.kind == tokList {
						root.desc = append(root.desc, k.raw)
					} else {
						root.desc = append(root.desc, k.text)
					}
				}
				continue
			}
			stack = stack[:0]
			if k.kind == tokList {
				unrec = append(unrec, model.Unrecognized{Line: k.line, Text: k.text, Reason: "普通列表项，没有勾选框"})
			} else {
				prose++
			}
			continue
		}
		if k.kind == tokTable {
			stack = stack[:0]
			if tableCount == 0 {
				tableStart = k.line
			}
			tableCount++
		}
	}
	flushTable()

	if mode == ModeGroup {
		counts := map[*headingInfo]int{}
		for _, it := range rawItems {
			if it.direct != nil {
				counts[it.direct]++
			}
		}
		for _, n := range counts {
			if n >= 2 {
				hint++
			}
		}
		if hint < 3 {
			hint = 0
		}
		items = make([]builtItem, 0, len(rawItems))
		for _, r := range rawItems {
			items = append(items, builtItem{title: r.title, status: r.status, group: r.group, desc: r.desc, subtasks: r.subtasks, line: r.line, flattened: r.flattened})
		}
	} else {
		byHeading := map[*headingInfo]*rawItem{}
		items = make([]builtItem, 0)
		for _, it := range rawItems {
			if it.direct == nil {
				items = append(items, builtItem{title: it.title, status: it.status, group: it.group, desc: it.desc, subtasks: it.subtasks, line: it.line, flattened: it.flattened})
				continue
			}
			p, ok := byHeading[it.direct]
			if !ok {
				p = &rawItem{title: it.direct.text, group: it.direct.parentGroup, line: it.direct.line, isParent: true}
				byHeading[it.direct] = p
				items = append(items, builtItem{title: p.title, group: p.group, line: p.line, isParent: true})
			}
			// Since items hold values, find the matching built parent by line/title.
			for i := len(items) - 1; i >= 0; i-- {
				if items[i].isParent && items[i].line == p.line && items[i].title == p.title {
					items[i].subtasks = append(items[i].subtasks, subtaskCandidate{title: it.title, done: it.status == model.StatusDone, doing: it.status == model.StatusDoing, line: it.line})
					if len(it.subtasks) > 0 {
						items[i].subtasks = append(items[i].subtasks, it.subtasks...)
						items[i].flattened = true
					}
					if len(it.desc) > 0 {
						items[i].desc = append(items[i].desc, it.desc...)
					}
					break
				}
			}
		}
		for i := range items {
			if !items[i].isParent {
				continue
			}
			done := 0
			doing := false
			for _, s := range items[i].subtasks {
				if s.done {
					done++
				}
				if s.doing {
					doing = true
				}
			}
			n := len(items[i].subtasks)
			if done == n && n > 0 {
				items[i].status = model.StatusDone
			} else if done > 0 || doing {
				items[i].status = model.StatusDoing
			} else {
				items[i].status = model.StatusTodo
			}
		}
	}

	seen := map[string]bool{}
	for i := range items {
		items[i].include = true
		key := model.Normalize(items[i].group) + "|" + model.Normalize(items[i].title)
		if seen[key] {
			items[i].duplicate = true
			items[i].include = false
		} else {
			seen[key] = true
		}
		subCount += len(items[i].subtasks)
	}
	return
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
