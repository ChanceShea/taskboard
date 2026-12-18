package store

import (
	"context"
	"database/sql"
	"time"

	"taskboard/internal/model"
)

func nextOccurrence(base time.Time, rule string) time.Time {
	switch rule {
	case "daily":
		return base.AddDate(0, 0, 1)
	case "weekdays":
		next := base.AddDate(0, 0, 1)
		for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
			next = next.AddDate(0, 0, 1)
		}
		return next
	case "weekly":
		return base.AddDate(0, 0, 7)
	case "monthly":
		y, m, d := base.Date()
		loc := base.Location()
		lastDay := time.Date(y, m+2, 0, 0, 0, 0, 0, loc).Day()
		if d > lastDay {
			d = lastDay
		}
		return time.Date(y, m+1, d, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), loc)
	}
	return base
}

func nextRecurringDue(task model.Task, rule string, now int64) int64 {
	nowTime := time.UnixMilli(now).In(time.Local)
	base := nowTime
	if task.DueAt > 0 {
		base = time.UnixMilli(task.DueAt).In(time.Local)
	}
	next := base
	for i := 0; i < 5000; i++ {
		next = nextOccurrence(next, rule)
		if next.After(nowTime) {
			return next.UnixMilli()
		}
	}
	return next.UnixMilli()
}

// generateNextRecurring creates the next todo occurrence after a recurring
// task is completed. The caller is responsible for the surrounding transaction.
func generateNextRecurring(ctx context.Context, tx *sql.Tx, completed model.Task, now int64) (model.Task, error) {
	if completed.Recurrence == "" || !validRecurrence(completed.Recurrence) {
		return model.Task{}, nil
	}
	due := nextRecurringDue(completed, completed.Recurrence, now)
	var remind any
	if completed.RemindAt > 0 && completed.DueAt > 0 && completed.RemindAt <= completed.DueAt {
		offset := completed.DueAt - completed.RemindAt
		if value := due - offset; value > 0 {
			remind = value
		}
	}
	var maxSort int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0) FROM tasks WHERE status='todo'`).Scan(&maxSort); err != nil {
		return model.Task{}, err
	}
	priority := completed.Priority
	if priority == "" {
		priority = "none"
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO tasks(project_id,title,description,status,group_name,sort,
		source_type,assignee,created_at,started_at,completed_at,updated_at,version,
		due_at,remind_at,priority,recurrence,recurrence_parent_id)
		VALUES(?,?,?,'todo',?,?,'manual','me',?,NULL,NULL,?,1,?,?,?,?,?)`,
		completed.ProjectID, completed.Title, completed.Description, completed.Group, maxSort+10,
		now, now, due, remind, priority, completed.Recurrence, completed.ID)
	if err != nil {
		return model.Task{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.Task{}, err
	}
	for i, sub := range completed.Subtasks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,sort) VALUES(?,?,0,?)`,
			id, sub.Title, int64(i+1)*10); err != nil {
			return model.Task{}, err
		}
	}
	return getTask(ctx, tx, id)
}
