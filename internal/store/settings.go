package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"taskboard/internal/model"
)

var validThemes = map[string]bool{"paper": true, "night": true, "mint": true}

func readMetaString(q dbtx, key, fallback string) string {
	var v string
	if err := q.QueryRowContext(context.Background(), `SELECT value FROM meta WHERE key=?`, key).Scan(&v); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fallback
		}
		return fallback
	}
	return v
}

func (s *Store) settingsLocked() model.Settings {
	ctx := context.Background()
	out := model.Settings{
		Theme:          readMetaString(s.db, "theme", "paper"),
		SoundEnabled:   readMetaString(s.db, "sound_enabled", "0") == "1",
		OnboardingDone: readMetaString(s.db, "onboarding_done", "0") == "1",
	}
	if !validThemes[out.Theme] {
		out.Theme = "paper"
	}
	date := readMetaString(s.db, "focus_date", "")
	id, _ := strconv.ParseInt(readMetaString(s.db, "focus_task_id", "0"), 10, 64)
	if date == s.now().Format("2006-01-02") && id > 0 {
		var count int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM tasks t JOIN projects p ON p.id=t.project_id
			WHERE t.id=? AND p.archived=0 AND t.deleted_at IS NULL`, id).Scan(&count); err == nil && count > 0 {
			out.FocusTaskID, out.FocusDate = id, date
		}
	}
	return out
}

func (s *Store) GetSettings() (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settingsLocked(), nil
}

func (s *Store) UpdatePreferences(theme string, soundEnabled bool) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validThemes[theme] {
		return model.Settings{}, model.FieldError("invalid_theme", "theme", "主题不在可选范围内")
	}
	ctx := context.Background()
	sound := "0"
	if soundEnabled {
		sound = "1"
	}
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('theme',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, theme); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('sound_enabled',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, sound)
		return err
	})
	if err != nil {
		return model.Settings{}, err
	}
	return s.settingsLocked(), nil
}

func (s *Store) SetOnboardingDone(done bool) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value := "0"
	if done {
		value = "1"
	}
	_, err := s.db.ExecContext(context.Background(), `INSERT INTO meta(key,value) VALUES('onboarding_done',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, value)
	if err != nil {
		return model.Settings{}, err
	}
	return s.settingsLocked(), nil
}

// SetTodayFocus pins a task for the current local calendar day. Zero clears it.
func (s *Store) SetTodayFocus(taskID int64) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	date := s.now().Format("2006-01-02")
	if taskID > 0 {
		t, err := getTask(ctx, s.db, taskID)
		if err != nil {
			return model.Settings{}, err
		}
		if _, err := requireActiveProject(ctx, s.db, t.ProjectID); err != nil {
			return model.Settings{}, err
		}
		if t.DeletedAt != 0 {
			return model.Settings{}, model.NotFound("任务")
		}
		if t.Status == model.StatusDone {
			return model.Settings{}, model.FieldError("task_done", "taskId", "已完成的任务不能设为今日焦点")
		}
	}
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		for k, v := range map[string]string{"focus_task_id": strconv.FormatInt(taskID, 10), "focus_date": date} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return model.Settings{}, err
	}
	return s.settingsLocked(), nil
}
