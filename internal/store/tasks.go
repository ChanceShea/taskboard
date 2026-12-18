package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"taskboard/internal/model"
)

const taskColumns = `id,project_id,title,description,status,group_name,sort,
	source_type,COALESCE(source_file,''),COALESCE(source_line,0),COALESCE(source_at,0),
	assignee,created_at,COALESCE(started_at,0),COALESCE(completed_at,0),updated_at,version,
	COALESCE(due_at,0),COALESCE(remind_at,0),priority,recurrence,COALESCE(deleted_at,0),COALESCE(recurrence_parent_id,0)`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(sc rowScanner) (model.Task, error) {
	var t model.Task
	var status string
	err := sc.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &status, &t.Group, &t.Sort,
		&t.SourceType, &t.SourceFile, &t.SourceLine, &t.SourceAt, &t.Assignee,
		&t.CreatedAt, &t.StartedAt, &t.CompletedAt, &t.UpdatedAt, &t.Version,
		&t.DueAt, &t.RemindAt, &t.Priority, &t.Recurrence, &t.DeletedAt, &t.RecurrenceParentID)
	t.Status = model.Status(status)
	t.Subtasks = make([]model.Subtask, 0)
	return t, err
}

func listSubtasks(ctx context.Context, q dbtx, taskID int64) ([]model.Subtask, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,task_id,title,done,sort FROM subtasks WHERE task_id=? ORDER BY sort ASC,id ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Subtask, 0)
	for rows.Next() {
		var st model.Subtask
		var done int
		if err := rows.Scan(&st.ID, &st.TaskID, &st.Title, &done, &st.Sort); err != nil {
			return nil, err
		}
		st.Done = done != 0
		items = append(items, st)
	}
	return items, rows.Err()
}

func getTask(ctx context.Context, q dbtx, id int64) (model.Task, error) {
	t, err := scanTask(q.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, model.NotFound("任务")
	}
	if err != nil {
		return t, err
	}
	if t.DeletedAt != 0 {
		return t, model.NotFound("任务")
	}
	subs, err := listSubtasks(ctx, q, id)
	if err != nil {
		return t, err
	}
	t.Subtasks = subs
	return t, nil
}

func listTasks(ctx context.Context, q dbtx, projectID int64) ([]model.Task, error) {
	base := `SELECT ` + taskColumns + ` FROM tasks t`
	where := ` WHERE t.deleted_at IS NULL AND t.project_id IN (SELECT id FROM projects WHERE archived=0)`
	args := []any{}
	if projectID != 0 {
		base = `SELECT ` + taskColumns + ` FROM tasks t`
		where = ` WHERE t.deleted_at IS NULL AND t.project_id=?`
		args = append(args, projectID)
	}
	order := ` ORDER BY CASE t.status WHEN 'todo' THEN 0 WHEN 'doing' THEN 1 ELSE 2 END,
		CASE WHEN t.status='done' THEN t.completed_at ELSE 0 END DESC,
		CASE WHEN t.status='done' THEN t.id ELSE 0 END DESC,
		CASE WHEN t.status='done' THEN 0 ELSE t.sort END ASC, t.id ASC`
	rows, err := q.QueryContext(ctx, base+where+order, args...)
	if err != nil {
		return nil, err
	}
	tasks := make([]model.Task, 0)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range tasks {
		subs, err := listSubtasks(ctx, q, tasks[i].ID)
		if err != nil {
			return nil, err
		}
		tasks[i].Subtasks = subs
	}
	return tasks, nil
}

func (s *Store) ListTasks(projectID int64) ([]model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return listTasks(context.Background(), s.db, projectID)
}

func (s *Store) GetTask(id int64) (model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return getTask(context.Background(), s.db, id)
}

func requireActiveProject(ctx context.Context, q dbtx, projectID int64) (model.Project, error) {
	p, err := getProject(ctx, q, projectID)
	if err != nil {
		return p, err
	}
	if p.Archived {
		return p, model.FieldError("project_archived", "projectId", "不能把任务放到已归档的项目里")
	}
	return p, nil
}

