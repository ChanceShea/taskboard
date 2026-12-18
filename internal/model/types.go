package model

// Status is the persisted task state.
type Status string

const (
	StatusTodo  Status = "todo"
	StatusDoing Status = "doing"
	StatusDone  Status = "done"
)

// ValidStatus reports whether s is one of the three supported states.
func ValidStatus(s Status) bool {
	return s == StatusTodo || s == StatusDoing || s == StatusDone
}

// ProjectColors is the fixed, ordered project palette.
var ProjectColors = []string{
	"#3B5BA9", "#7A5BA6", "#2A7F9E", "#B0702E", "#B4466A", "#6E7B2F",
}

const (
	SourceManual = "manual"
	SourceImport = "import"

	ColorSeqMetaKey = "project_color_seq"
)

// Counts are the number of tasks in each status for a project or view.
type Counts struct {
	Todo  int `json:"todo"`
	Doing int `json:"doing"`
	Done  int `json:"done"`
}

// Project is a task container. Counts are computed for listing and not stored.
type Project struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	Archived  bool   `json:"archived"`
	Sort      int64  `json:"sort"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Counts    Counts `json:"counts"`
}

// Settings are persisted per local user in the meta table.
type Settings struct {
	Theme          string `json:"theme"`
	SoundEnabled   bool   `json:"soundEnabled"`
	OnboardingDone bool   `json:"onboardingDone"`
	FocusTaskID    int64  `json:"focusTaskId"`
	FocusDate      string `json:"focusDate"`
}

// Subtask is a single-level checklist item under a Task.
type Subtask struct {
	ID     int64  `json:"id"`
	TaskID int64  `json:"taskId"`
	Title  string `json:"title"`
	Done   bool   `json:"done"`
	Sort   int64  `json:"sort"`
}

// Task is the aggregate returned to the UI. Missing timestamps are zero.
type Task struct {
	ID                 int64     `json:"id"`
	ProjectID          int64     `json:"projectId"`
	Title              string    `json:"title"`
	Description        string    `json:"description"`
	Status             Status    `json:"status"`
	Group              string    `json:"group"`
	Sort               int64     `json:"sort"`
	SourceType         string    `json:"sourceType"`
	SourceFile         string    `json:"sourceFile"`
	SourceLine         int       `json:"sourceLine"`
	SourceAt           int64     `json:"sourceAt"`
	Assignee           string    `json:"assignee"`
	CreatedAt          int64     `json:"createdAt"`
	StartedAt          int64     `json:"startedAt"`
	CompletedAt        int64     `json:"completedAt"`
	UpdatedAt          int64     `json:"updatedAt"`
	Version            int64     `json:"version"`
	DueAt              int64     `json:"dueAt"`
	RemindAt           int64     `json:"remindAt"`
	Priority           string    `json:"priority"`
	Recurrence         string    `json:"recurrence"`
	DeletedAt          int64     `json:"deletedAt"`
	RecurrenceParentID int64     `json:"recurrenceParentId"`
	Subtasks           []Subtask `json:"subtasks"`
}

// NewTask describes a manually created task.
type NewTask struct {
	ProjectID int64  `json:"projectId"`
	Title     string `json:"title"`
	Group     string `json:"group"`
}

// TaskPatch is a partial update. Nil fields are left untouched.
type TaskPatch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Group       *string `json:"group"`
	ProjectID   *int64  `json:"projectId"`
	DueAt       *int64  `json:"dueAt"`
	RemindAt    *int64  `json:"remindAt"`
	Priority    *string `json:"priority"`
	Recurrence  *string `json:"recurrence"`
}

// StatusChange is returned after a successful click-style status change.
type StatusChange struct {
	Task       Task   `json:"task"`
	UndoToken  string `json:"undoToken"`
	NextTaskID int64  `json:"nextTaskId"`
	NextDueAt  int64  `json:"nextDueAt"`
}

// FocusSession is one timed focus block on a task.
type FocusSession struct {
	ID              int64  `json:"id"`
	TaskID          int64  `json:"taskId"`
	TaskTitle       string `json:"taskTitle"`
	ProjectID       int64  `json:"projectId"`
	ProjectName     string `json:"projectName"`
	StartedAt       int64  `json:"startedAt"`
	EndedAt         int64  `json:"endedAt"`
	PlannedSeconds  int    `json:"plannedSeconds"`
	DurationSeconds int    `json:"durationSeconds"`
	Completed       bool   `json:"completed"`
}

// FocusStats are derived from finished focus sessions.
type FocusStats struct {
	TodaySeconds int `json:"todaySeconds"`
	WeekSeconds  int `json:"weekSeconds"`
	TodayCount   int `json:"todayCount"`
}

// Backup describes one file in data/backup.
type Backup struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"` // auto, manual, pre-restore
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"createdAt"` // Unix milliseconds
}

// DataInfo is returned to the data and backup panel.
type DataInfo struct {
	DataDir      string `json:"dataDir"`
	DatabasePath string `json:"databasePath"`
	BackupDir    string `json:"backupDir"`
	Warning      string `json:"warning"`
}

// ImportFile carries selected or dropped file content to the backend.
type ImportFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// FileOptions controls how one file is interpreted and where it goes.
type FileOptions struct {
	Mode            string `json:"mode"` // group | parent
	TargetProjectID int64  `json:"targetProjectId"`
	NewProjectName  string `json:"newProjectName"`
	// NewProjectNameSet distinguishes "use the parsed default" from the user
	// explicitly clearing the new-project field.
	NewProjectNameSet bool `json:"newProjectNameSet"`
	// TargetProjectName is the previewed target's name snapshot. If the
	// original project disappears before confirmation, it seeds a new project.
	TargetProjectName string `json:"targetProjectName"`
}

// ItemPick overrides a preview row's selection or status.
type ItemPick struct {
	FileIndex int    `json:"fileIndex"`
	Line      int    `json:"line"`
	Include   bool   `json:"include"`
	Status    string `json:"status"`
}

// ImportLimits are the externally visible validation limits.
const (
	MaxFileBytes    = 2 * 1024 * 1024
	MaxTitleRunes   = 200
	MaxGroupRunes   = 30
	MaxProjectRunes = 40
	MaxDescription  = 2 * 1024 * 1024
)

// Unrecognized is one source range that will not be imported.
type Unrecognized struct {
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Text    string `json:"text"`
	Reason  string `json:"reason"`
}

// SubtaskPreview is a flattened checklist candidate.
type SubtaskPreview struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
	Doing bool   `json:"doing"`
	Line  int    `json:"line"`
}

// ImportCounts is used both per file and in the grand total.
type ImportCounts struct {
	New     int `json:"new"`
	Update  int `json:"update"`
	Same    int `json:"same"`
	Off     int `json:"off"`
	Dup     int `json:"dup"`
	Invalid int `json:"invalid"`
}

// ItemPreview is one row in a file preview.
type ItemPreview struct {
	Line           int              `json:"line"`
	Title          string           `json:"title"`
	Group          string           `json:"group"`
	Status         Status           `json:"status"`
	Include        bool             `json:"include"`
	Locked         bool             `json:"locked"`
	Kind           string           `json:"kind"` // new, update, same, invalid, dup
	Changes        []string         `json:"changes"`
	Notes          []string         `json:"notes"`
	InvalidReason  string           `json:"invalidReason"`
	HasDescription bool             `json:"hasDescription"`
	Subtasks       []SubtaskPreview `json:"subtasks"`
	MatchedTaskID  int64            `json:"matchedTaskId"`
	MatchedGroup   string           `json:"matchedGroup"`
	MatchedFound   bool             `json:"matchedFound"`
	IsParent       bool             `json:"isParent"`
	Flattened      bool             `json:"flattened"`
}

// FilePreview is everything the preview dialog needs for one file.
type FilePreview struct {
	Index              int            `json:"index"`
	Name               string         `json:"name"`
	Size               int            `json:"size"`
	ErrorKind          string         `json:"errorKind"`
	Error              string         `json:"error"`
	Note               string         `json:"note"`
	Mode               string         `json:"mode"`
	DefaultProjectName string         `json:"defaultProjectName"`
	TargetProjectID    int64          `json:"targetProjectId"`
	TargetName         string         `json:"targetName"`
	WillCreate         bool           `json:"willCreate"`
	TargetError        string         `json:"targetError"`
	Items              []ItemPreview  `json:"items"`
	Unrecognized       []Unrecognized `json:"unrecognized"`
	ProseLines         int            `json:"proseLines"`
	CodeLines          int            `json:"codeLines"`
	HintCount          int            `json:"hintCount"`
	SubCount           int            `json:"subCount"`
	Counts             ImportCounts   `json:"counts"`
}

// Preview is the result of PreviewImport.
type Preview struct {
	Files    []FilePreview `json:"files"`
	Totals   ImportCounts  `json:"totals"`
	CanApply bool          `json:"canApply"`
	Blockers []string      `json:"blockers"`
}

// ImportFileResult is the outcome line for one file after ApplyImport.
type ImportFileResult struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Created bool   `json:"created"`
	Error   string `json:"error"`
	New     int    `json:"new"`
	Update  int    `json:"update"`
	Same    int    `json:"same"`
	Off     int    `json:"off"`
	Dup     int    `json:"dup"`
	Invalid int    `json:"invalid"`
}

// ImportResult is returned after a committed import batch.
type ImportResult struct {
	Files          []ImportFileResult `json:"files"`
	TouchedTaskIDs []int64            `json:"touchedTaskIds"`
}
