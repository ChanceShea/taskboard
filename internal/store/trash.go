package store

import (
	"context"
	"database/sql"
	"errors"

	"taskboard/internal/model"
)

func getTaskAny(ctx context.Context, q dbtx, id int64) (model.Task, error) {
	t, err := scanTask(q.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, model.NotFound("任务")
	}
	if err != nil {
		return t, err
	}
	subs, err := listSubtasks(ctx, q, id)
	if err != nil {
		return t, err
	}
	t.Subtasks = subs
	return t, nil
}

// ListTrash returns soft-deleted tasks, newest deletion first.
func (s *Store) ListTrash() ([]model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	rows, err := s.db.QueryContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	list := make([]model.Task, 0)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		subs, err := listSubtasks(ctx, s.db, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Subtasks = subs
	}
	return list, nil
}

func (s *Store) RestoreTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		t, err := getTaskAny(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.DeletedAt == 0 {
			return nil
		}
		if _, err := requireActiveProject(ctx, tx, t.ProjectID); err != nil {
			return model.FieldError("project_archived", "projectId", "任务所属项目已归档，请先恢复项目")
		}
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET deleted_at=NULL,updated_at=?,version=version+1 WHERE id=?`, s.nowMS(), id)
		if err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) DeleteTaskPermanently(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		var deleted sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM tasks WHERE id=?`, id).Scan(&deleted); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.NotFound("任务")
			}
			return err
		}
		if !deleted.Valid {
			return model.FieldError("task_not_in_trash", "id", "只能彻底删除回收站里的任务")
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id=?`, id)
		if err != nil {
			return err
		}
		s.invalidateUndoLocked(id)
		return nil
	})
}

func (s *Store) EmptyTrash() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(context.Background(), `DELETE FROM tasks WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
