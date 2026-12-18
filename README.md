# 任务看板

Windows 本地优先的桌面任务看板，Go + Wails v2 + Vue 3 + TypeScript。数据保存在 exe 同目录的 `data/taskboard.db`。

## 目录

```text
.
├─ main.go / app.go        Wails 窗口入口和绑定给界面的服务方法
├─ internal/
│  ├─ model/               领域类型、校验、错误
│  ├─ store/               SQLite、项目/任务、撤销、导入事务、备份恢复
│  └─ mdimport/            UTF-8/GBK、Markdown 解析、分组/父任务、累计预览
├─ frontend/
│  ├─ src/api/             类型化的 Wails 调用
│  ├─ src/stores/          看板和界面状态
│  ├─ src/components/      看板、列表、详情、导入、备份等组件
│  ├─ src/styles/          原型视觉样式和应用适配
│  └─ wailsjs/             Wails 生成的绑定（由构建重新生成）
├─ docs/                   已评审设计文档和实现契约
├─ prototype/              原始交互原型，只作参照
├─ build/                  图标、版本资源、构建输出
└─ third_party/            go-webview2 的本地修复副本（见其中 README）
```

## 开发环境

- Windows 10/11 x64，已安装 WebView2 Runtime
- Go 1.27.5：`C:\Users\xgw\.jdks\go1.27.5`
- Wails CLI v2.17.3：`D:\go_workspace\bin\wails.exe`
- Node.js 22、npm

当前机器若在安装后没有重开终端，先执行：

```powershell
$env:GOROOT = 'C:\Users\xgw\.jdks\go1.27.5'
$env:Path = "$env:GOROOT\bin;D:\go_workspace\bin;$env:Path"
```

## 常用命令

```powershell
# 后端单元/集成测试
go test ./...

# 前端类型检查和生产构建
cd frontend
npm install
npm run build

# 生成 Wails 绑定
cd ..
wails generate module

# 构建带前端资源的 Windows exe
wails build -nocolour

# 开发模式（热更新；需要正常子进程权限）
wails dev
```

构建产物是 `build/bin/任务看板.exe`。直接双击时数据位于 `build/bin/data/`。开发验证可用 `TASKBOARD_DATA_DIR` 指向临时目录，避免污染实际数据。

## 当前实现范围

- 空库首次启动自动载入与原型一致的演示工作区；已有用户数据不会混入，清空后显示欢迎页。
- 首次进入聚光灯新手引导（可在外观里重看）；三套工位主题（纸面原稿、薄荷上午、夜班台灯）；项目表情图标。
- 今日焦点：悬停卡片点 ☆，顶部显示焦点条，完成后变为绿色完成反馈。
- 完成反馈：绿色“已完成”盖章与今日完成计数，可选完成提示音（默认关闭）。
- 快捷键：`N` 新建、`/` 或 `Ctrl+K` 搜索、打开任务后 `1/2/3` 改状态、`Esc` 关闭。
- 搜索高亮命中文字，并提示命中说明或子步骤；侧栏「本周回顾」展示完成统计并导出 PNG 图片。
- 规划：任务可设置截止时间、优先级（高/中/低）、到期提醒和周期（每天/工作日/每周/每月）；卡片显示优先级和到期/逾期状态。
- 侧栏「今天要做」与工具栏时间筛选（今天/已逾期/未来 7 天）；列表显示优先级与截止时间。
- 应用内到期提醒：可在提醒卡中直接完成或稍后 10 分钟；仅在软件运行期间提醒（托盘/系统通知后续）。
- 专注计时：25/45/60 分钟，右下角专注浮窗倒计时，结束或完成会写入专注记录；本周回顾显示专注时长。
- 周期任务完成后自动生成下一次并重置子步骤，撤销点击完成会移除刚生成的下一次。
- 任务回收站：软删除、恢复、彻底删除、清空；任务计数、搜索、焦点和导入匹配均排除已删除任务。
- 数据与备份中可导出 Markdown、CSV（UTF-8 BOM）、JSON；支持全部未归档项目或单个项目。
- 项目新建、重命名、换色、归档、恢复重名后缀、删除级联。
- 全局看板排序、点击/快捷按钮状态切换、拖动改状态、后端一次性撤销凭据（5 秒）。
- 任务详情自动保存、子步骤、来源和时间、删除确认。
- Markdown 多文件解析、GBK、分组/父任务、累计预览、增量导入、事务写入。
- SQLite 建表和版本、手动/自动/恢复前备份、校验后恢复和失败回滚。
- 数据库结构版本 3：v1/v2 旧库自动迁移；任务新增计划、周期、软删除字段，新增 `focus_sessions` 专注记录表；不删除已有任务。
- 原生标题栏、单实例、Windows 数据目录写入检查、关闭前由界面刷盘。

实现细节和已确认的边界以 [评审契约](docs/任务看板-评审结论与实现契约.md) 和 [设计文档](docs/任务看板-设计文档.md) 为准。
