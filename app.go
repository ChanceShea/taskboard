package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"taskboard/internal/exporter"
	"taskboard/internal/mdimport"
	"taskboard/internal/model"
	"taskboard/internal/store"
)

// App is the thin Wails-facing service layer. Persistence and rules live in
// internal/store and internal/mdimport so they stay usable without Wails.
type App struct {
	ctx       context.Context
	store     *store.Store
	warning   string
	allowQuit atomic.Bool
}

func NewApp(st *store.Store, warning string) *App {
	return &App{store: st, warning: warning}
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// beforeClose lets the UI flush pending text before it requests a real quit.
func (a *App) beforeClose(ctx context.Context) bool {
	if a.allowQuit.Load() {
		return false
	}
	go runtime.EventsEmit(ctx, "app:before-close")
	return true
}

func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

// CloseWindow is called by the UI only after pending edits were flushed.
func (a *App) CloseWindow() error {
	a.allowQuit.Store(true)
	runtime.Quit(a.ctx)
	return nil
}

// ---- Projects ----

func (a *App) ListProjects() ([]model.Project, error) { return a.store.ListProjects() }

func (a *App) CreateProject(name string) (model.Project, error) {
	return a.store.CreateProject(name)
}

func (a *App) UpdateProject(id int64, name, color string) error {
	return a.store.UpdateProject(id, name, color)
}

func (a *App) SetProjectIcon(id int64, icon string) error {
	return a.store.SetProjectIcon(id, icon)
}

func (a *App) SetProjectArchived(id int64, archived bool) error {
	return a.store.SetProjectArchived(id, archived)
}

func (a *App) DeleteProject(id int64) error { return a.store.DeleteProject(id) }

// ---- Tasks ----

func (a *App) ListTasks(projectID int64) ([]model.Task, error) { return a.store.ListTasks(projectID) }

func (a *App) GetTask(id int64) (model.Task, error) { return a.store.GetTask(id) }

func (a *App) CreateTask(in model.NewTask) (model.Task, error) { return a.store.CreateTask(in) }

func (a *App) UpdateTask(id int64, patch model.TaskPatch) (model.Task, error) {
	return a.store.UpdateTask(id, patch)
}

func (a *App) SetStatus(id int64, status string) (model.StatusChange, error) {
	return a.store.SetStatus(id, model.Status(status))
}

func (a *App) MoveTask(id int64, status string, beforeID int64) error {
	return a.store.MoveTask(id, model.Status(status), beforeID)
}

func (a *App) UndoStatus(undoToken string) error {
	_, err := a.store.UndoStatus(undoToken)
	return err
}

func (a *App) DeleteTask(id int64) error { return a.store.DeleteTask(id) }

func (a *App) ListTrash() ([]model.Task, error) { return a.store.ListTrash() }

func (a *App) RestoreTask(id int64) error { return a.store.RestoreTask(id) }

func (a *App) DeleteTaskPermanently(id int64) error { return a.store.DeleteTaskPermanently(id) }

func (a *App) EmptyTrash() (int64, error) { return a.store.EmptyTrash() }

func (a *App) AddSubtask(taskID int64, title string) (model.Subtask, error) {
	return a.store.AddSubtask(taskID, title)
}

func (a *App) UpdateSubtask(id int64, title string, done bool) error {
	return a.store.UpdateSubtask(id, title, done)
}

func (a *App) DeleteSubtask(id int64) error { return a.store.DeleteSubtask(id) }

// ---- Import ----

func (a *App) PreviewImport(files []model.ImportFile, opts []model.FileOptions, picks []model.ItemPick) (model.Preview, error) {
	return a.store.PreviewImport(files, opts, picks)
}

func (a *App) ApplyImport(files []model.ImportFile, opts []model.FileOptions, picks []model.ItemPick) (model.ImportResult, error) {
	return a.store.ApplyImport(files, opts, picks)
}

func (a *App) SaveTemplate() (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存任务清单模板",
		DefaultFilename: "任务清单模板.md",
		Filters:         []runtime.FileFilter{{DisplayName: "Markdown", Pattern: "*.md"}},
	})
	if err != nil || path == "" {
		return path, err
	}
	if err := os.WriteFile(path, []byte(mdimport.TaskTemplate), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// ---- Data and backups ----

func (a *App) DataInfo() (model.DataInfo, error) {
	info := a.store.DataInfo()
	info.Warning = a.warning
	return info, nil
}

func (a *App) BackupNow() (model.Backup, error) { return a.store.BackupNow() }

func (a *App) ListBackups() ([]model.Backup, error) { return a.store.ListBackups() }

func (a *App) RestoreBackup(name string) error { return a.store.RestoreBackup(name) }

func (a *App) OpenDataFolder() error {
	return exec.Command("explorer.exe", a.store.DataInfo().DataDir).Start()
}

// ---- Preferences and weekly recap ----

func (a *App) GetSettings() (model.Settings, error) { return a.store.GetSettings() }

func (a *App) UpdatePreferences(theme string, soundEnabled bool) (model.Settings, error) {
	return a.store.UpdatePreferences(theme, soundEnabled)
}

func (a *App) SetOnboardingDone(done bool) (model.Settings, error) {
	return a.store.SetOnboardingDone(done)
}

func (a *App) SetTodayFocus(taskID int64) (model.Settings, error) {
	return a.store.SetTodayFocus(taskID)
}

// SaveRecapImage writes a PNG generated by the frontend canvas to a user-chosen path.
func (a *App) SaveRecapImage(dataURL string) (string, error) {
	comma := strings.Index(dataURL, ",")
	if comma < 0 || !strings.HasPrefix(dataURL[:comma], "data:image/png;base64") {
		return "", errors.New("回顾图片格式不正确")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[comma+1:])
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存本周回顾",
		DefaultFilename: "任务看板-本周回顾-" + time.Now().Format("20060102") + ".png",
		Filters:         []runtime.FileFilter{{DisplayName: "PNG 图片", Pattern: "*.png"}},
	})
	if err != nil || path == "" {
		return path, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// ---- Focus sessions ----

func (a *App) StartFocus(taskID int64, plannedSeconds int) (model.FocusSession, error) {
	return a.store.StartFocus(taskID, plannedSeconds)
}

func (a *App) FinishFocus(sessionID int64, elapsedSeconds int, completed bool) (model.FocusSession, error) {
	return a.store.FinishFocus(sessionID, elapsedSeconds, completed)
}

func (a *App) GetActiveFocus() (*model.FocusSession, error) { return a.store.GetActiveFocus() }

func (a *App) GetFocusStats() (model.FocusStats, error) { return a.store.GetFocusStats() }

// ExportData writes Markdown, CSV or JSON to a user-chosen file.
func (a *App) ExportData(format string, projectID int64) (string, error) {
	now := time.Now()
	projects, err := a.store.ListProjects()
	if err != nil {
		return "", err
	}
	tasks, err := a.store.ListTasks(projectID)
	if err != nil {
		return "", err
	}
	projectName := "全部任务"
	selectedProjects := projects
	if projectID > 0 {
		selectedProjects = nil
		for _, p := range projects {
			if p.ID == projectID {
				projectName = p.Name
				selectedProjects = append(selectedProjects, p)
				break
			}
		}
	} else {
		active := make([]model.Project, 0, len(projects))
		for _, p := range projects {
			if !p.Archived {
				active = append(active, p)
			}
		}
		projects = active
		selectedProjects = active
	}
	var data []byte
	var ext, filterLabel, defaultName string
	switch format {
	case "md":
		text := exporter.Markdown(projectNameForExport(projectName, projectID), tasks, now)
		data = []byte(text)
		ext, filterLabel = ".md", "Markdown"
	case "csv":
		data, err = exporter.CSV(projects, tasks)
		ext, filterLabel = ".csv", "CSV 表格"
	case "json":
		data, err = exporter.JSON(selectedProjects, tasks, now)
		ext, filterLabel = ".json", "JSON 数据"
	default:
		return "", errors.New("不支持的导出格式")
	}
	if err != nil {
		return "", err
	}
	defaultName = fmt.Sprintf("任务看板-%s-%s%s", projectName, now.Format("20060102"), ext)
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出任务数据",
		DefaultFilename: defaultName,
		Filters:         []runtime.FileFilter{{DisplayName: filterLabel, Pattern: "*" + ext}},
	})
	if err != nil || path == "" {
		return path, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func projectNameForExport(name string, projectID int64) string {
	if projectID > 0 {
		return name
	}
	return ""
}
