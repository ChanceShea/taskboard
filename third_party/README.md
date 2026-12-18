# third_party

## go-webview2

`go-webview2/` 是 `github.com/wailsapp/go-webview2@v1.0.22` 的本地副本，沿用其 MIT 许可证（见该目录的 `LICENSE`），在根 `go.mod` 中通过 `replace` 使用。

本地补丁只在 `pkg/edge/chromium.go` 的 `Chromium.Focus()`：原生文件对话框关闭、窗口恢复焦点时，WebView2 在当前运行环境会从 `MoveFocus` 返回 `The parameter is incorrect`。上游封装把这个可忽略的焦点恢复错误交给致命 `errorCallback` 并执行 `os.Exit(1)`，导致用户选完 Markdown 文件程序直接退出。本地副本保持相同依赖，仅把焦点恢复改为 best-effort。

升级 Wails 时先确认上游是否已修复此问题，再决定是否删除该替换。
