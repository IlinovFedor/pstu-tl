package usecases

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DistributionTarget пара «запись + вид нагрузки» массовой правки
type DistributionTarget struct {
	RecordID uuid.UUID
	Type     models.RecordType
}

// DistributionBatch массовая правка распределения. Нужно задать хотя бы одно из полей;
// AssignTeacher и ClearAssignments вместе не допускаются
type DistributionBatch struct {
	Targets []DistributionTarget
	// AssignTeacher заменяет назначения вида одним преподавателем на все плановые часы этого вида
	AssignTeacher *uuid.UUID
	// AssignIsExtra часы назначения считаются доп. нагрузкой
	AssignIsExtra bool
	// ClearAssignments снимает все назначения указанных видов
	ClearAssignments bool
	// SetFlagged ставит или снимает flagged у записей из Targets (вид не важен)
	SetFlagged *bool
}

// DistributionService распределение часов записей по преподавателям. Каждый вызов это одна Operation.
// Права (IsAdminOrEditor) проверяет вызывающий слой. Записи сервис не меняет.
// Часы больше плана и распределение на удалённой записи разрешены
type DistributionService struct {
	transactor       Transactor
	recordsRepo      RecordsRepository
	distributionRepo DistributionRepository
	operationRepo    OperationRepository
}

func NewDistributionService(transactor Transactor, recordsRepo RecordsRepository, distributionRepo DistributionRepository, operationRepo OperationRepository) *DistributionService {
	return &DistributionService{transactor: transactor, recordsRepo: recordsRepo, distributionRepo: distributionRepo, operationRepo: operationRepo}
}

// GetDistribution распределение записи; пустое, если его ещё нет
func (s *DistributionService) GetDistribution(ctx context.Context, recordID uuid.UUID) (*models.Distribution, error) {
	if _, err := s.recordsRepo.GetRecord(ctx, recordID); err != nil {
		return nil, err
	}
	return s.distributionRepo.GetDistribution(ctx, recordID)
}

// GetDistributions распределения записей года, в том числе удалённых записей
func (s *DistributionService) GetDistributions(ctx context.Context, yearName int) ([]models.Distribution, error) {
	return s.distributionRepo.GetDistributionsByYear(ctx, yearName)
}

func (s *DistributionService) GetHistory(ctx context.Context, recordID uuid.UUID) ([]models.DistributionAction, error) {
	return s.distributionRepo.GetDistributionActions(ctx, recordID)
}

func (s *DistributionService) GetHistoryByYear(ctx context.Context, yearName int) ([]models.DistributionAction, error) {
	return s.distributionRepo.GetDistributionsActionsByYear(ctx, yearName)
}

