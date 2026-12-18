package mdimport

import (
	"errors"
	"path/filepath"
	"strings"

	"taskboard/internal/model"
)

// ExistingState is the snapshot available to pure preview calculations.
type ExistingState struct {
	Projects []model.Project
	Tasks    []model.Task
}

// SubtaskPlan is a flattened subtask to add or merge.
type SubtaskPlan struct {
	Title string
	Done  bool
}

// ItemPlan is one included new/update action to execute at confirmation.
type ItemPlan struct {
	Action      string // new or update; empty means no write
	ExistingID  int64
	Line        int
	Title       string
	Group       string
	Status      model.Status
	Description string
	Subtasks    []SubtaskPlan
}

// FilePlan describes how one parsed file is applied.
type FilePlan struct {
	Index         int
	Name          string
	Error         string
	Mode          string
	TargetKey     int64 // existing ID or a negative key for a project created earlier in this batch
	CreateProject bool
	TargetName    string
	Items         []ItemPlan
}

// ApplyPlan is consumed by store.ApplyImport inside one transaction.
type ApplyPlan struct {
	Files []FilePlan
}

// Compilation carries both the UI preview and the executable plan.
type Compilation struct {
	Preview model.Preview
	Plan    ApplyPlan
}

type virtualState struct {
	projects []model.Project
	tasks    []model.Task
	nextTask int64
	nextProj int64
	seq      int64
	now      int64
}

func (v *virtualState) stamp() int64 {
	v.seq++
	return v.now + v.seq
}

func newVirtualState(state ExistingState, now int64) *virtualState {
	v := &virtualState{now: now, nextTask: -1, nextProj: -1000000}
	v.projects = append([]model.Project(nil), state.Projects...)
	v.tasks = make([]model.Task, len(state.Tasks))
	for i, t := range state.Tasks {
		t.Subtasks = append([]model.Subtask(nil), t.Subtasks...)
		v.tasks[i] = t
	}
	return v
}

func (v *virtualState) activeProjectByName(name string) int {
	key := model.Normalize(name)
	for i := range v.projects {
		if !v.projects[i].Archived && model.Normalize(v.projects[i].Name) == key {
			return i
		}
	}
	return -1
}

func (v *virtualState) createProject(name string) int {
	v.nextProj--
	p := model.Project{ID: v.nextProj, Name: name, Color: model.ProjectColors[0], CreatedAt: v.stamp(), UpdatedAt: v.now}
	v.projects = append(v.projects, p)
	return len(v.projects) - 1
}

func (v *virtualState) findProjectByID(id int64) int {
	for i := range v.projects {
		if v.projects[i].ID == id && !v.projects[i].Archived {
			return i
		}
	}
	return -1
}

