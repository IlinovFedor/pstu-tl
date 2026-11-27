package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// catalogOps операции справочников и годов: каждое изменение это одна операция правки (kind Edit)
// в одной транзакции под мьютексом своей области. У справочников операция без года под мьютексом
// справочников, у года (forYear) операция этого года под его мьютексом. Write-точка домена это
// Apply*Actions репозитория: жёстких проверок нет. Откат через HistoryService.Revert
type catalogOps struct {
	transactor    Transactor
	locks         *Locks
	operationRepo OperationRepository
	yearID        *uuid.UUID // nil у справочников
}

func newCatalogOps(transactor Transactor, locks *Locks, operationRepo OperationRepository) catalogOps {
	return catalogOps{transactor: transactor, locks: locks, operationRepo: operationRepo}
}

// forYear операции изменения самого года yearID: операция этого года под его мьютексом
func (c catalogOps) forYear(yearID uuid.UUID) catalogOps {
	c.yearID = &yearID
	return c
}

// write под мьютексом области создаёт операцию правки и выполняет fn с её id в той же транзакции
func (c catalogOps) write(ctx context.Context, fn func(ctx context.Context, operationID uuid.UUID) error) error {
	var unlock func()
	if c.yearID != nil {
		unlock = c.locks.Year(*c.yearID)
	} else {
		unlock = c.locks.Catalogs()
	}
	defer unlock()
	return c.transactor.WithTx(ctx, func(ctx context.Context) error {
		op, err := c.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), c.yearID, "", models.OperationKindEdit, nil, nil))
		if err != nil {
			return fmt.Errorf("failed to insert operation: %w", err)
		}
		return fn(ctx, op.Id())
	})
}

// insertEntity создание сущности одной операцией; insert пишет действие создания
func insertEntity[S any](ctx context.Context, c catalogOps,
	insert func(ctx context.Context, operationID uuid.UUID) (*S, error),
) (*S, error) {
	var res *S
	err := c.write(ctx, func(ctx context.Context, operationID uuid.UUID) error {
		var err error
		res, err = insert(ctx, operationID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// changeEntity читает сущность, меняет её через change и пишет одно действие с новым состоянием
// под новой операцией. Ошибка change отменяет операцию
func changeEntity[S any, A any](ctx context.Context, c catalogOps,
	get func(ctx context.Context) (*S, error),
	change func(s *S) error,
	action func(actionID, operationID uuid.UUID, s *S) *A,
	apply func(ctx context.Context, actions []*A) error,
) (*S, error) {
	var res *S
	err := c.write(ctx, func(ctx context.Context, operationID uuid.UUID) error {
		s, err := get(ctx)
		if err != nil {
			return err
		}
		if err := change(s); err != nil {
			return err
		}
		if err := apply(ctx, []*A{action(uuid.NewV7(), operationID, s)}); err != nil {
			return err
		}
		res = s
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// deletedNow время мягкого удаления
func deletedNow() *time.Time {
	now := time.Now().UTC()
	return &now
}

// setDeleted мягкое удаление (deleted) или восстановление сущности с текущим deletedAt current.
// Повторное удаление или восстановление живой: models.ErrBadRequest, как у записей
func setDeleted(current *time.Time, deleted bool, set func(*time.Time)) error {
	switch {
	case deleted && current != nil:
		return fmt.Errorf("%w: already deleted", models.ErrBadRequest)
	case !deleted && current == nil:
		return fmt.Errorf("%w: not deleted", models.ErrBadRequest)
	case deleted:
		set(deletedNow())
	default:
		set(nil)
	}
	return nil
}

// update правка без ошибок для changeEntity
func update[S any](fn func(s *S)) func(s *S) error {
	return func(s *S) error {
		fn(s)
		return nil
	}
}