func (s *Store) CreateTask(in model.NewTask) (model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	title, err := cleanTitle(in.Title)
	if err != nil {
		return model.Task{}, err
	}
	group, err := cleanGroup(in.Group)
	if err != nil {
		return model.Task{}, err
	}
	ctx := context.Background()
	var created model.Task
	err = withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := requireActiveProject(ctx, tx, in.ProjectID); err != nil {
			return err
		}
		now := s.nowMS()
		var maxSort int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0) FROM tasks WHERE status='todo'`).Scan(&maxSort); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO tasks(project_id,title,description,status,group_name,sort,source_type,
			assignee,created_at,started_at,completed_at,updated_at,version) VALUES(?,?,'','todo',?,?,'manual','me',?,NULL,NULL,?,1)`,
			in.ProjectID, title, group, maxSort+10, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		created, err = getTask(ctx, tx, id)
		return err
	})
	return created, err
}

func (s *Store) UpdateTask(id int64, p model.TaskPatch) (model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	var updated model.Task
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		changed := false
		if p.Title != nil {
			title, err := cleanTitle(*p.Title)
			if err != nil {
				return err
			}
			if title != t.Title {
				t.Title, changed = title, true
			}
		}
		if p.Description != nil {
			if len(*p.Description) > model.MaxDescription {
				return model.FieldError("description_too_long", "description", "说明内容过长")
			}
			if *p.Description != t.Description {
				t.Description, changed = *p.Description, true
			}
		}
		if p.Group != nil {
			group, err := cleanGroup(*p.Group)
			if err != nil {
				return err
			}
			if group != t.Group {
				t.Group, changed = group, true
			}
		}
		if p.ProjectID != nil && *p.ProjectID != t.ProjectID {
			if _, err := requireActiveProject(ctx, tx, *p.ProjectID); err != nil {
				return err
			}
			t.ProjectID, changed = *p.ProjectID, true
		}
		if p.DueAt != nil {
			if *p.DueAt < 0 {
				return model.FieldError("invalid_due", "dueAt", "截止时间不正确")
			}
			if *p.DueAt != t.DueAt {
				t.DueAt, changed = *p.DueAt, true
			}
		}
		if p.RemindAt != nil {
			if *p.RemindAt < 0 {
				return model.FieldError("invalid_reminder", "remindAt", "提醒时间不正确")
			}
			if *p.RemindAt != t.RemindAt {
				t.RemindAt, changed = *p.RemindAt, true
			}
		}
		if p.Priority != nil {
			if !validPriority(*p.Priority) {
				return model.FieldError("invalid_priority", "priority", "优先级不在可选范围内")
			}
			if *p.Priority != t.Priority {
				t.Priority, changed = *p.Priority, true
			}
		}
		if p.Recurrence != nil {
			if !validRecurrence(*p.Recurrence) {
				return model.FieldError("invalid_recurrence", "recurrence", "重复规则不在可选范围内")
			}
			if *p.Recurrence != t.Recurrence {
				t.Recurrence, changed = *p.Recurrence, true
			}
		}
		if !changed {
			updated = t
			return nil
		}
		t.UpdatedAt = s.nowMS()
		t.Version++
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET project_id=?,title=?,description=?,group_name=?,
			due_at=?,remind_at=?,priority=?,recurrence=?,updated_at=?,version=? WHERE id=?`,
			t.ProjectID, t.Title, t.Description, t.Group, nullTime(t.DueAt), nullTime(t.RemindAt), t.Priority, t.Recurrence, t.UpdatedAt, t.Version, t.ID)
		if err != nil {
			return err
		}
		s.invalidateUndoLocked(t.ID)
		updated = t
		return nil
	})
	if err != nil {
		return model.Task{}, err
	}
	return updated, nil
}

// applyStatus changes state and timestamps. version bump is always applied;
// updatedAt is bumped here for SetStatus/MoveTask and preserved on undo.
func applyStatus(t *model.Task, status model.Status, now int64) {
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

func nullTime(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

type taskOrder struct {
	id   int64
	sort int64
}

func orderedColumn(ctx context.Context, q dbtx, status model.Status, excludeID int64) ([]taskOrder, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,sort FROM tasks WHERE status=? AND id<>? ORDER BY sort ASC,id ASC`, string(status), excludeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]taskOrder, 0)
	for rows.Next() {
		var e taskOrder
		if err := rows.Scan(&e.id, &e.sort); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func renumberColumn(ctx context.Context, q dbtx, list []taskOrder) error {
	for i := range list {
		list[i].sort = int64(i+1) * 10
		if _, err := q.ExecContext(ctx, `UPDATE tasks SET sort=? WHERE id=?`, list[i].sort, list[i].id); err != nil {
			return err
		}
	}
	return nil
}

func newUndoToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Store) SetStatus(id int64, status model.Status) (model.StatusChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !model.ValidStatus(status) {
		return model.StatusChange{}, model.FieldError("invalid_status", "status", "任务状态不正确")
	}
	ctx := context.Background()
	var result model.StatusChange
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.Status == status {
			result.Task, result.UndoToken = t, ""
			return nil
		}
		now := s.nowMS()
		prev := t
		prevIndex := -1
		if t.Status != model.StatusDone {
			var index int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE status=? AND (sort<? OR (sort=? AND id<?))`,
				string(t.Status), t.Sort, t.Sort, t.ID).Scan(&index); err != nil {
				return err
			}
			prevIndex = index
		}
		applyStatus(&t, status, now)
		t.UpdatedAt = now
		t.Version++
		if status != model.StatusDone {
			var minSort sql.NullInt64
			if err := tx.QueryRowContext(ctx, `SELECT MIN(sort) FROM tasks WHERE status=? AND id<>?`, string(status), id).Scan(&minSort); err != nil {
				return err
			}
			if minSort.Valid {
				t.Sort = minSort.Int64 - 10
			} else {
				t.Sort = -10
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE tasks SET status=?,started_at=?,completed_at=?,sort=?,updated_at=?,version=? WHERE id=? AND version=?`,
			string(t.Status), nullTime(t.StartedAt), nullTime(t.CompletedAt), t.Sort, t.UpdatedAt, t.Version, t.ID, prev.Version)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return model.ErrUndoInvalid
		}
		generatedID := int64(0)
		nextDue := int64(0)
		if t.Status == model.StatusDone && prev.Status != model.StatusDone && t.Recurrence != "" {
			next, err := generateNextRecurring(ctx, tx, t, now)
			if err != nil {
				return err
			}
			generatedID = next.ID
			nextDue = next.DueAt
		}
		token, err := newUndoToken()
		if err != nil {
			return err
		}
		var leftID, rightID int64
		if prevIndex >= 0 {
			ordered, err := orderedColumn(ctx, tx, prev.Status, id)
			if err != nil {
				return err
			}
			if prevIndex > 0 && prevIndex-1 < len(ordered) {
				leftID = ordered[prevIndex-1].id
			}
			if prevIndex >= 0 && prevIndex < len(ordered) {
				rightID = ordered[prevIndex].id
			}
		}
		s.undo = &undoRecord{
			token: token, taskID: id, previous: prev, prevIndex: prevIndex,
			leftID: leftID, rightID: rightID, afterVersion: t.Version, afterStatus: t.Status, createdAt: now,
			generatedTaskID: generatedID,
		}
		result.Task, err = getTask(ctx, tx, id)
		result.UndoToken = token
		result.NextTaskID, result.NextDueAt = generatedID, nextDue
		return err
	})
	if err != nil {
		return model.StatusChange{}, err
	}
	return result, nil
}

