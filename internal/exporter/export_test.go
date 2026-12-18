package exporter

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"taskboard/internal/model"
)

func sample() ([]model.Project, []model.Task, time.Time) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	p := model.Project{ID: 1, Name: "项目甲"}
	tasks := []model.Task{
		{ID: 2, ProjectID: 1, Title: "主任务", Description: "第一行说明\n第二行", Status: model.StatusDoing, Group: "阶段一", Priority: "high", DueAt: now.Add(time.Hour).UnixMilli(), Recurrence: "weekly", Subtasks: []model.Subtask{{ID: 1, Title: "子步骤", Done: true}}},
		{ID: 1, ProjectID: 1, Title: "无分组任务", Status: model.StatusTodo},
	}
	return []model.Project{p}, tasks, now
}

func TestMarkdownExport(t *testing.T) {
	projects, tasks, now := sample()
	text := Markdown(projects[0].Name, tasks, now)
	for _, want := range []string{"# 项目甲", "## 阶段一", "- [/] 主任务", "优先级：高", "重复：每周", "  - [x] 子步骤", "- [ ] 无分组任务"} {
		if !strings.Contains(text, want) {
			t.Errorf("markdown missing %q\n%s", want, text)
		}
	}
}

func TestCSVAndJSONExport(t *testing.T) {
	projects, tasks, now := sample()
	raw, err := CSV(projects, tasks)
	if err != nil || !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("csv BOM/error: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil || len(rows) != 3 || rows[1][2] != "主任务" || rows[1][4] != "high" {
		t.Fatalf("csv rows=%v err=%v", rows, err)
	}
	data, err := JSON(projects, tasks, now)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Projects []model.Project `json:"projects"`
		Tasks    []model.Task    `json:"tasks"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil || len(decoded.Tasks) != 2 || decoded.Tasks[0].ID != 1 {
		t.Fatalf("json decode=%+v err=%v", decoded, err)
	}
}
