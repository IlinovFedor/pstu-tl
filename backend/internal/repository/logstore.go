package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
)

// logStore чтение лога домена: общая часть LogStore[D]. GetStates и SetStates пишет каждый репозиторий.
// decode разбирает снимок сущности (to_jsonb строки, см. snapshot_<домен> в миграциях) в Data
type logStore[D any] struct {
	db     *DB
	domain sqlcgen.LogDomain
	decode func(snapshot []byte) (D, error)
}

// decodeSnapshot разбирает снимок в строку sqlc R (json-теги совпадают с колонками) и переводит её в Data
func decodeSnapshot[R, D any](toData func(R) (D, error)) func([]byte) (D, error) {
	return func(snapshot []byte) (D, error) {
		var row R
		if err := json.Unmarshal(snapshot, &row); err != nil {
			var zero D
			return zero, fmt.Errorf("decode snapshot: %w", err)
		}
		return toData(row)
	}
}

func (s logStore[D]) toLog(l sqlcgen.Log) (models.Log[D], error) {
	if l.New == nil {
		return models.Log[D]{}, fmt.Errorf("log %v of %s %v is not closed", l.ID, l.Domain, l.EntityID)
	}
	next, err := s.decode(l.New)
	if err != nil {
		return models.Log[D]{}, fmt.Errorf("log %v: %w", l.ID, err)
	}
	var prev *D
	if l.Prev != nil {
		p, err := s.decode(l.Prev)
		if err != nil {
			return models.Log[D]{}, fmt.Errorf("log %v: %w", l.ID, err)
		}
		prev = &p
	}
	return models.NewLog(l.ID, l.LogSetID, l.EntityID, prev, next), nil
}

func (s logStore[D]) GetLogsByLogSet(ctx context.Context, logSetID uuid.UUID) ([]models.Log[D], error) {
	rows, err := s.db.q(ctx).GetLogsByLogSet(ctx, sqlcgen.GetLogsByLogSetParams{LogSetID: logSetID, Domain: s.domain})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, s.toLog)
}

func (s logStore[D]) GetEntityLogs(ctx context.Context, entityID uuid.UUID) ([]models.LogEntry[D], error) {
	rows, err := s.db.q(ctx).GetEntityLogs(ctx, sqlcgen.GetEntityLogsParams{EntityID: entityID, Domain: s.domain})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, func(r sqlcgen.GetEntityLogsRow) (models.LogEntry[D], error) {
		ls, err := toLogSet(r.LogSet)
		if err != nil {
			return models.LogEntry[D]{}, err
		}
		l, err := s.toLog(r.Log)
		if err != nil {
			return models.LogEntry[D]{}, err
		}
		return models.NewLogEntry(*ls, l), nil
	})
}

func toLogSet(r sqlcgen.LogSet) (*models.LogSet, error) {
	kind, err := logSetKinds.goValue(r.Kind)
	if err != nil {
		return nil, err
	}
	return models.NewLogSet(r.ID, r.ActorID, kind, r.YearID, r.RevertsLogSetID), nil
}

// statesJSON jsonb-массив строк для SetStates через jsonb_populate_recordset: toRow даёт строку sqlc
// с id сущности, json-теги строки совпадают с колонками таблицы
func statesJSON[D, R any](states map[uuid.UUID]D, toRow func(uuid.UUID, D) (R, error)) ([]byte, error) {
	rows := make([]R, 0, len(states))
	for id, d := range states {
		r, err := toRow(id, d)
		if err != nil {
			return nil, err
		}
		rows = append(rows, r)
	}
	return json.Marshal(rows)
}