func (s *Store) UndoStatus(token string) (model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	if s.undo == nil {
		return model.Task{}, model.ErrUndoExpired
	}
	rec := s.undo
	if token == "" || token != rec.token {
		return model.Task{}, model.ErrUndoInvalid
	}
	now := s.nowMS()
	if now-rec.createdAt > int64(5*time.Second/time.Millisecond) {
		s.undo = nil
		return model.Task{}, model.ErrUndoExpired
	}
	var updated model.Task
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		cur, err := getTask(ctx, tx, rec.taskID)
		if err != nil {
			return model.ErrUndoInvalid
		}
		if cur.Version != rec.afterVersion || cur.Status != rec.afterStatus {
			return model.ErrUndoInvalid
		}
		prev := rec.previous
		if rec.generatedTaskID != 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id=?`, rec.generatedTaskID); err != nil {
				return err
			}
		}
		nextVersion := cur.Version + 1
		prev.Version = nextVersion
		if prev.Status == model.StatusTodo || prev.Status == model.StatusDoing {
			ordered, err := orderedColumn(ctx, tx, prev.Status, prev.ID)
			if err != nil {
				return err
			}
			idx := rec.prevIndex
			if idx >= 0 && rec.leftID != 0 {
				for i := range ordered {
					if ordered[i].id == rec.leftID {
						idx = i + 1
						break
					}
				}
			} else if idx >= 0 && rec.rightID != 0 {
				for i := range ordered {
					if ordered[i].id == rec.rightID {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				idx = 0
			}
			if idx > len(ordered) {
				idx = len(ordered)
			}
			ordered = append(ordered, taskOrder{})
			copy(ordered[idx+1:], ordered[idx:])
			ordered[idx] = taskOrder{id: prev.ID}
			if err := renumberColumn(ctx, tx, ordered); err != nil {
				return err
			}
			prev.Sort = ordered[idx].sort
		}
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET status=?,started_at=?,completed_at=?,sort=?,updated_at=?,version=? WHERE id=?`,
			string(prev.Status), nullTime(prev.StartedAt), nullTime(prev.CompletedAt), prev.Sort, prev.UpdatedAt, nextVersion, prev.ID)
		if err != nil {
			return err
		}
		updated, err = getTask(ctx, tx, prev.ID)
		return err
	})
	if err != nil {
		if errors.Is(err, model.ErrUndoInvalid) {
			s.undo = nil
		}
		return model.Task{}, err
	}
	s.undo = nil
	return updated, nil
}

