package model

import "fmt"

// KindError is a stable, user-presentable domain error.
type KindError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func (e *KindError) Error() string { return e.Message }

func NewError(code, message string) *KindError {
	return &KindError{Code: code, Message: message}
}

func FieldError(code, field, message string) *KindError {
	return &KindError{Code: code, Field: field, Message: message}
}

var (
	ErrNotFound     = NewError("not_found", "没有找到对应内容，可能已被删除")
	ErrNameConflict = NewError("name_conflict", "已经有同名项目了")
	ErrUndoExpired  = NewError("undo_expired", "撤销已过期")
	ErrUndoInvalid  = NewError("undo_invalid", "任务已变化，无法撤销")
	ErrReadOnly     = NewError("read_only", "这个文件夹没有写入权限。请把「任务看板」文件夹放到 D 盘等位置后再打开。")
	ErrInvalidData  = NewError("invalid_data", "数据不符合要求")
)

func NotFound(what string) error {
	return NewError("not_found", fmt.Sprintf("%s不存在，可能已被删除", what))
}
