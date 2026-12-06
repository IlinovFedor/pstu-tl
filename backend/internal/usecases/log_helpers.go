package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// deletable указатель на Data с мягким удалением
type deletable[D any] interface {
	*D
	DeletedAt() *time.Time
	SetDeletedAt(deletedAt *time.Time)
}

// inLogSet одна операция: LogSet и все её записи в одной транзакции; nil - операция ничего не изменила
func inLogSet(ctx context.Context, tx Transactor, kind models.LogSetKind, yearID *uuid.UUID, fn func(ctx context.Context) error) (*models.LogSet, error) {
	return tx.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), kind, yearID, nil), fn)
}

// entityHistory история сущности id по порядку LogSet; сущности нет - notFound (удалённая есть).
// Создание сущности пишет лог, поэтому пустая история значит, что сущности нет. Исключение -
// системный пользователь из миграции, у него истории нет: 404 на неё допустим, он скрыт из списков
func entityHistory[D any](ctx context.Context, store LogStore[D], id uuid.UUID, notFound error) ([]models.LogEntry[D], error) {
	logs, err := store.GetEntityLogs(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(logs) == 0 {
		return nil, fmt.Errorf("%w: %v", notFound, id)
	}
	return logs, nil
}

// changeState меняет одну сущность в отдельном LogSet и возвращает её новое состояние.
// notFound возвращается, если сущности нет
func changeState[D any](ctx context.Context, tx Transactor, store LogStore[D],
	kind models.LogSetKind, yearID *uuid.UUID, id uuid.UUID, notFound error,
	apply func(D) (D, error),
) (D, error) {
	var res D
	_, err := inLogSet(ctx, tx, kind, yearID, func(ctx context.Context) error {
		states, err := store.GetStates(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		current, ok := states[id]
		if !ok {
			return notFound
		}
		next, err := apply(current)
		if err != nil {
			return err
		}
		if err := store.SetStates(ctx, map[uuid.UUID]D{id: next}); err != nil {
			return err
		}
		res = next
		return nil
	})
	return res, err
}

// softDelete мягко удаляет сущность; повторное удаление - models.ErrBadRequest
func softDelete[D any, P deletable[D]](ctx context.Context, tx Transactor, store LogStore[D], yearID *uuid.UUID, id uuid.UUID, notFound error) (D, error) {
	return changeState(ctx, tx, store, models.LogSetKindDelete, yearID, id, notFound, func(d D) (D, error) {
		if P(&d).DeletedAt() != nil {
			return d, fmt.Errorf("%w: %v is already deleted", models.ErrBadRequest, id)
		}
		now := time.Now()
		P(&d).SetDeletedAt(&now)
		return d, nil
	})
}

// restore восстанавливает удалённую сущность; восстановление неудалённой - models.ErrBadRequest
func restore[D any, P deletable[D]](ctx context.Context, tx Transactor, store LogStore[D], yearID *uuid.UUID, id uuid.UUID, notFound error) (D, error) {
	return changeState(ctx, tx, store, models.LogSetKindRestore, yearID, id, notFound, func(d D) (D, error) {
		if P(&d).DeletedAt() == nil {
			return d, fmt.Errorf("%w: %v is not deleted", models.ErrBadRequest, id)
		}
		P(&d).SetDeletedAt(nil)
		return d, nil
	})
}

// markDeleted откат создания: текущее состояние с deletedAt = now
func markDeleted[D any, P deletable[D]](d D) D {
	now := time.Now()
	P(&d).SetDeletedAt(&now)
	return d
}
