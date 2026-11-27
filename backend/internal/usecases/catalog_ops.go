package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// catalogOps операции справочников и годов: каждое изменение это одна операция без года (kind Edit)
// в одной транзакции. Write-точка домена это Apply*Actions репозитория: жёстких проверок нет.
// Откат через HistoryService.Revert
type catalogOps struct {
	transactor    Transactor
	operationRepo OperationRepository
}

// write создаёт операцию правки без года и выполняет fn с её id в той же транзакции
func (c catalogOps) write(ctx context.Context, fn func(ctx context.Context, operationID uuid.UUID) error) error {
	return c.transactor.WithTx(ctx, func(ctx context.Context) error {
		op, err := c.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), nil, "", models.OperationKindEdit, nil, nil))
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
// под новой операцией
func changeEntity[S any, A any](ctx context.Context, c catalogOps,
	get func(ctx context.Context) (*S, error),
	change func(s *S),
	action func(actionID, operationID uuid.UUID, s *S) *A,
	apply func(ctx context.Context, actions []*A) error,
) (*S, error) {
	var res *S
	err := c.write(ctx, func(ctx context.Context, operationID uuid.UUID) error {
		s, err := get(ctx)
		if err != nil {
			return err
		}
		change(s)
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
