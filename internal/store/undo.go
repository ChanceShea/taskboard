package store

import "taskboard/internal/model"

type undoRecord struct {
	token           string
	taskID          int64
	previous        model.Task
	prevIndex       int
	leftID          int64
	rightID         int64
	afterVersion    int64
	afterStatus     model.Status
	createdAt       int64
	generatedTaskID int64
}
