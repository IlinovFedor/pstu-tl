package app

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// emptyStore LogStore домена без таблицы: логов и состояний нет
type emptyStore[D any] struct{}

func (emptyStore[D]) GetLogsByLogSet(context.Context, uuid.UUID) ([]models.Log[D], error) {
	return nil, nil
}

func (emptyStore[D]) GetEntityLogs(context.Context, uuid.UUID) ([]models.LogEntry[D], error) {
	return nil, nil
}

func (emptyStore[D]) GetStates(context.Context, []uuid.UUID) (map[uuid.UUID]D, error) {
	return nil, nil
}

func (emptyStore[D]) SetStates(context.Context, map[uuid.UUID]D) error { return nil }
