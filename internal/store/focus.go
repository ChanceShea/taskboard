package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"taskboard/internal/model"
)

func scanFocus(sc rowScanner) (model.FocusSession, error) {
	var s model.FocusSession
	var ended int64
	var completed int
	err := sc.Scan(&s.ID, &s.TaskID, &s.TaskTitle, &s.ProjectID, &s.ProjectName, &s.StartedAt, &ended, &s.PlannedSeconds, &s.DurationSeconds, &completed)
	s.EndedAt = ended
	s.Completed = completed != 0
	return s, err
}

func getFocusSession(ctx context.Context, q dbtx, id int64) (model.FocusSession, error) {
	s, err := scanFocus(q.QueryRowContext(ctx, `SELECT id,task_id,task_title,project_id,project_name,started_at,COALESCE(ended_at,0),planned_seconds,duration_seconds,completed FROM focus_sessions WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, model.NotFound("专注记录")
	}
	return s, err
}

// StartFocus begins a session. Only one session may be active at a time.
func (s *Store) StartFocus(taskID int64, plannedSeconds int) (model.FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if plannedSeconds < 60 || plannedSeconds > 12*3600 {
		return model.FocusSession{}, model.FieldError("invalid_focus_duration", "plannedSeconds", "专注时长需在 1 分钟到 12 小时之间")
	}
	ctx := context.Background()
	var session model.FocusSession
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM focus_sessions WHERE ended_at IS NULL`).Scan(&active); err != nil {
			return err
		}
		if active > 0 {
			return model.NewError("focus_active", "已有一次专注正在进行，请先结束它")
		}
		t, err := getTask(ctx, tx, taskID)
		if err != nil {
			return err
		}
		p, err := requireActiveProject(ctx, tx, t.ProjectID)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO focus_sessions(task_id,task_title,project_id,project_name,started_at,ended_at,planned_seconds,duration_seconds,completed)
			VALUES(?,?,?,?,?,NULL,?,0,0)`, taskID, t.Title, t.ProjectID, p.Name, s.nowMS(), plannedSeconds)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		session, err = getFocusSession(ctx, tx, id)
		return err
	})
	return session, err
}

// FinishFocus closes an active session and stores the actual elapsed seconds.
func (s *Store) FinishFocus(sessionID int64, elapsedSeconds int, completed bool) (model.FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if elapsedSeconds < 0 {
		elapsedSeconds = 0
	}
	if elapsedSeconds > 12*3600 {
		elapsedSeconds = 12 * 3600
	}
	ctx := context.Background()
	var session model.FocusSession
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		cur, err := getFocusSession(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		if cur.EndedAt != 0 {
			session = cur
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE focus_sessions SET ended_at=?,duration_seconds=?,completed=? WHERE id=?`,
			s.nowMS(), elapsedSeconds, boolInt(completed), sessionID); err != nil {
			return err
		}
		session, err = getFocusSession(ctx, tx, sessionID)
		return err
	})
	return session, err
}

// GetActiveFocus returns the running focus session, or nil when none is active.
func (s *Store) GetActiveFocus() (*model.FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	err := s.db.QueryRowContext(context.Background(), `SELECT id FROM focus_sessions WHERE ended_at IS NULL ORDER BY id DESC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	session, err := getFocusSession(context.Background(), s.db, id)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func localMidnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func (s *Store) GetFocusStats() (model.FocusStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	dayStart := localMidnight(now)
	daysSinceMonday := (int(now.Weekday()) + 6) % 7
	weekStart := dayStart.AddDate(0, 0, -daysSinceMonday)
	ctx := context.Background()
	var stats model.FocusStats
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(duration_seconds),0),count(*) FROM focus_sessions
		WHERE ended_at IS NOT NULL AND ended_at>=? AND ended_at<?`, dayStart.UnixMilli(), dayStart.AddDate(0, 0, 1).UnixMilli()).Scan(&stats.TodaySeconds, &stats.TodayCount); err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(duration_seconds),0) FROM focus_sessions
		WHERE ended_at IS NOT NULL AND ended_at>=?`, weekStart.UnixMilli()).Scan(&stats.WeekSeconds); err != nil {
		return stats, err
	}
	return stats, nil
}
