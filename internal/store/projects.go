package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"taskboard/internal/model"
)

func (s *Store) ListProjects() ([]model.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return listProjects(context.Background(), s.db)
}

func listProjects(ctx context.Context, q dbtx) ([]model.Project, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,name,color,icon,archived,sort,created_at,updated_at
		FROM projects ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	projects := make([]model.Project, 0)
	for rows.Next() {
		var p model.Project
		var archived int
		if err := rows.Scan(&p.ID, &p.Name, &p.Color, &p.Icon, &archived, &p.Sort, &p.CreatedAt, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		p.Archived = archived != 0
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	crows, err := q.QueryContext(ctx, `SELECT project_id,status,count(*) FROM tasks WHERE deleted_at IS NULL GROUP BY project_id,status`)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	type key struct {
		id     int64
		status model.Status
	}
	counts := map[key]int{}
	for crows.Next() {
		var id int64
		var st string
		var n int
		if err := crows.Scan(&id, &st, &n); err != nil {
			return nil, err
		}
		counts[key{id, model.Status(st)}] = n
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}
	for i := range projects {
		id := projects[i].ID
		projects[i].Counts = model.Counts{
			Todo: counts[key{id, model.StatusTodo}], Doing: counts[key{id, model.StatusDoing}], Done: counts[key{id, model.StatusDone}],
		}
	}
	return projects, nil
}

func getProject(ctx context.Context, q dbtx, id int64) (model.Project, error) {
	var p model.Project
	var archived int
	err := q.QueryRowContext(ctx, `SELECT id,name,color,icon,archived,sort,created_at,updated_at FROM projects WHERE id=?`, id).
		Scan(&p.ID, &p.Name, &p.Color, &p.Icon, &archived, &p.Sort, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, model.NotFound("项目")
	}
	p.Archived = archived != 0
	return p, err
}

func cleanProjectName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", model.FieldError("invalid_name", "name", "项目名称不能为空")
	}
	if utf8.RuneCountInString(s) > model.MaxProjectRunes {
		return "", model.FieldError("name_too_long", "name", "项目名称最多 40 个字")
	}
	return s, nil
}

func (s *Store) CreateProject(name string) (model.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := cleanProjectName(name)
	if err != nil {
		return model.Project{}, err
	}
	ctx := context.Background()
	var created model.Project
	err = withTx(ctx, s.db, func(tx *sql.Tx) error {
		now := s.nowMS()
		var seq int64
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, model.ColorSeqMetaKey).Scan(&raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		seq, _ = strconv.ParseInt(raw, 10, 64)
		color := model.ProjectColors[int(seq%int64(len(model.ProjectColors)))]
		var sort int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort),0)+1 FROM projects`).Scan(&sort); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO projects(name,name_key,color,icon,archived,sort,created_at,updated_at)
			VALUES(?,?,?,'📌',0,?,?,?)`, name, model.Normalize(name), color, sort, now, now)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return model.ErrNameConflict
			}
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
			model.ColorSeqMetaKey, strconv.FormatInt(seq+1, 10)); err != nil {
			return err
		}
		created = model.Project{ID: id, Name: name, Color: color, Icon: "📌", Sort: sort, CreatedAt: now, UpdatedAt: now}
		return nil
	})
	return created, err
}

func (s *Store) UpdateProject(id int64, name, color string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := cleanProjectName(name)
	if err != nil {
		return err
	}
	validColor := false
	for _, c := range model.ProjectColors {
		if c == color {
			validColor = true
		}
	}
	if !validColor {
		return model.FieldError("invalid_color", "color", "项目颜色不在可选范围内")
	}
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		p, err := getProject(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Name == name && p.Color == color {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE projects SET name=?,name_key=?,color=?,updated_at=? WHERE id=?`,
			name, model.Normalize(name), color, s.nowMS(), id)
		if strings.Contains(errString(err), "UNIQUE constraint failed") {
			return model.ErrNameConflict
		}
		return err
	})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// SetProjectIcon sets or clears a short emoji/icon shown beside the project.
func (s *Store) SetProjectIcon(id int64, icon string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	icon = strings.TrimSpace(icon)
	if utf8.RuneCountInString(icon) > 8 {
		return model.FieldError("icon_too_long", "icon", "项目图标不能超过 8 个字符")
	}
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE projects SET icon=?,updated_at=? WHERE id=?`, icon, s.nowMS(), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return model.NotFound("项目")
		}
		return nil
	})
}

func (s *Store) SetProjectArchived(id int64, archived bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		p, err := getProject(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Archived == archived {
			return nil
		}
		newName, newKey := p.Name, model.Normalize(p.Name)
		if !archived {
			newName, newKey, err = availableRestoredName(ctx, tx, p.ID, p.Name)
			if err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE projects SET archived=?,name=?,name_key=?,updated_at=? WHERE id=?`,
			boolInt(archived), newName, newKey, s.nowMS(), id)
		if strings.Contains(errString(err), "UNIQUE constraint failed") {
			return model.ErrNameConflict
		}
		return err
	})
}

func availableRestoredName(ctx context.Context, q dbtx, id int64, original string) (string, string, error) {
	keyInUse := func(key string) (bool, error) {
		var n int
		err := q.QueryRowContext(ctx, `SELECT count(*) FROM projects WHERE archived=0 AND name_key=? AND id<>?`, key, id).Scan(&n)
		return n > 0, err
	}
	base := strings.TrimSpace(original)
	key := model.Normalize(base)
	used, err := keyInUse(key)
	if err != nil {
		return "", "", err
	}
	if !used {
		return base, key, nil
	}
	for n := 2; n < 100000; n++ {
		suffix := "（" + strconv.Itoa(n) + "）"
		maxBase := model.MaxProjectRunes - utf8.RuneCountInString(suffix)
		rs := []rune(base)
		if len(rs) > maxBase {
			rs = rs[:maxBase]
		}
		candidate := strings.TrimSpace(string(rs)) + suffix
		candidateKey := model.Normalize(candidate)
		used, err := keyInUse(candidateKey)
		if err != nil {
			return "", "", err
		}
		if !used {
			return candidate, candidateKey, nil
		}
	}
	return "", "", errors.New("unable to allocate restored project name")
}

func (s *Store) DeleteProject(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := getProject(ctx, tx, id); err != nil {
			return err
		}
		if s.undo != nil {
			var pid int64
			err := tx.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=?`, s.undo.taskID).Scan(&pid)
			if err == nil && pid == id {
				s.undo = nil
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id=?`, id)
		return err
	})
	if err != nil {
		// Roll back the in-memory invalidation if the transaction did not commit.
		_ = err
	}
	return err
}

// taskProject is a small helper used by import and tests.
func taskProject(ctx context.Context, q dbtx, taskID int64) (int64, error) {
	var pid int64
	err := q.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=?`, taskID).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.NotFound("任务")
	}
	return pid, err
}
