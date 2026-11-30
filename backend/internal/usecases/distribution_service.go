package usecases

import (
	"context"
	"errors"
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

// DistributionService распределение часов записей по преподавателям. Каждый вызов - один LogSet года
// записей; откат через LogSetService. Права (IsAdminOrEditor) проверяет вызывающий слой. Записи сервис
// не меняет. Часы больше плана, распределение на удалённой записи и на удалённого преподавателя разрешены;
// несуществующий преподаватель - models.ErrTeacherNotFound
type DistributionService struct {
	transactor       Transactor
	recordsRepo      RecordsRepository
	distributionRepo DistributionRepository
	teacherRepo      TeacherRepository
}

func NewDistributionService(transactor Transactor, recordsRepo RecordsRepository, distributionRepo DistributionRepository, teacherRepo TeacherRepository) *DistributionService {
	return &DistributionService{transactor: transactor, recordsRepo: recordsRepo, distributionRepo: distributionRepo, teacherRepo: teacherRepo}
}

// ensureTeachersExist проверяет, что преподаватели есть (удалённые тоже подходят)
func (s *DistributionService) ensureTeachersExist(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	teachers, err := s.teacherRepo.GetTeachersByIDs(ctx, ids, true)
	if err != nil {
		return err
	}
	found := make(map[uuid.UUID]bool, len(teachers))
	for _, t := range teachers {
		found[t.ID()] = true
	}
	for _, id := range ids {
		if !found[id] {
			return fmt.Errorf("%w: %v", models.ErrTeacherNotFound, id)
		}
	}
	return nil
}

// GetDistribution распределение записи; пустое, если его ещё нет
func (s *DistributionService) GetDistribution(ctx context.Context, recordID uuid.UUID) (*models.Distribution, error) {
	if _, err := s.recordsRepo.GetRecord(ctx, recordID); err != nil {
		return nil, err
	}
	return s.distributionRepo.GetDistribution(ctx, recordID)
}

// GetDistributions распределения записей года, в том числе удалённых записей
func (s *DistributionService) GetDistributions(ctx context.Context, yearID uuid.UUID) ([]models.Distribution, error) {
	return s.distributionRepo.GetDistributionsByYear(ctx, yearID)
}

// GetHistory история распределения записи
func (s *DistributionService) GetHistory(ctx context.Context, recordID uuid.UUID) ([]models.LogEntry[models.DistributionData], error) {
	return s.distributionRepo.GetEntityLogs(ctx, recordID)
}

// SetDistribution перезаписывает распределение записи целиком
func (s *DistributionService) SetDistribution(ctx context.Context, recordID uuid.UUID, data models.DistributionData) (*models.Distribution, error) {
	record, err := s.recordsRepo.GetRecord(ctx, recordID)
	if err != nil {
		return nil, err
	}
	var teacherIDs []uuid.UUID
	for _, hs := range data.TeachersHours() {
		for _, th := range hs {
			teacherIDs = append(teacherIDs, th.TeacherID())
		}
	}
	if err := s.ensureTeachersExist(ctx, teacherIDs); err != nil {
		return nil, err
	}
	yearID := record.YearID()
	_, err = inLogSet(ctx, s.transactor, models.LogSetKindUpdate, &yearID, func(ctx context.Context) error {
		return s.distributionRepo.SetStates(ctx, map[uuid.UUID]models.DistributionData{recordID: data})
	})
	if err != nil {
		return nil, err
	}
	return models.NewDistribution(recordID, data), nil
}

// BatchEdit массовая правка: один LogSet, по одному логу на каждую изменившуюся запись.
// Возвращает nil, если ничего не изменилось (LogSet не создаётся). Все записи должны быть из одного года
func (s *DistributionService) BatchEdit(ctx context.Context, batch DistributionBatch) (*models.LogSet, error) {
	if len(batch.Targets) == 0 || (batch.AssignTeacher == nil && !batch.ClearAssignments && batch.SetFlagged == nil) {
		return nil, fmt.Errorf("%w: empty batch", models.ErrBadRequest)
	}
	if batch.AssignTeacher != nil && batch.ClearAssignments {
		return nil, fmt.Errorf("%w: cannot assign and clear in one batch", models.ErrBadRequest)
	}
	if batch.AssignTeacher != nil {
		if err := s.ensureTeachersExist(ctx, []uuid.UUID{*batch.AssignTeacher}); err != nil {
			return nil, err
		}
	}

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

	// год записи не меняется, поэтому записи читаются до LogSet: ему нужен год
	records := make(map[uuid.UUID]*models.Record, len(order))
	var yearID uuid.UUID
	for i, recordID := range order {
		record, err := s.recordsRepo.GetRecord(ctx, recordID)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			yearID = record.YearID()
		} else if record.YearID() != yearID {
			return nil, fmt.Errorf("%w: records from different years", models.ErrBadRequest)
		}
		records[recordID] = record
	}

	logSet, err := inLogSet(ctx, s.transactor, models.LogSetKindBatchEdit, &yearID, func(ctx context.Context) error {
		current, err := s.distributionRepo.GetStates(ctx, order)
		if err != nil {
			return err
		}
		changed := map[uuid.UUID]models.DistributionData{}
		for _, recordID := range order {
			// распределения, которого ещё нет, нет и в current: нулевое значение - пустое распределение
			cur := current[recordID]
			th := cur.TeachersHours()
			flagged := cur.IsFlagged()
			for _, t := range types[recordID] {
				switch {
				case batch.ClearAssignments:
					delete(th, t)
				case batch.AssignTeacher != nil:
					th[t] = []models.TeacherHours{models.NewTeacherHours(*batch.AssignTeacher, records[recordID].Plan().HoursOf(t), batch.AssignIsExtra)}
				}
			}
			if batch.SetFlagged != nil {
				flagged = *batch.SetFlagged
			}
			if next := models.NewDistributionData(th, flagged); !next.Equal(cur) {
				changed[recordID] = next
			}
		}
		if len(changed) == 0 {
			return errNothingChanged
		}
		return s.distributionRepo.SetStates(ctx, changed)
	})
	if errors.Is(err, errNothingChanged) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return logSet, nil
}
