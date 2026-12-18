package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"taskboard/internal/mdimport"
	"taskboard/internal/model"
)

func snapshotForImport(ctx context.Context, q dbtx) (mdimport.ExistingState, error) {
	projects, err := listProjects(ctx, q)
	if err != nil {
		return mdimport.ExistingState{}, err
	}
	tasks, err := listTasks(ctx, q, 0)
	if err != nil {
		return mdimport.ExistingState{}, err
	}
	return mdimport.ExistingState{Projects: projects, Tasks: tasks}, nil
}

// PreviewImport never writes data.
func (s *Store) PreviewImport(files []model.ImportFile, opts []model.FileOptions, picks []model.ItemPick) (model.Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	state, err := snapshotForImport(ctx, s.db)
	if err != nil {
		return model.Preview{}, err
	}
	comp := mdimport.Compile(files, opts, picks, state, s.nowMS())
	return comp.Preview, nil
}

func createProjectTx(ctx context.Context, tx *sql.Tx, name string, now int64) (model.Project, error) {
	var seq int64
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, model.ColorSeqMetaKey).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.Project{}, err
	}
	seq, _ = strconv.ParseInt(raw, 10, 64)
	color := model.ProjectColors[int(seq%int64(len(model.ProjectColors)))]
	var sort int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0)+1 FROM projects`).Scan(&sort); err != nil {
		return model.Project{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO projects(name,name_key,color,icon,archived,sort,created_at,updated_at)
		VALUES(?,?,?,'📌',0,?,?,?)`, name, model.Normalize(name), color, sort, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return model.Project{}, model.ErrNameConflict
		}
		return model.Project{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		model.ColorSeqMetaKey, strconv.FormatInt(seq+1, 10)); err != nil {
		return model.Project{}, err
	}
	return model.Project{ID: id, Name: name, Color: color, Icon: "📌", Sort: sort, CreatedAt: now, UpdatedAt: now}, nil
}

func nextTaskSort(ctx context.Context, tx *sql.Tx, status model.Status) (int64, error) {
	if status == model.StatusDone {
		return 0, nil
	}
	var maxSort int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0) FROM tasks WHERE status=?`, string(status)).Scan(&maxSort); err != nil {
		return 0, err
	}
	return maxSort + 10, nil
}

func insertImportedSubtasks(ctx context.Context, tx *sql.Tx, taskID int64, subtasks []mdimport.SubtaskPlan) error {
	for i, sub := range subtasks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,sort) VALUES(?,?,?,?)`,
			taskID, sub.Title, boolInt(sub.Done), int64(i+1)*10); err != nil {
			return err
		}
	}
	return nil
}