func (s *Store) MoveTask(id int64, status model.Status, beforeID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !model.ValidStatus(status) {
		return model.FieldError("invalid_status", "status", "任务状态不正确")
	}
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		t, err := getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		if status == model.StatusDone {
			if t.Status == model.StatusDone {
				return nil
			}
			now := s.nowMS()
			applyStatus(&t, status, now)
			t.UpdatedAt = now
			t.Version++
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status=?,started_at=?,completed_at=?,updated_at=?,version=? WHERE id=?`,
				string(t.Status), nullTime(t.StartedAt), nullTime(t.CompletedAt), t.UpdatedAt, t.Version, t.ID); err != nil {
				return err
			}
			if t.Recurrence != "" {
				if _, err := generateNextRecurring(ctx, tx, t, now); err != nil {
					return err
				}
			}
			s.invalidateUndoLocked(t.ID)
			return nil
		}
		now := s.nowMS()
		applyStatus(&t, status, now)
		t.UpdatedAt = now
		t.Version++
		ordered, err := orderedColumn(ctx, tx, status, t.ID)
		if err != nil {
			return err
		}
		insertAt := len(ordered)
		if beforeID != 0 {
			for i := range ordered {
				if ordered[i].id == beforeID {
					insertAt = i
					break
				}
			}
		}
		ordered = append(ordered, taskOrder{})
		copy(ordered[insertAt+1:], ordered[insertAt:])
		ordered[insertAt] = taskOrder{id: t.ID}
		if err := renumberColumn(ctx, tx, ordered); err != nil {
			return err
		}
		t.Sort = ordered[insertAt].sort
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status=?,started_at=?,completed_at=?,sort=?,updated_at=?,version=? WHERE id=?`,
			string(t.Status), nullTime(t.StartedAt), nullTime(t.CompletedAt), t.Sort, t.UpdatedAt, t.Version, t.ID); err != nil {
			return err
		}
		s.invalidateUndoLocked(t.ID)
		return nil
	})
}

func (s *Store) DeleteTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		now := s.nowMS()
		res, err := tx.ExecContext(ctx, `UPDATE tasks SET deleted_at=?,updated_at=?,version=version+1 WHERE id=? AND deleted_at IS NULL`, now, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return model.NotFound("任务")
		}
		s.invalidateUndoLocked(id)
		return nil
	})
}

func validPriority(p string) bool {
	return p == "none" || p == "low" || p == "medium" || p == "high"
}

func validRecurrence(r string) bool {
	return r == "" || r == "daily" || r == "weekdays" || r == "weekly" || r == "monthly"
}

func cleanTitle(s string) (string, error) {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", model.FieldError("invalid_title", "title", "任务标题不能为空")
	}
	if len([]rune(s)) > model.MaxTitleRunes {
		return "", model.FieldError("title_too_long", "title", "任务标题最多 200 个字")
	}
	return s, nil
}

func cleanSubtaskTitle(s string) (string, error) {
	s, err := cleanTitle(s)
	if err != nil {
		if ke, ok := err.(*model.KindError); ok {
			return "", model.FieldError(ke.Code, "title", strings.Replace(ke.Message, "任务标题", "子步骤标题", 1))
		}
		return "", err
	}
	return s, nil
}

func cleanGroup(s string) (string, error) {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if len([]rune(s)) > model.MaxGroupRunes {
		return "", model.FieldError("group_too_long", "group", "分组最多 30 个字")
	}
	return s, nil
}
