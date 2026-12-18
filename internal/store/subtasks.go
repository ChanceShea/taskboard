package store

import (
	"context"
	"database/sql"

	"taskboard/internal/model"
)

func (s *Store) AddSubtask(taskID int64, title string) (model.Subtask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	title, err := cleanSubtaskTitle(title)
	if err != nil {
		return model.Subtask{}, err
	}
	ctx := context.Background()
	var added model.Subtask
	err = withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := getTask(ctx, tx, taskID); err != nil {
			return err
		}
		var maxSort int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0) FROM subtasks WHERE task_id=?`, taskID).Scan(&maxSort); err != nil {
			return err
		}
		now := s.nowMS()
		res, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,sort) VALUES(?,?,0,?)`, taskID, title, maxSort+10)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at=?,version=version+1 WHERE id=?`, now, taskID); err != nil {
			return err
		}
		added = model.Subtask{ID: id, TaskID: taskID, Title: title, Done: false, Sort: maxSort + 10}
		s.invalidateUndoLocked(taskID)
		return nil
	})
	return added, err
}

func (s *Store) UpdateSubtask(id int64, title string, done bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	title, err := cleanSubtaskTitle(title)
	if err != nil {
		return err
	}
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		var taskID int64
		if err := tx.QueryRowContext(ctx, `SELECT task_id FROM subtasks WHERE id=?`, id).Scan(&taskID); err != nil {
			if err == sql.ErrNoRows {
				return model.NotFound("子步骤")
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE subtasks SET title=?,done=? WHERE id=?`, title, boolInt(done), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at=?,version=version+1 WHERE id=?`, s.nowMS(), taskID); err != nil {
			return err
		}
		s.invalidateUndoLocked(taskID)
		return nil
	})
}

func (s *Store) DeleteSubtask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		var taskID int64
		if err := tx.QueryRowContext(ctx, `SELECT task_id FROM subtasks WHERE id=?`, id).Scan(&taskID); err != nil {
			if err == sql.ErrNoRows {
				return model.NotFound("子步骤")
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM subtasks WHERE id=?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at=?,version=version+1 WHERE id=?`, s.nowMS(), taskID); err != nil {
			return err
		}
		s.invalidateUndoLocked(taskID)
		return nil
	})
}
