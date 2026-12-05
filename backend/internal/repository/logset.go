package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
)

// LogSetRepository чтение операций; вставляет их DB.WithLogSet
type LogSetRepository struct {
	db *DB
}

func NewLogSetRepository(db *DB) *LogSetRepository {
	return &LogSetRepository{db: db}
}

func (r *LogSetRepository) GetLogSet(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	row, err := r.db.q(ctx).GetLogSet(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownLogSet)
	}
	return toLogSet(row)
}

func (r *LogSetRepository) GetLogSetsByYear(ctx context.Context, yearID *uuid.UUID) ([]models.LogSetFeedItem, error) {
	rows, err := r.db.q(ctx).GetLogSetsByYear(ctx, yearID)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, func(row sqlcgen.GetLogSetsByYearRow) (models.LogSetFeedItem, error) {
		ls, err := toLogSet(row.LogSet)
		if err != nil {
			return models.LogSetFeedItem{}, err
		}
		return models.NewLogSetFeedItem(*ls, int(row.ChangesCount)), nil
	})
}

func (r *LogSetRepository) HasLogs(ctx context.Context, id uuid.UUID) (bool, error) {
	return r.db.q(ctx).LogSetHasLogs(ctx, id)
}
