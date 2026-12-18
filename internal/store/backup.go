package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"taskboard/internal/model"
)

var backupKinds = []string{"auto", "manual", "pre-restore"}

func (s *Store) DataInfo() model.DataInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return model.DataInfo{DataDir: filepath.Dir(s.path), DatabasePath: s.path, BackupDir: s.backupDir}
}

func kindFromName(name string) string {
	for _, k := range backupKinds {
		if strings.HasPrefix(name, k+"-") && strings.HasSuffix(strings.ToLower(name), ".db") {
			return k
		}
	}
	return ""
}

func backupTime(name, kind string, fallback time.Time) int64 {
	rest := strings.TrimPrefix(name, kind+"-")
	if len(rest) >= 15 {
		if t, err := time.ParseInLocation("20060102-150405", rest[:15], time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return fallback.UnixMilli()
}

func (s *Store) listBackupsLocked() ([]model.Backup, error) {
	entries, err := os.ReadDir(s.backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.Backup{}, nil
		}
		return nil, err
	}
	list := make([]model.Backup, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		kind := kindFromName(e.Name())
		if kind == "" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, model.Backup{Name: e.Name(), Kind: kind, Size: info.Size(), CreatedAt: backupTime(e.Name(), kind, info.ModTime())})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreatedAt == list[j].CreatedAt {
			return list[i].Name > list[j].Name
		}
		return list[i].CreatedAt > list[j].CreatedAt
	})
	return list, nil
}

func (s *Store) ListBackups() ([]model.Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listBackupsLocked()
}

func validateBackupFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return errors.New("备份文件不存在或为空")
	}
	db, err := sql.Open("sqlite", abs)
	if err != nil {
		return errors.New("备份不是有效的 SQLite 文件")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var check string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		return errors.New("备份文件完整性检查未通过")
	}
	var version string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&version); err != nil {
		return errors.New("备份不是任务看板数据库，或缺少版本信息")
	}
	v, err := strconv.Atoi(version)
	if err != nil || v < 1 || v > schemaVersion {
		return fmt.Errorf("备份版本 %q 不受当前软件支持", version)
	}
	for _, table := range []string{"projects", "tasks", "subtasks"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil || n != 1 {
			return fmt.Errorf("备份缺少数据表 %s", table)
		}
	}
	return nil
}

func (s *Store) uniqueBackupPath(kind string, now time.Time) (string, string) {
	base := kind + "-" + now.Format("20060102-150405")
	for n := 1; ; n++ {
		name := base + ".db"
		if n > 1 {
			name = base + "-" + strconv.Itoa(n) + ".db"
		}
		p := filepath.Join(s.backupDir, name)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p, name
		}
	}
}

func (s *Store) createBackupLocked(kind string) (model.Backup, error) {
	now := s.now()
	finalPath, name := s.uniqueBackupPath(kind, now)
	tmpPath := filepath.Join(s.backupDir, ".building-"+strconv.FormatInt(now.UnixNano(), 10)+".db")
	_ = os.Remove(tmpPath)
	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := s.db.Exec(`VACUUM INTO '` + escaped + `'`); err != nil {
		_ = os.Remove(tmpPath)
		return model.Backup{}, fmt.Errorf("生成备份失败: %w", err)
	}
	if err := validateBackupFile(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return model.Backup{}, fmt.Errorf("备份校验失败: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return model.Backup{}, fmt.Errorf("保存备份失败: %w", err)
	}
	info, _ := os.Stat(finalPath)
	b := model.Backup{Name: name, Kind: kind, CreatedAt: now.UnixMilli()}
	if info != nil {
		b.Size = info.Size()
	}
	return b, nil
}

func (s *Store) pruneAutoLocked() {
	list, err := s.listBackupsLocked()
	if err != nil {
		return
	}
	kept := 0
	for _, b := range list {
		if b.Kind != "auto" {
			continue
		}
		kept++
		if kept > 10 {
			_ = os.Remove(filepath.Join(s.backupDir, b.Name))
		}
	}
}

// BackupNow creates a manual backup. Manual backups are never auto-pruned.
func (s *Store) BackupNow() (model.Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createBackupLocked("manual")
}

// AutoBackupIfNeeded makes at most one automatic backup per local calendar day.
func (s *Store) AutoBackupIfNeeded() (*model.Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	var last string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='last_auto_backup'`).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if last == s.now().Format("2006-01-02") {
		return nil, nil
	}
	b, err := s.createBackupLocked("auto")
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('last_auto_backup',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		s.now().Format("2006-01-02")); err != nil {
		return nil, err
	}
	s.pruneAutoLocked()
	return &b, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (s *Store) openSQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON; PRAGMA journal_mode = DELETE; PRAGMA busy_timeout = 5000;`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *Store) checkSchema(db *sql.DB) error {
	var version string
	err := db.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&version)
	if err != nil {
		return err
	}
	if version != fmt.Sprint(schemaVersion) {
		return fmt.Errorf("unsupported schema_version %q", version)
	}
	return nil
}

// RestoreBackup validates a backup, saves the current data first, and replaces
// the database. Any failure reopens the previous database unchanged.
func (s *Store) RestoreBackup(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || kindFromName(name) == "" {
		return model.NewError("invalid_backup", "备份文件名不正确")
	}
	src := filepath.Join(s.backupDir, name)
	if err := validateBackupFile(src); err != nil {
		return model.NewError("invalid_backup", "不能恢复这份备份："+err.Error())
	}
	if _, err := s.createBackupLocked("pre-restore"); err != nil {
		return model.NewError("backup_failed", "恢复前备份当前数据失败，已取消恢复："+err.Error())
	}
	staging := filepath.Join(filepath.Dir(s.path), ".restore-staging-"+strconv.FormatInt(s.now().UnixNano(), 10)+".db")
	oldPath := s.path + ".restore-old"
	_ = os.Remove(oldPath)
	if err := copyFile(src, staging); err != nil {
		_ = os.Remove(staging)
		return model.NewError("restore_failed", "复制备份失败："+err.Error())
	}
	reopenOld := func() {
		if db, err := s.openSQLite(s.path); err == nil {
			s.db = db
		}
	}
	// Move the old database aside only after closing its connection.
	if err := s.db.Close(); err != nil {
		s.db, _ = s.openSQLite(s.path)
		_ = os.Remove(staging)
		return model.NewError("restore_failed", "关闭当前数据库失败，已取消恢复")
	}
	s.db = nil
	if err := os.Rename(s.path, oldPath); err != nil {
		reopenOld()
		_ = os.Remove(staging)
		return model.NewError("restore_failed", "无法替换当前数据库："+err.Error())
	}
	if err := os.Rename(staging, s.path); err != nil {
		_ = os.Rename(oldPath, s.path)
		reopenOld()
		_ = os.Remove(staging)
		return model.NewError("restore_failed", "无法写入恢复数据："+err.Error())
	}
	db, err := s.openSQLite(s.path)
	if err == nil {
		err = s.checkSchema(db)
	}
	if err != nil {
		if db != nil {
			_ = db.Close()
		}
		_ = os.Remove(s.path)
		_ = os.Rename(oldPath, s.path)
		reopenOld()
		return model.NewError("restore_failed", "恢复后的数据库无法打开，已回滚："+err.Error())
	}
	s.db = db
	s.undo = nil
	_ = os.Remove(oldPath)
	return nil
}
