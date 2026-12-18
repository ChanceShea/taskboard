package mdimport

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"taskboard/internal/model"
)

func fixture(t *testing.T, name string) model.ImportFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return model.ImportFile{Name: name, Data: data}
}

func TestPlanSampleCounts(t *testing.T) {
	f := fixture(t, "实施计划-示例.md")
	_, items, unrec, prose, hint, subs, code, err := Parse(f.Data, ModeGroup)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 15 || subs != 2 || len(unrec) != 4 || prose != 1 || code != 4 || hint != 5 {
		t.Fatalf("group counts: items=%d subs=%d unrec=%d prose=%d hint=%d code=%d", len(items), subs, len(unrec), prose, hint, code)
	}
	_, items, _, _, _, subs, _, err = Parse(f.Data, ModeParent)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 || subs != 17 {
		t.Fatalf("parent counts: items=%d subs=%d", len(items), subs)
	}
	want := []model.Status{model.StatusDone, model.StatusDoing, model.StatusTodo, model.StatusTodo, model.StatusTodo}
	for i, w := range want {
		if items[i].status != w {
			t.Errorf("parent %d status=%q want %q", i, items[i].status, w)
		}
	}
	foundFlattened := false
	for _, it := range items {
		if it.flattened {
			foundFlattened = true
		}
	}
	if !foundFlattened {
		t.Error("Task 3 should report flattened nested subtasks")
	}
}

func TestGBKDecode(t *testing.T) {
	src := "# 中文项目\n\n- [ ] 导入测试\n"
	data, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	text, note := DecodeText(data)
	if text != src || note == "" {
		t.Fatalf("text=%q note=%q", text, note)
	}
}

func TestNormalizeAndTie(t *testing.T) {
	if model.Normalize("  A\t  B  ") != "a b" {
		t.Fatalf("unexpected normalize: %q", model.Normalize("  A\t  B  "))
	}
	state := ExistingState{
		Projects: []model.Project{{ID: 1, Name: "P"}},
		Tasks: []model.Task{
			{ID: 9, ProjectID: 1, Title: "Same", Group: "G", Status: model.StatusTodo, CreatedAt: 200},
			{ID: 3, ProjectID: 1, Title: " same ", Group: "G", Status: model.StatusTodo, CreatedAt: 100},
		},
	}
	data := []byte("- [x] Same\n")
	c := Compile([]model.ImportFile{{Name: "x.md", Data: data}}, []model.FileOptions{{Mode: "group", TargetProjectID: 1}}, nil, state, 1000)
	it := c.Preview.Files[0].Items[0]
	if !it.MatchedFound || it.MatchedTaskID != 3 {
		t.Fatalf("expected earliest id 3, got %+v", it)
	}
	if it.Kind != "update" {
		t.Fatalf("expected update, got %s", it.Kind)
	}
}

func TestOverlongAndCumulativePreview(t *testing.T) {
	long := make([]rune, 201)
	for i := range long {
		long[i] = '字'
	}
	bad := []byte("# 项目\n\n- [ ] " + string(long) + "\n- [ ] 正常任务\n")
	c := Compile([]model.ImportFile{{Name: "bad.md", Data: bad}}, nil, nil, ExistingState{}, 1000)
	if c.Preview.Files[0].Counts.Invalid != 1 || c.Preview.Files[0].Counts.New != 1 || !c.Preview.CanApply {
		t.Fatalf("invalid counts=%+v can=%v", c.Preview.Files[0].Counts, c.Preview.CanApply)
	}
	files := []model.ImportFile{
		{Name: "a.md", Data: []byte("# 新项目\n\n- [ ] 同一项\n")},
		{Name: "b.md", Data: []byte("# 新项目\n\n- [ ] 同一项\n")},
	}
	c = Compile(files, nil, nil, ExistingState{}, 1000)
	if c.Preview.Totals.New != 1 || c.Preview.Totals.Same != 1 {
		t.Fatalf("cumulative totals=%+v", c.Preview.Totals)
	}
	empty := Compile([]model.ImportFile{{Name: "a.md", Data: []byte("# 新项目\n\n- [ ] 同一项\n")}}, []model.FileOptions{{NewProjectNameSet: true}}, nil, ExistingState{}, 1000)
	if len(empty.Preview.Blockers) == 0 || empty.Preview.CanApply {
		t.Fatal("explicitly cleared new-project name must block apply")
	}
}