func findExistingVirtual(v *virtualState, projectID int64, group, title string) int {
	titleKey := model.Normalize(title)
	groupKey := model.Normalize(group)
	candidates := make([]int, 0)
	for i := range v.tasks {
		if v.tasks[i].ProjectID == projectID && model.Normalize(v.tasks[i].Title) == titleKey {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return -1
	}
	if groupKey != "" {
		same := make([]int, 0)
		for _, idx := range candidates {
			if model.Normalize(v.tasks[idx].Group) == groupKey {
				same = append(same, idx)
			}
		}
		if len(same) > 0 {
			candidates = same
		} else {
			ungrouped := make([]int, 0)
			for _, idx := range candidates {
				if model.Normalize(v.tasks[idx].Group) == "" {
					ungrouped = append(ungrouped, idx)
				}
			}
			if len(ungrouped) == 0 {
				return -1
			}
			candidates = ungrouped
		}
	}
	best := candidates[0]
	for _, idx := range candidates[1:] {
		a, b := v.tasks[idx], v.tasks[best]
		if a.CreatedAt < b.CreatedAt || (a.CreatedAt == b.CreatedAt && a.ID < b.ID) {
			best = idx
		}
	}
	return best
}

func invalidItemReason(it builtItem) string {
	reasons := make([]string, 0, 2)
	if model.RuneLen(it.title) > model.MaxTitleRunes {
		reasons = append(reasons, "任务标题超过 200 字")
	}
	if model.RuneLen(it.group) > model.MaxGroupRunes {
		reasons = append(reasons, "分组超过 30 字")
	}
	for _, s := range it.subtasks {
		if model.RuneLen(s.title) > model.MaxTitleRunes {
			reasons = append(reasons, "子步骤标题超过 200 字")
			break
		}
	}
	return strings.Join(reasons, "；")
}

// Compile validates files, calculates a cumulative preview and produces a plan
// that can be executed transactionally. It never mutates the snapshot.
func Compile(files []model.ImportFile, opts []model.FileOptions, picks []model.ItemPick, state ExistingState, now int64) Compilation {
	comp := Compilation{Preview: model.Preview{Files: make([]model.FilePreview, 0, len(files)), Blockers: make([]string, 0)}}
	comp.Plan.Files = make([]FilePlan, 0, len(files))
	v := newVirtualState(state, now)
	pickMap := make(map[string]model.ItemPick, len(picks))
	for _, p := range picks {
		pickMap[itoa(p.FileIndex)+"|"+itoa(p.Line)] = p
	}
	for fi, f := range files {
		fp := model.FilePreview{Index: fi, Name: f.Name, Size: len(f.Data), Items: make([]model.ItemPreview, 0), Unrecognized: make([]model.Unrecognized, 0)}
		plan := FilePlan{Index: fi, Name: f.Name, Mode: ModeGroup}
		opt := model.FileOptions{Mode: ModeGroup}
		if fi < len(opts) {
			opt = opts[fi]
		}
		if opt.Mode != ModeParent {
			opt.Mode = ModeGroup
		}
		fp.Mode, plan.Mode = opt.Mode, opt.Mode
		ext := strings.ToLower(filepath.Ext(f.Name))
		fail := func(kind, msg string) {
			fp.ErrorKind, fp.Error = kind, msg
			plan.Error = msg
			comp.Preview.Files = append(comp.Preview.Files, fp)
			comp.Plan.Files = append(comp.Plan.Files, plan)
		}
		if ext != ".md" && ext != ".markdown" {
			fail("type", "只支持 .md 文件")
			continue
		}
		if len(f.Data) > model.MaxFileBytes {
			fail("size", "文件超过 2 MB")
			continue
		}
		if len(f.Data) == 0 {
			fail("empty", "文件是空的")
			continue
		}
		text, note := DecodeText(f.Data)
		fp.Note = note
		if strings.TrimSpace(text) == "" {
			fail("empty", "文件是空的")
			continue
		}
		doc := tokenize(text)
		defaultName := strings.TrimSpace(doc.meta["project"])
		if defaultName == "" {
			defaultName = firstH1(doc)
		}
		if defaultName == "" {
			base := filepath.Base(f.Name)
			defaultName = base[:len(base)-len(filepath.Ext(base))]
		}
		fp.DefaultProjectName = defaultName
		built, unrec, prose, hint, subCount := buildFromDoc(doc, opt.Mode)
		fp.Unrecognized = unrec
		fp.ProseLines, fp.CodeLines, fp.HintCount, fp.SubCount = prose, doc.code, hint, subCount
		if len(built) == 0 {
			// Preserve guide data even though this file cannot be imported.
			fp.ErrorKind, fp.Error = "none", "没有识别到任务"
			plan.Error = fp.Error
			comp.Preview.Files = append(comp.Preview.Files, fp)
			comp.Plan.Files = append(comp.Plan.Files, plan)
			continue
		}

		// Resolve the target against the cumulative virtual state.
		targetIdx := -1
		createProject := false
		newNameForPlan := ""
		if opt.TargetProjectID > 0 {
			targetIdx = v.findProjectByID(opt.TargetProjectID)
			if targetIdx < 0 {
				// The selected project disappeared after preview. Re-resolve by the
				// name snapshot, creating it iff no active project now has that name.
				fallback := strings.TrimSpace(opt.TargetProjectName)
				if fallback == "" {
					fp.TargetError = "要导入的项目已不存在或已归档"
				} else if msg := projectNameError(fallback); msg != "" {
					fp.TargetError = msg
				} else {
					targetIdx = v.activeProjectByName(fallback)
					if targetIdx < 0 {
						targetIdx = v.createProject(fallback)
						createProject = true
						newNameForPlan = fallback
					}
				}
			}
		} else {
			rawName := defaultName
			if fi < len(opts) && (opt.NewProjectNameSet || opt.NewProjectName != "") {
				rawName = opt.NewProjectName
			}
			name := strings.TrimSpace(rawName)
			if msg := projectNameError(name); msg != "" {
				fp.TargetError = msg
			} else {
				targetIdx = v.activeProjectByName(name)
				if targetIdx < 0 {
					targetIdx = v.createProject(name)
					createProject = true
					newNameForPlan = name
				}
			}
		}
		if targetIdx >= 0 {
			tp := v.projects[targetIdx]
			fp.TargetProjectID, fp.TargetName = tp.ID, tp.Name
			fp.WillCreate = createProject
			plan.TargetKey, plan.CreateProject, plan.TargetName = tp.ID, createProject, newNameForPlan
		} else {
			comp.Preview.Blockers = append(comp.Preview.Blockers, f.Name+"："+fp.TargetError)
		}
		plan.Error = fp.Error

		counts := model.ImportCounts{}
		for _, it := range built {
			ip := model.ItemPreview{
				Line: it.line, Title: it.title, Group: it.group, Status: it.status,
				Subtasks: make([]model.SubtaskPreview, 0, len(it.subtasks)),
				Changes:  make([]string, 0), Notes: make([]string, 0),
				HasDescription: len(it.desc) > 0, IsParent: it.isParent, Flattened: it.flattened,
			}
			for _, s := range it.subtasks {
				ip.Subtasks = append(ip.Subtasks, model.SubtaskPreview{Title: s.title, Done: s.done, Doing: s.doing, Line: s.line})
			}
			pick, hasPick := pickMap[itoa(fi)+"|"+itoa(it.line)]
			if hasPick && pick.Status != "" && model.ValidStatus(model.Status(pick.Status)) {
				ip.Status = model.Status(pick.Status)
			}
			if it.duplicate {
				ip.Kind, ip.Locked, ip.Include = "dup", true, false
				counts.Dup++
				fp.Items = append(fp.Items, ip)
				continue
			}
			if reason := invalidItemReason(it); reason != "" {
				ip.Kind, ip.Locked, ip.Include, ip.InvalidReason = "invalid", true, false, reason
				counts.Invalid++
				fp.Items = append(fp.Items, ip)
				continue
			}
			ip.Include = true
			if hasPick {
				ip.Include = pick.Include
			}
			existingIdx := -1
			if targetIdx >= 0 {
				existingIdx = findExistingVirtual(v, fp.TargetProjectID, it.group, it.title)
			}
			ip.Kind = "new"
			if existingIdx >= 0 {
				ex := &v.tasks[existingIdx]
				ip.MatchedFound, ip.MatchedTaskID, ip.MatchedGroup = true, ex.ID, ex.Group
				add, check := 0, 0
				for _, s := range it.subtasks {
					found := false
					for _, es := range ex.Subtasks {
						if model.Normalize(es.Title) == model.Normalize(s.title) {
							found = true
							if s.done && !es.Done {
								check++
							}
							break
						}
					}
					if !found {
						add++
					}
				}
				if ip.Status == model.StatusDone && ex.Status != model.StatusDone {
					ip.Changes = append(ip.Changes, "标为已完成")
				} else if ip.Status != ex.Status {
					ip.Notes = append(ip.Notes, "系统里是「"+statusLabel(ex.Status)+"」，以系统为准")
				}
				if add > 0 {
					ip.Changes = append(ip.Changes, "新增 "+itoa(add)+" 个子步骤")
				}
				if check > 0 {
					ip.Changes = append(ip.Changes, "勾选 "+itoa(check)+" 个子步骤")
				}
				if len(ip.Changes) > 0 {
					ip.Kind = "update"
				} else {
					ip.Kind = "same"
				}
			}
			if ip.Include {
				switch ip.Kind {
				case "new":
					counts.New++
				case "update":
					counts.Update++
				case "same":
					counts.Same++
				}
			} else {
				counts.Off++
			}
			fp.Items = append(fp.Items, ip)

			if !ip.Include || targetIdx < 0 {
				continue
			}
			switch ip.Kind {
			case "new":
				v.nextTask--
				nowStamp := v.stamp()
				nt := model.Task{ID: v.nextTask, ProjectID: fp.TargetProjectID, Title: it.title, Description: strings.Join(it.desc, "\n"),
					Status: ip.Status, Group: it.group, Sort: 0, SourceType: model.SourceImport, SourceFile: f.Name, SourceLine: it.line, SourceAt: now,
					Assignee: "me", CreatedAt: nowStamp, UpdatedAt: nowStamp}
				applyVirtualStatus(&nt, ip.Status, nowStamp)
				for si, s := range it.subtasks {
					nt.Subtasks = append(nt.Subtasks, model.Subtask{ID: nt.ID*1000 - int64(si+1), TaskID: nt.ID, Title: s.title, Done: s.done, Sort: int64(si+1) * 10})
				}
				v.tasks = append(v.tasks, nt)
				plan.Items = append(plan.Items, ItemPlan{Action: "new", Line: it.line, Title: it.title, Group: it.group, Status: ip.Status,
					Description: strings.Join(it.desc, "\n"), Subtasks: toSubtaskPlans(it.subtasks)})
			case "update":
				ex := &v.tasks[existingIdx]
				if ip.Status == model.StatusDone && ex.Status != model.StatusDone {
					applyVirtualStatus(ex, model.StatusDone, now)
				}
				nextSort := int64(0)
				for _, es := range ex.Subtasks {
					if es.Sort > nextSort {
						nextSort = es.Sort
					}
				}
				for _, s := range it.subtasks {
					found := -1
					for j := range ex.Subtasks {
						if model.Normalize(ex.Subtasks[j].Title) == model.Normalize(s.title) {
							found = j
							break
						}
					}
					if found < 0 {
						nextSort += 10
						v.nextTask--
						ex.Subtasks = append(ex.Subtasks, model.Subtask{ID: v.nextTask, TaskID: ex.ID, Title: s.title, Done: s.done, Sort: nextSort})
					} else if s.done && !ex.Subtasks[found].Done {
						ex.Subtasks[found].Done = true
					}
				}
				ex.UpdatedAt = now
				plan.Items = append(plan.Items, ItemPlan{Action: "update", ExistingID: ex.ID, Line: it.line, Title: it.title, Group: it.group,
					Status: ip.Status, Description: strings.Join(it.desc, "\n"), Subtasks: toSubtaskPlans(it.subtasks)})
			}
		}
		fp.Counts = counts
		comp.Preview.Totals.New += counts.New
		comp.Preview.Totals.Update += counts.Update
		comp.Preview.Totals.Same += counts.Same
		comp.Preview.Totals.Off += counts.Off
		comp.Preview.Totals.Dup += counts.Dup
		comp.Preview.Totals.Invalid += counts.Invalid
		comp.Preview.Files = append(comp.Preview.Files, fp)
		comp.Plan.Files = append(comp.Plan.Files, plan)
	}
	comp.Preview.CanApply = comp.Preview.Totals.New+comp.Preview.Totals.Update > 0 && len(comp.Preview.Blockers) == 0
	return comp
}

func projectNameError(name string) string {
	if name == "" {
		return "新建项目名称不能为空"
	}
	if model.RuneLen(name) > model.MaxProjectRunes {
		return "新项目名称不能超过 40 个字"
	}
	return ""
}

func statusLabel(s model.Status) string {
	switch s {
	case model.StatusTodo:
		return "待办"
	case model.StatusDoing:
		return "进行中"
	case model.StatusDone:
		return "已完成"
	}
	return string(s)
}

func applyVirtualStatus(t *model.Task, status model.Status, now int64) {
	if t.Status == status {
		return
	}
	switch status {
	case model.StatusTodo:
		t.StartedAt, t.CompletedAt = 0, 0
	case model.StatusDoing:
		if t.StartedAt == 0 {
			t.StartedAt = now
		}
		t.CompletedAt = 0
	case model.StatusDone:
		if t.StartedAt == 0 {
			t.StartedAt = now
		}
		t.CompletedAt = now
	}
	t.Status = status
}

func toSubtaskPlans(items []subtaskCandidate) []SubtaskPlan {
	out := make([]SubtaskPlan, 0, len(items))
	for _, s := range items {
		out = append(out, SubtaskPlan{Title: s.title, Done: s.done})
	}
	return out
}

// Parse is a small exported wrapper useful for tests and diagnostics.
func Parse(data []byte, mode string) (title string, items []builtItem, unrec []model.Unrecognized, prose, hint, subCount, code int, err error) {
	if len(data) > model.MaxFileBytes {
		return "", nil, nil, 0, 0, 0, 0, errors.New("文件超过 2 MB")
	}
	text, _ := DecodeText(data)
	doc := tokenize(text)
	if mode != ModeParent {
		mode = ModeGroup
	}
	items, unrec, prose, hint, subCount = buildFromDoc(doc, mode)
	return firstH1(doc), items, unrec, prose, hint, subCount, doc.code, nil
}
