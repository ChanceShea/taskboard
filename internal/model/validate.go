package model

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
)

// Normalize is the single comparison key used for project uniqueness and
// importer task matching. Stored and displayed text is never normalized.
func Normalize(s string) string {
	return cases.Fold().String(strings.Join(strings.Fields(s), " "))
}

// RuneLen counts Unicode code points, not UTF-8 or UTF-16 units.
func RuneLen(s string) int { return utf8.RuneCountInString(s) }

// CleanSingleLine trims a field and collapses embedded line breaks to spaces.
func CleanSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func cleanProjectName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", FieldError("invalid_name", "name", "项目名称不能为空")
	}
	if RuneLen(s) > MaxProjectRunes {
		return "", FieldError("name_too_long", "name", "项目名称最多 40 个字")
	}
	return s, nil
}

func cleanTitle(s string) (string, error) {
	s = CleanSingleLine(s)
	if s == "" {
		return "", FieldError("invalid_title", "title", "任务标题不能为空")
	}
	if RuneLen(s) > MaxTitleRunes {
		return "", FieldError("title_too_long", "title", "任务标题最多 200 个字")
	}
	return s, nil
}

func cleanSubtaskTitle(s string) (string, error) {
	s = CleanSingleLine(s)
	if s == "" {
		return "", FieldError("invalid_title", "title", "子步骤标题不能为空")
	}
	if RuneLen(s) > MaxTitleRunes {
		return "", FieldError("title_too_long", "title", "子步骤标题最多 200 个字")
	}
	return s, nil
}

func cleanGroup(s string) (string, error) {
	s = CleanSingleLine(s)
	if RuneLen(s) > MaxGroupRunes {
		return "", FieldError("group_too_long", "group", "分组最多 30 个字")
	}
	return s, nil
}

func validColor(color string) bool {
	for _, c := range ProjectColors {
		if c == color {
			return true
		}
	}
	return false
}
