package store

import (
	"context"
	"database/sql"
	"errors"

	"taskboard/internal/model"
)

// SeedDemoIfNeeded loads the same starting workspace as prototype/index.html.
// It only runs once for a brand-new or previously empty local database.
func (s *Store) SeedDemoIfNeeded() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var flag string
	err = tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='demo_seeded'`).Scan(&flag)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if flag == "1" {
		return false, nil
	}
	var existing int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&existing); err != nil {
		return false, err
	}
	if existing > 0 {
		// Existing user data is never mixed with demo content.
		_, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('demo_seeded','1') ON CONFLICT(key) DO UPDATE SET value='1'`)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if err := seedPrototypeWorkspace(ctx, tx, s.now().UnixMilli()); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

type demoTask struct {
	project    int
	title      string
	status     string
	group      string
	desc       string
	doneAgo    int64 // days, for completed tasks
	startAgo   int64
	createAgo  int64
	sourceFile string
	sourceLine int
	sourceAgo  int64
	subtasks   []demoSubtask
}

type demoSubtask struct {
	title string
	done  bool
}

func seedPrototypeWorkspace(ctx context.Context, tx *sql.Tx, now int64) error {
	const day = int64(86400000)
	projects := []struct {
		name     string
		color    string
		icon     string
		archived int
		created  int64
		updated  int64
	}{
		{"任务看板开发", "#3B5BA9", "🧭", 0, now - 30*day, now},
		{"官网改版", "#7A5BA6", "🌐", 0, now - 20*day, now},
		{"个人事务", "#2A7F9E", "🌿", 0, now - 10*day, now},
		{"去年的旧项目", "#B0702E", "🗂️", 1, now - 300*day, now - 200*day},
	}
	ids := make([]int64, len(projects))
	for i, p := range projects {
		res, err := tx.ExecContext(ctx, `INSERT INTO projects(name,name_key,color,icon,archived,sort,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?)`, p.name, model.Normalize(p.name), p.color, p.icon, p.archived, i+1, p.created, p.updated)
		if err != nil {
			return err
		}
		ids[i], err = res.LastInsertId()
		if err != nil {
			return err
		}
	}

	d := func(days int64) int64 { return now - days*day }
	tasks := []demoTask{
		{project: 0, title: "确定技术方案", status: "done", group: "准备", createAgo: 3, startAgo: 2, doneAgo: 1,
			desc: "Go + Wails + Vue 3；绿色版单个 exe，数据放在 exe 旁边的 data 文件夹。"},
		{project: 0, title: "写设计文档", status: "done", group: "准备", createAgo: 14, startAgo: 13, doneAgo: 12},
		{project: 0, title: "整理需求清单", status: "done", group: "准备", createAgo: 22, startAgo: 21, doneAgo: 20},
		{project: 0, title: "md 解析器", status: "doing", group: "导入", createAgo: 5, startAgo: 1,
			sourceFile: "需求清单.md", sourceLine: 6, sourceAgo: 3,
			subtasks: []demoSubtask{{"识别勾选框", true}, {"识别标题与分组", true}, {"子任务只保留一层", false}, {"忽略代码块", false}, {"GBK 编码文件自动识别", false}}},
		{project: 0, title: "三列看板拖拽", status: "doing", group: "看板", createAgo: 5, startAgo: 2},
		{project: 0, title: "导入预览弹窗", status: "todo", group: "导入", createAgo: 5,
			subtasks: []demoSubtask{{"文件列表", false}, {"标题作为分组 / 父任务切换", false}, {"新增 / 更新 / 不变标记", false}}},
		{project: 0, title: "备份与恢复", status: "todo", group: "数据", createAgo: 5},
		{project: 0, title: "只允许打开一个窗口", status: "todo", group: "数据", createAgo: 5,
			desc: "再次双击 exe 时，激活已打开的窗口，避免两个程序同时写数据。"},
		{project: 0, title: "打包绿色版 exe", status: "todo", group: "发布", createAgo: 5},
		{project: 1, title: "首页首屏改版", status: "doing", group: "首页", createAgo: 5, startAgo: 3,
			subtasks: []demoSubtask{{"出设计稿", true}, {"评审", true}, {"开发", false}}},
		{project: 1, title: "新闻列表分页", status: "todo", group: "资讯", createAgo: 5},
		{project: 1, title: "联系我们表单校验", status: "todo", group: "表单", createAgo: 5},
		{project: 1, title: "页脚备案号更新", status: "done", createAgo: 5, startAgo: 4, doneAgo: 4},
		{project: 2, title: "续费域名", status: "todo", createAgo: 5, desc: "12 月 28 日到期"},
		{project: 2, title: "整理 11 月发票", status: "doing", createAgo: 5, startAgo: 1},
		{project: 2, title: "体检预约", status: "done", createAgo: 5, startAgo: 10, doneAgo: 9},
		{project: 3, title: "旧官网下线", status: "done", createAgo: 220, startAgo: 210, doneAgo: 200},
	}
	var order int64
	for _, t := range tasks {
		order += 10
		created := d(t.createAgo)
		started, completed := any(nil), any(nil)
		if t.status != "todo" {
			started = d(t.startAgo)
		}
		if t.status == "done" {
			completed = d(t.doneAgo)
		}
		updatedAgo := int64(1)
		if t.doneAgo > 0 {
			updatedAgo = t.doneAgo
		}
		updated := d(updatedAgo)
		sourceType := "manual"
		var file any
		var line, at any
		if t.sourceFile != "" {
			sourceType = "import"
			file, line, at = t.sourceFile, t.sourceLine, d(t.sourceAgo)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO tasks(project_id,title,description,status,group_name,sort,
			source_type,source_file,source_line,source_at,assignee,created_at,started_at,completed_at,updated_at,version)
			VALUES(?,?,?,?,?,?,?,?,?,?,'me',?,?,?,?,1)`,
			ids[t.project], t.title, t.desc, t.status, t.group, order, sourceType, file, line, at, created, started, completed, updated)
		if err != nil {
			return err
		}
		taskID, _ := res.LastInsertId()
		for i, sub := range t.subtasks {
			if _, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,sort) VALUES(?,?,?,?)`,
				taskID, sub.title, boolInt(sub.done), int64(i+1)*10); err != nil {
				return err
			}
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('project_color_seq','4'),('demo_seeded','1')
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
	return err
}
