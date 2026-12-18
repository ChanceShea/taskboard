package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"taskboard/internal/model"
)

const schemaVersion = 3

type dbtx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Store owns SQLite access, backups and the in-memory undo slot.
type Store struct {
	db        *sql.DB
	path      string
	backupDir string
	mu        sync.Mutex
	now       func() time.Time
	undo      *undoRecord
}

// Open creates/migrates the database and returns a ready store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dataDir := filepath.Dir(abs)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	backupDir := filepath.Join(dataDir, "backup")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", abs)
	if err != nil {
		return nil, err
	}
	// A single connection keeps pragmas consistent and naturally serializes writes.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db, path: abs, backupDir: backupDir, now: time.Now}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON; PRAGMA journal_mode = DELETE; PRAGMA busy_timeout = 5000;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure sqlite: %w", err)
	}
	if err := s.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) ensureSchema() error {
	ctx := context.Background()
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='meta'`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return s.createSchema(ctx)
	}
	var version string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='schema_version'`).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("database has no schema_version")
	}
	if err != nil {
		return err
	}
	if version == "1" {
		if err := s.migrateV1ToV2(ctx); err != nil {
			return fmt.Errorf("migrate database to v2: %w", err)
		}
		version = "2"
	}
	if version == "2" {
		if err := s.migrateV2ToV3(ctx); err != nil {
			return fmt.Errorf("migrate database to v3: %w", err)
		}
		version = "3"
	}
	if version != fmt.Sprint(schemaVersion) {
		return fmt.Errorf("unsupported schema_version %q (this version supports %d)", version, schemaVersion)
	}
	return nil
}

func (s *Store) createSchema(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statements := []string{
		`CREATE TABLE meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE projects (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			name_key TEXT NOT NULL,
			color TEXT NOT NULL,
			icon TEXT NOT NULL DEFAULT '',
			archived INTEGER NOT NULL DEFAULT 0,
			sort INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE UNIQUE INDEX projects_active_name ON projects(name_key) WHERE archived = 0`,
		`CREATE TABLE tasks (
			id INTEGER PRIMARY KEY,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL CHECK (status IN ('todo','doing','done')),
			group_name TEXT NOT NULL DEFAULT '',
			sort INTEGER NOT NULL,
			source_type TEXT NOT NULL DEFAULT 'manual' CHECK (source_type IN ('manual','import')),
			source_file TEXT,
			source_line INTEGER,
			source_at INTEGER,
			assignee TEXT NOT NULL DEFAULT 'me',
			created_at INTEGER NOT NULL,
			started_at INTEGER,
			completed_at INTEGER,
			updated_at INTEGER NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			due_at INTEGER,
			remind_at INTEGER,
			priority TEXT NOT NULL DEFAULT 'none',
			recurrence TEXT NOT NULL DEFAULT '',
			deleted_at INTEGER,
			recurrence_parent_id INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX tasks_board ON tasks(status, sort, id)`,
		`CREATE INDEX tasks_project ON tasks(project_id, status, sort)`,
		`CREATE INDEX tasks_done ON tasks(status, completed_at DESC, id DESC)`,
		`CREATE TABLE subtasks (
			id INTEGER PRIMARY KEY,
			task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			done INTEGER NOT NULL DEFAULT 0,
			sort INTEGER NOT NULL
		)`,
		`CREATE INDEX subtasks_task ON subtasks(task_id, sort, id)`,
		`CREATE TABLE focus_sessions (
			id INTEGER PRIMARY KEY,
			task_id INTEGER NOT NULL,
			task_title TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL DEFAULT '',
			started_at INTEGER NOT NULL,
			ended_at INTEGER,
			planned_seconds INTEGER NOT NULL,
			duration_seconds INTEGER NOT NULL DEFAULT 0,
			completed INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX focus_sessions_started ON focus_sessions(started_at DESC, id DESC)`,
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES
		('schema_version',?),('project_color_seq','0'),('last_auto_backup',''),
		('demo_seeded','0'),('theme','paper'),('sound_enabled','0'),('onboarding_done','0')`, schemaVersion); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrateV1ToV2(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `ALTER TABLE projects ADD COLUMN icon TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE meta SET value='2' WHERE key='schema_version'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO meta(key,value) VALUES
		('theme','paper'),('sound_enabled','0'),('onboarding_done','0')`); err != nil {
		return err
	}
	// Existing prototype demo projects receive their matching icons once.
	for name, icon := range map[string]string{
		"任务看板开发": "🧭", "官网改版": "🌐", "个人事务": "🌿", "去年的旧项目": "🗂️",
	} {
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET icon=? WHERE name=? AND icon='' AND EXISTS(SELECT 1 FROM meta WHERE key='demo_seeded' AND value='1')`, icon, name); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) migrateV2ToV3(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`ALTER TABLE tasks ADD COLUMN due_at INTEGER`,
		`ALTER TABLE tasks ADD COLUMN remind_at INTEGER`,
		`ALTER TABLE tasks ADD COLUMN priority TEXT NOT NULL DEFAULT 'none'`,
		`ALTER TABLE tasks ADD COLUMN recurrence TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN deleted_at INTEGER`,
		`ALTER TABLE tasks ADD COLUMN recurrence_parent_id INTEGER NOT NULL DEFAULT 0`,
		`CREATE TABLE focus_sessions (
			id INTEGER PRIMARY KEY,
			task_id INTEGER NOT NULL,
			task_title TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL DEFAULT '',
			started_at INTEGER NOT NULL,
			ended_at INTEGER,
			planned_seconds INTEGER NOT NULL,
			duration_seconds INTEGER NOT NULL DEFAULT 0,
			completed INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX focus_sessions_started ON focus_sessions(started_at DESC, id DESC)`,
		`UPDATE meta SET value='3' WHERE key='schema_version'`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Close releases the SQLite handle.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.undo = nil
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) nowMS() int64 { return s.now().UnixMilli() }

func mapConstraint(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed: projects") {
		return model.ErrNameConflict
	}
	if strings.Contains(msg, "FOREIGN KEY constraint failed") {
		return model.NewError("invalid_reference", "引用的内容不存在或不可用")
	}
	return err
}

func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return mapConstraint(err)
	}
	return mapConstraint(tx.Commit())
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Store) invalidateUndoLocked(taskID int64) {
	if s.undo != nil && s.undo.taskID == taskID {
		s.undo = nil
	}
}