// SetDistribution перезаписывает распределение записи целиком
func (s *DistributionService) SetDistribution(ctx context.Context,
	recordID uuid.UUID, teachersHours map[models.RecordType][]models.TeacherHours, flagged bool,
) (*models.Distribution, error) {
	var res *models.Distribution
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		record, err := s.recordsRepo.GetRecord(ctx, recordID)
		if err != nil {
			return err
		}
		op, err := s.insertOperation(ctx, record.YearName(), models.OperationKindEdit, nil)
		if err != nil {
			return err
		}
		action := models.NewDistributionAction(uuid.NewV7(), op.ID(), recordID, nil, teachersHours, flagged)
		if err := s.distributionRepo.ApplyDistributionActions(ctx, []*models.DistributionAction{action}); err != nil {
			return err
		}
		d := action.NewDistribution()
		res = &d
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// BatchEdit массовая правка: одна Operation, по одному действию на каждую изменившуюся запись.
// Возвращает nil, если ничего не изменилось (операция не создаётся). Все записи должны быть из одного года
func (s *DistributionService) BatchEdit(ctx context.Context, batch DistributionBatch) (*models.Operation, error) {
	if len(batch.Targets) == 0 || (batch.AssignTeacher == nil && !batch.ClearAssignments && batch.SetFlagged == nil) {
		return nil, fmt.Errorf("%w: empty batch", models.ErrBadRequest)
	}
	if batch.AssignTeacher != nil && batch.ClearAssignments {
		return nil, fmt.Errorf("%w: cannot assign and clear in one batch", models.ErrBadRequest)
	}

	var res *models.Operation
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		// цели по записям в порядке первого появления
		var order []uuid.UUID
		types := map[uuid.UUID][]models.RecordType{}
		for _, t := range batch.Targets {
			if _, ok := types[t.RecordID]; !ok {
				order = append(order, t.RecordID)
			}
			if !slices.Contains(types[t.RecordID], t.Type) {
				types[t.RecordID] = append(types[t.RecordID], t.Type)
			}
		}

		yearName := 0
		var changed []*models.DistributionAction
		opID := uuid.NewV7()
		for i, recordID := range order {
			record, err := s.recordsRepo.GetRecord(ctx, recordID)
			if err != nil {
				return err
			}
			if i == 0 {
				yearName = record.YearName()
			} else if record.YearName() != yearName {
				return fmt.Errorf("%w: records from different years", models.ErrBadRequest)
			}
			current, err := s.distributionRepo.GetDistribution(ctx, recordID)
			if err != nil {
				return err
			}

			th := current.TeachersHours()
			flagged := current.IsFlagged()
			for _, t := range types[recordID] {
				switch {
				case batch.ClearAssignments:
					delete(th, t)
				case batch.AssignTeacher != nil:
					th[t] = []models.TeacherHours{models.NewTeacherHours(*batch.AssignTeacher, record.Plan().HoursOf(t), batch.AssignIsExtra)}
				}
			}
			if batch.SetFlagged != nil {
				flagged = *batch.SetFlagged
			}

			next := models.NewDistribution(recordID, th, flagged)
			if next.Equal(*current) {
				continue
			}
			changed = append(changed, models.NewDistributionAction(uuid.NewV7(), opID, recordID, nil, next.TeachersHours(), next.IsFlagged()))
		}
		if len(changed) == 0 {
			return nil
		}

		saved, err := s.operationRepo.InsertOperation(ctx, models.NewOperation(opID, yearName, "", models.OperationKindBatchEdit, nil, nil))
		if err != nil {
			return err
		}
		if err := s.distributionRepo.ApplyDistributionActions(ctx, changed); err != nil {
			return err
		}
		res = saved
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *DistributionService) insertOperation(ctx context.Context, yearName int, kind models.OperationKind, reverts *uuid.UUID) (*models.Operation, error) {
	return s.operationRepo.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), yearName, "", kind, nil, reverts))
}

// RevertOperation откатывает операцию человека над распределением. Правила как у RecordService.RevertOperation:
// все действия операции на вершинах стеков своих записей, иначе models.ErrCannotRevertAction целиком
func (s *DistributionService) RevertOperation(ctx context.Context, operationID uuid.UUID) (*models.Operation, error) {
	var res *models.Operation
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		op, err := s.operationRepo.GetOperation(ctx, operationID)
		if err != nil {
			return err
		}
		if !op.IsHuman() {
			return fmt.Errorf("%w: operation %v is not a manual edit", models.ErrCannotRevertAction, operationID)
		}
		actions, err := s.distributionRepo.GetDistributionActionsByOperation(ctx, operationID)
		if err != nil {
			return err
		}
		if len(actions) == 0 {
			return fmt.Errorf("%w: operation %v has no distribution actions", models.ErrCannotRevertAction, operationID)
		}

		reverts := make([]*models.DistributionAction, 0, len(actions))
		revertOpID := uuid.NewV7()
		for _, a := range actions {
			history, err := s.distributionRepo.GetDistributionActions(ctx, a.RecordID())
			if err != nil {
				return err
			}
			stack, err := models.NewDistributionStack(history)
			if err != nil {
				return err
			}
			if !stack.IsOnTop(a.ID()) {
				return fmt.Errorf("%w: distribution of record %v was changed after operation %v", models.ErrCannotRevertAction, a.RecordID(), operationID)
			}
			state, ok, err := stack.StateBefore(a.ID())
			if err != nil {
				return err
			}
			if !ok {
				// стек пуст: распределения нет
				state = *models.NewDistribution(a.RecordID(), nil, false)
			}
			id := a.ID()
			reverts = append(reverts, models.NewDistributionAction(uuid.NewV7(), revertOpID, a.RecordID(), &id, state.TeachersHours(), state.IsFlagged()))
		}

		saved, err := s.operationRepo.InsertOperation(ctx, models.NewOperation(revertOpID, op.YearName(), "", models.OperationKindRevert, nil, &operationID))
		if err != nil {
			return err
		}
		if err := s.distributionRepo.ApplyDistributionActions(ctx, reverts); err != nil {
			return err
		}
		res = saved
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
