package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	windowsoptions "github.com/wailsapp/wails/v2/pkg/options/windows"

	"taskboard/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

const singleInstanceID = "taskboard.green.local.a6d4f2f8c5b14a8b"

func main() {
	exe, err := os.Executable()
	if err != nil {
		showError("任务看板无法确定程序位置：\n" + err.Error())
		os.Exit(1)
	}
	exeDir := filepath.Dir(exe)
	if err := checkDirWritable(exeDir); err != nil {
		showError("这个文件夹没有写入权限。请把「任务看板」文件夹放到 D 盘等位置后再打开。")
		os.Exit(1)
	}
	dataDir := os.Getenv("TASKBOARD_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(exeDir, "data")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		showError("无法创建数据文件夹：\n" + err.Error())
		os.Exit(1)
	}
	if err := checkDirWritable(dataDir); err != nil {
		showError("这个文件夹没有写入权限。请把「任务看板」文件夹放到 D 盘等位置后再打开。")
		os.Exit(1)
	}
	st, err := store.Open(filepath.Join(dataDir, "taskboard.db"))
	if err != nil {
		showError("无法打开任务数据：\n" + err.Error())
		os.Exit(1)
	}
	if _, err := st.SeedDemoIfNeeded(); err != nil {
		showError("无法初始化示例工作区：\n" + err.Error())
		_ = st.Close()
		os.Exit(1)
	}
	warning := ""
	if _, err := st.AutoBackupIfNeeded(); err != nil {
		warning = "今天的自动备份没有成功：" + err.Error() + "。当前数据仍可使用，请稍后在「数据与备份」中重试。"
		log.Println(warning)
	}
	app := NewApp(st, warning)
	winOptions := &windowsoptions.Options{}
	if dir := os.Getenv("TASKBOARD_WEBVIEW_DIR"); dir != "" {
		winOptions.WebviewUserDataPath = dir
	} else if local := os.Getenv("LOCALAPPDATA"); local != "" {
		// Keep the runtime cache separate from the green data folder, under a
		// stable ASCII path that is independent of the exe's display name.
		winOptions.WebviewUserDataPath = filepath.Join(local, "Taskboard", "WebView2")
	}
	err = wails.Run(&options.App{
		Title:            "任务看板",
		Width:            1280,
		Height:           800,
		MinWidth:         1080,
		MinHeight:        680,
		Frameless:        false,
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       func(ctx context.Context) { _ = st.Close() },
		Bind:             []interface{}{app},
		BackgroundColour: &options.RGBA{R: 236, G: 238, B: 233, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: singleInstanceID,
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				app.showWindow()
			},
		},
		Windows: winOptions,
	})
	if err != nil {
		showError(fmt.Sprintf("任务看板启动失败：\n%v", err))
		os.Exit(1)
	}
}
