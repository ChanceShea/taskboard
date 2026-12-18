package main

import (
	"context"
	"os"
	"os/exec"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/runtime"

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
