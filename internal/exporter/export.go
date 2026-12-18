package exporter

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"taskboard/internal/model"
)

func mark(status model.Status) string {
	switch status {
	case model.StatusDoing:
		return "/"
	case model.StatusDone:
		return "x"
	default:
		return " "
	}
}

func priorityLabel(p string) string {
	switch p {
	case "high":
		return "高"
	case "medium":
		return "中"
	case "low":
		return "低"
	}
	return ""
}

func recurrenceLabel(r string) string {
	switch r {
	case "daily":
		return "每天"
	case "weekdays":
		return "工作日"
	case "weekly":
		return "每周"
	case "monthly":
		return "每月"
	}
	return ""
}

func formatDue(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.UnixMilli(ts).Local().Format("2006-01-02 15:04")
}

// Markdown renders tasks grouped by their group field with GFM checkboxes.
func Markdown(projectName string, tasks []model.Task, now time.Time) string {
	var b strings.Builder
	title := projectName
	if title == "" {
		title = "任务看板导出"
	}
	fmt.Fprintf(&b, "# %s\n\n> 导出自任务看板 · %s\n\n", title, now.Format("2006-01-02 15:04"))
	groups := make([]string, 0)
	byGroup := map[string][]model.Task{}
	for _, t := range tasks {
		if _, ok := byGroup[t.Group]; !ok {
			groups = append(groups, t.Group)
		}
		byGroup[t.Group] = append(byGroup[t.Group], t)
	}
	for gi, g := range groups {
		if g != "" {
			fmt.Fprintf(&b, "## %s\n\n", g)
		} else if gi > 0 || len(groups) > 1 {
			// Ungrouped tasks stay directly under the root title so they round-trip
			// without getting an artificial group.
		}
		for _, t := range byGroup[g] {
			fmt.Fprintf(&b, "- [%s] %s\n", mark(t.Status), t.Title)
			meta := make([]string, 0, 3)
			if p := priorityLabel(t.Priority); p != "" {
				meta = append(meta, "优先级："+p)
			}
			if due := formatDue(t.DueAt); due != "" {
				meta = append(meta, "截止："+due)
			}
			if r := recurrenceLabel(t.Recurrence); r != "" {
				meta = append(meta, "重复："+r)
			}
			for _, line := range meta {
				fmt.Fprintf(&b, "  %s\n", line)
			}
			for _, line := range strings.Split(strings.ReplaceAll(t.Description, "\r\n", "\n"), "\n") {
				if strings.TrimSpace(line) != "" {
					fmt.Fprintf(&b, "  %s\n", strings.TrimSpace(line))
				}
			}
			for _, sub := range t.Subtasks {
				fmt.Fprintf(&b, "  - [%s] %s\n", mark(map[bool]model.Status{true: model.StatusDone, false: model.StatusTodo}[sub.Done]), sub.Title)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// CSV renders a UTF-8 spreadsheet-friendly export of tasks.
func CSV(projects []model.Project, tasks []model.Task) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	names := map[int64]string{}
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	header := []string{"id", "project", "title", "status", "priority", "group", "due_at", "reminder_at", "recurrence", "subtasks_done", "subtasks_total", "description", "created_at", "started_at", "completed_at"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, t := range tasks {
		done := 0
		for _, s := range t.Subtasks {
			if s.Done {
				done++
			}
		}
		row := []string{
			fmt.Sprint(t.ID), names[t.ProjectID], t.Title, string(t.Status), t.Priority, t.Group,
			formatDue(t.DueAt), formatDue(t.RemindAt), t.Recurrence,
			fmt.Sprint(done), fmt.Sprint(len(t.Subtasks)), t.Description,
			formatDue(t.CreatedAt), formatDue(t.StartedAt), formatDue(t.CompletedAt),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// JSON returns a portable snapshot including projects and tasks.
func JSON(projects []model.Project, tasks []model.Task, now time.Time) ([]byte, error) {
	type payload struct {
		ExportedAt string          `json:"exportedAt"`
		Projects   []model.Project `json:"projects"`
		Tasks      []model.Task    `json:"tasks"`
	}
	// Stable ordering makes exports easy to diff and inspect.
	sorted := append([]model.Task(nil), tasks...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	data, err := json.MarshalIndent(payload{ExportedAt: now.Format(time.RFC3339), Projects: projects, Tasks: sorted}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