// ApplyImport recomputes against the current database inside one transaction.
func (s *Store) ApplyImport(files []model.ImportFile, opts []model.FileOptions, picks []model.ItemPick) (model.ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	result := model.ImportResult{Files: make([]model.ImportFileResult, 0, len(files)), TouchedTaskIDs: make([]int64, 0)}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	state, err := snapshotForImport(ctx, tx)
	if err != nil {
		return result, err
	}
	now := s.nowMS()
	comp := mdimport.Compile(files, opts, picks, state, now)
	if !comp.Preview.CanApply {
		if len(comp.Preview.Blockers) > 0 {
			return result, model.FieldError("import_blocked", "target", comp.Preview.Blockers[0])
		}
		return result, model.NewError("nothing_to_import", "没有新增或更新可以导入")
	}
	projectIDs := map[int64]int64{}
	for fi, fp := range comp.Plan.Files {
		fr := model.ImportFileResult{Name: fp.Name}
		pv := comp.Preview.Files[fi]
		fr.Same, fr.Off, fr.Dup, fr.Invalid = pv.Counts.Same, pv.Counts.Off, pv.Counts.Dup, pv.Counts.Invalid
		if fp.Error != "" {
			fr.Error = fp.Error
			result.Files = append(result.Files, fr)
			continue
		}
		targetID, ok := projectIDs[fp.TargetKey]
		if !ok {
			if fp.TargetKey > 0 {
				targetID = fp.TargetKey
			} else if fp.CreateProject {
				p, err := createProjectTx(ctx, tx, fp.TargetName, now)
				if err != nil {
					return result, mapConstraint(err)
				}
				targetID = p.ID
				fr.Created = true
			} else {
				return result, model.NewError("import_target_missing", "导入目标项目不存在")
			}
			projectIDs[fp.TargetKey] = targetID
		}
		p, err := getProject(ctx, tx, targetID)
		if err != nil {
			return result, err
		}
		fr.Project = p.Name
		for _, item := range fp.Items {
			switch item.Action {
			case "new":
				sort, err := nextTaskSort(ctx, tx, item.Status)
				if err != nil {
					return result, err
				}
				started, completed := any(nil), any(nil)
				if item.Status != model.StatusTodo {
					started = now
				}
				if item.Status == model.StatusDone {
					completed = now
				}
				res, err := tx.ExecContext(ctx, `INSERT INTO tasks(project_id,title,description,status,group_name,sort,
					source_type,source_file,source_line,source_at,assignee,created_at,started_at,completed_at,updated_at,version)
					VALUES(?,?,?,?,?,?,'import',?,?,?,'me',?,?,?,?,1)`,
					targetID, item.Title, item.Description, string(item.Status), item.Group, sort,
					fp.Name, item.Line, now, now, started, completed, now)
				if err != nil {
					return result, err
				}
				id, _ := res.LastInsertId()
				if err := insertImportedSubtasks(ctx, tx, id, item.Subtasks); err != nil {
					return result, err
				}
				fr.New++
				result.TouchedTaskIDs = append(result.TouchedTaskIDs, id)
			case "update":
				ex, err := getTask(ctx, tx, item.ExistingID)
				if err != nil {
					return result, err
				}
				becameDone := item.Status == model.StatusDone && ex.Status != model.StatusDone
				if becameDone {
					applyStatus(&ex, model.StatusDone, now)
				}
				var nextSort int64
				for _, es := range ex.Subtasks {
					if es.Sort > nextSort {
						nextSort = es.Sort
					}
				}
				for _, sub := range item.Subtasks {
					found := -1
					for j := range ex.Subtasks {
						if model.Normalize(ex.Subtasks[j].Title) == model.Normalize(sub.Title) {
							found = j
							break
						}
					}
					if found < 0 {
						nextSort += 10
						if _, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,sort) VALUES(?,?,?,?)`,
							ex.ID, sub.Title, boolInt(sub.Done), nextSort); err != nil {
							return result, err
						}
					} else if sub.Done && !ex.Subtasks[found].Done {
						if _, err := tx.ExecContext(ctx, `UPDATE subtasks SET done=1 WHERE id=?`, ex.Subtasks[found].ID); err != nil {
							return result, err
						}
					}
				}
				ex.UpdatedAt = now
				ex.Version++
				if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status=?,started_at=?,completed_at=?,updated_at=?,version=? WHERE id=?`,
					string(ex.Status), nullTime(ex.StartedAt), nullTime(ex.CompletedAt), ex.UpdatedAt, ex.Version, ex.ID); err != nil {
					return result, err
				}
				fr.Update++
				result.TouchedTaskIDs = append(result.TouchedTaskIDs, ex.ID)
				if becameDone && ex.Recurrence != "" {
					if next, err := generateNextRecurring(ctx, tx, ex, now); err != nil {
						return result, err
					} else if next.ID != 0 {
						result.TouchedTaskIDs = append(result.TouchedTaskIDs, next.ID)
					}
				}
				s.invalidateUndoLocked(ex.ID)
			}
		}
		result.Files = append(result.Files, fr)
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	committed = true
	return result, nil
}
