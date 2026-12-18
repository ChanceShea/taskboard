package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"taskboard/internal/model"
)

func newTestStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "taskboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	s.now = func() time.Time { return now }
	return s, &now
}

func mustProject(t *testing.T, s *Store, name string) model.Project {
	t.Helper()
	p, err := s.CreateProject(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mustTask(t *testing.T, s *Store, p model.Project, title string) model.Task {
	t.Helper()
	task, err := s.CreateTask(model.NewTask{ProjectID: p.ID, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func taskTitles(tasks []model.Task) []string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = t.Title
	}
	return out
}

func TestStatusTimeRulesAndUndo(t *testing.T) {
	s, now := newTestStore(t)
	p := mustProject(t, s, "项目")
	a := mustTask(t, s, p, "A")
	b := mustTask(t, s, p, "B")
	c := mustTask(t, s, p, "C")

	change, err := s.SetStatus(a.ID, model.StatusDoing)
	if err != nil {
		t.Fatal(err)
	}
	if change.Task.StartedAt == 0 || change.Task.CompletedAt != 0 || change.UndoToken == "" {
		t.Fatalf("doing state: %+v", change)
	}
	*now = now.Add(time.Second)
	if err := s.MoveTask(b.ID, model.StatusDoing, a.ID); err != nil {
		t.Fatal(err)
	}
	doing, _ := s.ListTasks(p.ID)
	var doingTitles []string
	for _, x := range doing {
		if x.Status == model.StatusDoing {
			doingTitles = append(doingTitles, x.Title)
		}
	}
	if len(doingTitles) != 2 || doingTitles[0] != "B" || doingTitles[1] != "A" {
		t.Fatalf("drag order=%v", doingTitles)
	}
	// Moving another task must not invalidate the pending undo for A.
	restored, err := s.UndoStatus(change.UndoToken)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != model.StatusTodo || restored.StartedAt != 0 || restored.CompletedAt != 0 || restored.UpdatedAt != a.UpdatedAt {
		t.Fatalf("undo did not restore state/time: %+v", restored)
	}
	all, _ := s.ListTasks(p.ID)
	todo := make([]string, 0)
	for _, x := range all {
		if x.Status == model.StatusTodo {
			todo = append(todo, x.Title)
		}
	}
	if len(todo) != 2 || todo[0] != "A" || todo[1] != "C" {
		t.Fatalf("undo order=%v", todo)
	}
	// Editing A invalidates another pending undo for A.
	change, _ = s.SetStatus(a.ID, model.StatusDone)
	if change.Task.CompletedAt == 0 || change.Task.StartedAt == 0 {
		t.Fatalf("done state=%+v", change.Task)
	}
	title := "A改"
	if _, err := s.UpdateTask(a.ID, model.TaskPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UndoStatus(change.UndoToken); err == nil {
		t.Fatal("undo must be invalidated by a later edit")
	}
	// Five seconds later a click is expired; undo is not persisted.
	change, err = s.SetStatus(c.ID, model.StatusDoing)
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(6 * time.Second)
	if _, err := s.UndoStatus(change.UndoToken); err != model.ErrUndoExpired {
		t.Fatalf("want expired undo, got %v", err)
	}
	if _, err := s.UndoStatus(change.UndoToken); err != model.ErrUndoExpired {
		t.Fatalf("second undo should expire, got %v", err)
	}
	_ = b
}

func TestProjectRulesCascadeAndColors(t *testing.T) {
	s, _ := newTestStore(t)
	p1 := mustProject(t, s, "同名")
	p2 := mustProject(t, s, "别的")
	p3 := mustProject(t, s, "将删除")
	if p1.Color != model.ProjectColors[0] || p3.Color != model.ProjectColors[2] {
		t.Fatalf("colors %s %s %s", p1.Color, p2.Color, p3.Color)
	}
	if err := s.DeleteProject(p3.ID); err != nil {
		t.Fatal(err)
	}
	p4 := mustProject(t, s, "后续")
	if p4.Color != model.ProjectColors[3] {
		t.Fatalf("deleted color sequence was reused: %s", p4.Color)
	}
	if _, err := s.CreateProject(" 同名 "); err != model.ErrNameConflict {
		t.Fatalf("duplicate normalized project got %v", err)
	}
	task := mustTask(t, s, p1, "会恢复的任务")
	sub, err := s.AddSubtask(task.ID, "步骤")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectArchived(p1.ID, true); err != nil {
		t.Fatal(err)
	}
	hidden, _ := s.ListTasks(0)
	if len(hidden) != 0 {
		t.Fatalf("archived project tasks leaked: %v", taskTitles(hidden))
	}
	pNew := mustProject(t, s, "同名")
	if err := s.SetProjectArchived(p1.ID, false); err != nil {
		t.Fatal(err)
	}
	projects, _ := s.ListProjects()
	var restored model.Project
	for _, p := range projects {
		if p.ID == p1.ID {
			restored = p
		}
	}
	if restored.Name != "同名（2）" || restored.Archived {
		t.Fatalf("restored name=%q archived=%v", restored.Name, restored.Archived)
	}
	if err := s.DeleteProject(pNew.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTask(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(p1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTask(task.ID); err == nil {
		t.Fatal("task should be cascade-deleted with project")
	}
	_ = sub
}

func TestImportPreviewApplyAndIdempotence(t *testing.T) {
	s, _ := newTestStore(t)
	files := []model.ImportFile{{Name: "清单.md", Data: []byte("# 导入项目\n\n- [ ] A\n- [x] B\n  - [ ] 步骤一\n")}}
	pv, err := s.PreviewImport(files, nil, nil)
	if err != nil || !pv.CanApply || pv.Totals.New != 2 || pv.Files[0].WillCreate == false {
		t.Fatalf("preview=%+v err=%v", pv, err)
	}
	res, err := s.ApplyImport(files, nil, nil)
	if err != nil || len(res.Files) != 1 || res.Files[0].New != 2 || !res.Files[0].Created {
		t.Fatalf("apply=%+v err=%v", res, err)
	}
	projects, _ := s.ListProjects()
	if len(projects) != 1 || projects[0].Name != "导入项目" || projects[0].Counts.Todo != 1 || projects[0].Counts.Done != 1 {
		t.Fatalf("projects=%+v", projects)
	}
	pv, _ = s.PreviewImport(files, nil, nil)
	if pv.CanApply || pv.Totals.Same != 2 || pv.Totals.New != 0 {
		t.Fatalf("repeat preview totals=%+v can=%v", pv.Totals, pv.CanApply)
	}
	// System says A is still todo; file marks it done => update only A.
	files[0].Data = []byte("# 导入项目\n\n- [x] A\n- [ ] B\n")
	res, err = s.ApplyImport(files, nil, nil)
	if err != nil || res.Files[0].Update != 1 || res.Files[0].Same != 1 {
		t.Fatalf("update result=%+v err=%v", res, err)
	}
	tasks, _ := s.ListTasks(projects[0].ID)
	var updated *model.Task
	for i := range tasks {
		if tasks[i].Title == "A" {
			updated = &tasks[i]
		}
	}
	if updated == nil || updated.Status != model.StatusDone || updated.CompletedAt == 0 || updated.SourceType != model.SourceImport {
		t.Fatalf("updated task=%+v", updated)
	}
}

func TestBackupPruneAndRestore(t *testing.T) {
	s, now := newTestStore(t)
	p := mustProject(t, s, "备份项目")
	mustTask(t, s, p, "原始任务")
	first, err := s.AutoBackupIfNeeded()
	if err != nil || first == nil || first.Kind != "auto" {
		t.Fatalf("first auto=%v err=%v", first, err)
	}
	again, err := s.AutoBackupIfNeeded()
	if err != nil || again != nil {
		t.Fatalf("same day auto should be skipped: %v %v", again, err)
	}
	manual, err := s.BackupNow()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 11; i++ {
		*now = now.Add(24 * time.Hour)
		if _, err := s.AutoBackupIfNeeded(); err != nil {
			t.Fatal(err)
		}
	}
	backups, _ := s.ListBackups()
	autoCount := 0
	manualFound := false
	for _, b := range backups {
		if b.Kind == "auto" {
			autoCount++
		}
		if b.Name == manual.Name {
			manualFound = true
		}
	}
	if autoCount != 10 || !manualFound {
		t.Fatalf("auto=%d manualFound=%v", autoCount, manualFound)
	}
	tasks, _ := s.ListTasks(p.ID)
	title := "改过的标题"
	if _, err := s.UpdateTask(tasks[0].ID, model.TaskPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreBackup(manual.Name); err != nil {
		t.Fatal(err)
	}
	after, _ := s.ListTasks(p.ID)
	if len(after) != 1 || after[0].Title != "原始任务" {
		t.Fatalf("restored tasks=%+v", after)
	}
	backups, _ = s.ListBackups()
	preRestore := 0
	for _, b := range backups {
		if b.Kind == "pre-restore" {
			preRestore++
		}
	}
	if preRestore == 0 {
		t.Fatal("restore must create a pre-restore backup first")
	}
	bad := filepath.Join(s.backupDir, "auto-20200101-000000.db")
	if err := os.WriteFile(bad, []byte("not a sqlite database"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreBackup(filepath.Base(bad)); err == nil {
		t.Fatal("corrupt backup should be rejected")
	}
	still, err := s.ListTasks(p.ID)
	if err != nil || len(still) != 1 || still[0].Title != "原始任务" {
		t.Fatalf("current database changed after rejected restore: %v %v", still, err)
	}
	if _, err := s.CreateTask(model.NewTask{ProjectID: p.ID, Title: "恢复后继续写"}); err != nil {
		t.Fatalf("store not usable after restore: %v", err)
	}
}

func TestValidationAndSearchBasics(t *testing.T) {
	s, _ := newTestStore(t)
	p := mustProject(t, s, "P")
	if _, err := s.CreateTask(model.NewTask{ProjectID: p.ID, Title: "  "}); err == nil {
		t.Fatal("empty title should be rejected")
	}
	var kind *model.KindError
	_, err := s.CreateProject("")
	if !errors.As(err, &kind) || kind.Field != "name" {
		t.Fatalf("expected field error, got %v", err)
	}
}

func TestPrototypeDemoSeed(t *testing.T) {
	s, _ := newTestStore(t)
	seeded, err := s.SeedDemoIfNeeded()
	if err != nil || !seeded {
		t.Fatalf("seed result=%v err=%v", seeded, err)
	}
	projects, _ := s.ListProjects()
	if len(projects) != 4 {
		t.Fatalf("projects=%d", len(projects))
	}
	byName := map[string]model.Project{}
	activeOrder := make([]string, 0)
	for _, p := range projects {
		byName[p.Name] = p
		if !p.Archived {
			activeOrder = append(activeOrder, p.Name)
		}
	}
	if p := byName["任务看板开发"]; p.Counts.Todo != 4 || p.Counts.Doing != 2 || p.Counts.Done != 3 {
		t.Fatalf("任务看板开发 = %+v", p)
	}
	if p := byName["官网改版"]; p.Counts.Todo != 2 || p.Counts.Doing != 1 || p.Counts.Done != 1 {
		t.Fatalf("官网改版 = %+v", p.Counts)
	}
	if len(activeOrder) != 3 || activeOrder[0] != "任务看板开发" || activeOrder[1] != "官网改版" || activeOrder[2] != "个人事务" {
		t.Fatalf("active project order = %v", activeOrder)
	}
	if p := byName["去年的旧项目"]; !p.Archived {
		t.Fatalf("archived demo project = %+v", p)
	}
	tasks, _ := s.ListTasks(0)
	counts := model.Counts{}
	for _, task := range tasks {
		counts.Todo += map[bool]int{true: 1}[task.Status == model.StatusTodo]
		counts.Doing += map[bool]int{true: 1}[task.Status == model.StatusDoing]
		counts.Done += map[bool]int{true: 1}[task.Status == model.StatusDone]
		if task.Title == "md 解析器" {
			if task.SourceType != model.SourceImport || task.SourceFile != "需求清单.md" || len(task.Subtasks) != 5 {
				t.Fatalf("seeded import task = %+v", task)
			}
		}
	}
	if len(tasks) != 16 || counts.Todo != 7 || counts.Doing != 4 || counts.Done != 5 {
		t.Fatalf("active tasks=%d counts=%+v", len(tasks), counts)
	}
	again, err := s.SeedDemoIfNeeded()
	if err != nil || again {
		t.Fatalf("second seed=%v err=%v", again, err)
	}
	projects2, _ := s.ListProjects()
	if len(projects2) != 4 {
		t.Fatalf("seed duplicated projects: %d", len(projects2))
	}

	// A database that already has user projects must never be mixed with demo data.
	other, _ := newTestStore(t)
	if _, err := other.CreateProject("已有项目"); err != nil {
		t.Fatal(err)
	}
	if seeded, err := other.SeedDemoIfNeeded(); err != nil || seeded {
		t.Fatalf("non-empty store should not seed: %v %v", seeded, err)
	}
	otherProjects, _ := other.ListProjects()
	if len(otherProjects) != 1 {
		t.Fatalf("non-empty store changed: %d", len(otherProjects))
	}
}

func TestPreferencesFocusAndProjectIcon(t *testing.T) {
	s, now := newTestStore(t)
	settings, err := s.GetSettings()
	if err != nil || settings.Theme != "paper" || settings.SoundEnabled || settings.OnboardingDone || settings.FocusTaskID != 0 {
		t.Fatalf("default settings = %+v err=%v", settings, err)
	}
	settings, err = s.UpdatePreferences("night", true)
	if err != nil || settings.Theme != "night" || !settings.SoundEnabled {
		t.Fatalf("updated settings = %+v err=%v", settings, err)
	}
	if _, err := s.UpdatePreferences("unknown", true); err == nil {
		t.Fatal("unknown theme should be rejected")
	}
	if settings, _ = s.SetOnboardingDone(true); !settings.OnboardingDone {
		t.Fatal("onboarding flag not persisted")
	}
	p := mustProject(t, s, "专注项目")
	if err := s.SetProjectIcon(p.ID, "🚀"); err != nil {
		t.Fatal(err)
	}
	projects, _ := s.ListProjects()
	if len(projects) != 1 || projects[0].Icon != "🚀" {
		t.Fatalf("project icon not persisted: %+v", projects)
	}
	task := mustTask(t, s, p, "今日焦点任务")
	settings, err = s.SetTodayFocus(task.ID)
	if err != nil || settings.FocusTaskID != task.ID || settings.FocusDate != now.Format("2006-01-02") {
		t.Fatalf("focus settings = %+v err=%v", settings, err)
	}
	// Reopen simulation: same day it persists.
	reloaded, err := s.GetSettings()
	if err != nil || reloaded.FocusTaskID != task.ID {
		t.Fatalf("focus not persisted: %+v err=%v", reloaded, err)
	}
	*now = now.Add(24 * time.Hour)
	nextDay, _ := s.GetSettings()
	if nextDay.FocusTaskID != 0 {
		t.Fatalf("focus should be empty on the next day: %+v", nextDay)
	}
	// Completed tasks cannot be newly pinned.
	if _, err := s.SetStatus(task.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTodayFocus(task.ID); err == nil {
		t.Fatal("completed task should not be accepted as new focus")
	}
}

func TestMigrateV1ToV2PreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "taskboard.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta VALUES('schema_version','1'),('demo_seeded','1'),('project_color_seq','1')`,
		`CREATE TABLE projects (id INTEGER PRIMARY KEY,name TEXT NOT NULL,name_key TEXT NOT NULL,color TEXT NOT NULL,archived INTEGER NOT NULL DEFAULT 0,sort INTEGER NOT NULL,created_at INTEGER NOT NULL,updated_at INTEGER NOT NULL)`,
		`INSERT INTO projects VALUES(1,'任务看板开发','任务看板开发','#3B5BA9',0,1,1,1)`,
		`CREATE TABLE tasks (id INTEGER PRIMARY KEY,project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,title TEXT NOT NULL,description TEXT NOT NULL DEFAULT '',status TEXT NOT NULL,group_name TEXT NOT NULL DEFAULT '',sort INTEGER NOT NULL,source_type TEXT NOT NULL DEFAULT 'manual',source_file TEXT,source_line INTEGER,source_at INTEGER,assignee TEXT NOT NULL DEFAULT 'me',created_at INTEGER NOT NULL,started_at INTEGER,completed_at INTEGER,updated_at INTEGER NOT NULL,version INTEGER NOT NULL DEFAULT 1)`,
		`INSERT INTO tasks(id,project_id,title,status,sort,created_at,updated_at) VALUES(9,1,'旧任务','todo',10,1,1)`,
		`CREATE TABLE subtasks (id INTEGER PRIMARY KEY,task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,title TEXT NOT NULL,done INTEGER NOT NULL DEFAULT 0,sort INTEGER NOT NULL)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("prepare v1: %v", err)
		}
	}
	_ = db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	projects, _ := s.ListProjects()
	if len(projects) != 1 || projects[0].Icon != "🧭" || projects[0].Name != "任务看板开发" {
		t.Fatalf("migrated project = %+v", projects)
	}
	task, err := s.GetTask(9)
	if err != nil || task.Title != "旧任务" {
		t.Fatalf("old task missing after migration: %+v err=%v", task, err)
	}
	version := ""
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&version); err != nil || version != "3" {
		t.Fatalf("schema version after migration = %q err=%v", version, err)
	}
	settings, _ := s.GetSettings()
	if settings.Theme != "paper" || settings.SoundEnabled || settings.OnboardingDone {
		t.Fatalf("migrated settings = %+v", settings)
	}
}

func TestPlanningFieldsAndTrash(t *testing.T) {
	s, now := newTestStore(t)
	p := mustProject(t, s, "计划项目")
	task := mustTask(t, s, p, "带期限的任务")
	due := now.Add(48 * time.Hour).UnixMilli()
	remind := due - 3600000
	priority, recurrence := "high", "weekly"
	updated, err := s.UpdateTask(task.ID, model.TaskPatch{DueAt: &due, RemindAt: &remind, Priority: &priority, Recurrence: &recurrence})
	if err != nil {
		t.Fatal(err)
	}
	if updated.DueAt != due || updated.RemindAt != remind || updated.Priority != "high" || updated.Recurrence != "weekly" {
		t.Fatalf("planning fields not saved: %+v", updated)
	}
	bad := "urgent"
	if _, err := s.UpdateTask(task.ID, model.TaskPatch{Priority: &bad}); err == nil {
		t.Fatal("invalid priority should be rejected")
	}
	if _, err := s.AddSubtask(task.ID, "子步骤"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	tasks, _ := s.ListTasks(p.ID)
	if len(tasks) != 0 {
		t.Fatalf("soft deleted task visible: %+v", tasks)
	}
	projects, _ := s.ListProjects()
	if projects[0].Counts.Todo != 0 {
		t.Fatalf("deleted task counted: %+v", projects[0].Counts)
	}
	trash, err := s.ListTrash()
	if err != nil || len(trash) != 1 || trash[0].ID != task.ID || len(trash[0].Subtasks) != 1 {
		t.Fatalf("trash = %+v err=%v", trash, err)
	}
	if err := s.RestoreTask(task.ID); err != nil {
		t.Fatal(err)
	}
	tasks, _ = s.ListTasks(p.ID)
	if len(tasks) != 1 || tasks[0].Title != task.Title {
		t.Fatalf("task not restored: %+v", tasks)
	}
	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTaskPermanently(task.ID); err != nil {
		t.Fatal(err)
	}
	trash, _ = s.ListTrash()
	if len(trash) != 0 {
		t.Fatalf("permanently deleted task still in trash: %+v", trash)
	}
	if _, err := s.GetTask(task.ID); err == nil {
		t.Fatal("permanently deleted task should not be readable")
	}
}

func TestRecurringTaskGenerationAndUndo(t *testing.T) {
	s, now := newTestStore(t)
	p := mustProject(t, s, "周期项目")
	task := mustTask(t, s, p, "每周复盘")
	due := now.Add(24 * time.Hour).UnixMilli()
	remind := due - 3600000
	priority, recurrence := "medium", "weekly"
	task, err := s.UpdateTask(task.ID, model.TaskPatch{DueAt: &due, RemindAt: &remind, Priority: &priority, Recurrence: &recurrence})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSubtask(task.ID, "看板子步骤"); err != nil {
		t.Fatal(err)
	}
	change, err := s.SetStatus(task.ID, model.StatusDone)
	if err != nil {
		t.Fatal(err)
	}
	if change.NextTaskID == 0 || change.NextDueAt != due+7*86400000 {
		t.Fatalf("next recurrence info = %+v", change)
	}
	tasks, _ := s.ListTasks(p.ID)
	if len(tasks) != 2 {
		t.Fatalf("expected completed + next occurrence, got %d", len(tasks))
	}
	var next model.Task
	for _, item := range tasks {
		if item.ID == change.NextTaskID {
			next = item
		}
	}
	if next.Status != model.StatusTodo || next.Title != "每周复盘" || next.DueAt != due+7*86400000 || next.RemindAt != remind+7*86400000 ||
		next.Priority != "medium" || next.Recurrence != "weekly" || next.RecurrenceParentID != task.ID || len(next.Subtasks) != 1 || next.Subtasks[0].Done {
		t.Fatalf("unexpected next occurrence: %+v", next)
	}
	if _, err := s.UndoStatus(change.UndoToken); err != nil {
		t.Fatal(err)
	}
	tasks, _ = s.ListTasks(p.ID)
	if len(tasks) != 1 || tasks[0].Status != model.StatusTodo {
		t.Fatalf("undo should remove generated occurrence: %+v", tasks)
	}
	// Dragging to done also generates the next occurrence and has no undo.
	if err := s.MoveTask(task.ID, model.StatusDone, 0); err != nil {
		t.Fatal(err)
	}
	tasks, _ = s.ListTasks(p.ID)
	if len(tasks) != 2 {
		t.Fatalf("drag completion should generate next occurrence: %d", len(tasks))
	}
}

func TestFocusSessionsAndStats(t *testing.T) {
	s, now := newTestStore(t)
	p := mustProject(t, s, "专注项目")
	task := mustTask(t, s, p, "写方案")
	session, err := s.StartFocus(task.ID, 1500)
	if err != nil || session.EndedAt != 0 || session.TaskTitle != "写方案" || session.ProjectName != "专注项目" {
		t.Fatalf("start focus = %+v err=%v", session, err)
	}
	if _, err := s.StartFocus(task.ID, 1500); err == nil {
		t.Fatal("second active focus should be rejected")
	}
	active, _ := s.GetActiveFocus()
	if active == nil || active.ID != session.ID {
		t.Fatalf("active focus = %+v", active)
	}
	*now = now.Add(10 * time.Minute)
	finished, err := s.FinishFocus(session.ID, 600, false)
	if err != nil || finished.EndedAt == 0 || finished.DurationSeconds != 600 || finished.Completed {
		t.Fatalf("finished = %+v err=%v", finished, err)
	}
	if active, _ := s.GetActiveFocus(); active != nil {
		t.Fatalf("focus should be closed: %+v", active)
	}
	stats, _ := s.GetFocusStats()
	if stats.TodaySeconds != 600 || stats.WeekSeconds != 600 || stats.TodayCount != 1 {
		t.Fatalf("focus stats = %+v", stats)
	}
}

func TestNextOccurrenceRules(t *testing.T) {
	friday := time.Date(2026, 12, 18, 9, 30, 0, 0, time.Local)
	if got := nextOccurrence(friday, "weekdays"); got.Weekday() != time.Monday || got.Hour() != 9 || got.Minute() != 30 {
		t.Fatalf("weekdays from Friday = %v", got)
	}
	jan31 := time.Date(2027, 1, 31, 8, 0, 0, 0, time.Local)
	feb := nextOccurrence(jan31, "monthly")
	if feb.Month() != time.February || feb.Day() != 28 {
		t.Fatalf("monthly clamp = %v", feb)
	}
}
