package usecases

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// RecordBatch массовая правка записей: преподаватели и пометка. Нужно задать хотя бы одно действие;
// AssignTeacher и ClearTeachers вместе не допускаются
type RecordBatch struct {
	RecordIDs []uuid.UUID
	// AssignTeacher заменяет назначения записи одним преподавателем на все часы записи
	AssignTeacher *uuid.UUID
	// AssignIsExtra часы назначения считаются доп. нагрузкой
	AssignIsExtra bool
	// ClearTeachers снимает все назначения записи
	ClearTeachers bool
	// SetFlagged ставит или снимает пометку записи
	SetFlagged *bool
}

// RecordService правки записей (строк шахматки) человеком: создание, изменение, удаление, восстановление,
// массовая правка преподавателей. Каждый вызов - один LogSet года записи; откат через LogSetService.
// Права (IsAdminOrDispatcher) проверяет вызывающий слой. Часы преподавателей больше часов записи, назначения
// на удалённой записи и на удалённого преподавателя разрешены; пользователь, которого нет или который
// не преподаватель (роль не должность), - models.ErrTeacherNotFound
type RecordService struct {
	transactor  Transactor
	recordsRepo RecordsRepository
	userRepo    UserRepository
}

func NewRecordService(transactor Transactor, recordsRepo RecordsRepository, userRepo UserRepository) *RecordService {
	return &RecordService{transactor: transactor, recordsRepo: recordsRepo, userRepo: userRepo}
}

// GetRecords записи года; года нет - models.ErrUnknownYear
func (s *RecordService) GetRecords(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error) {
	return s.recordsRepo.GetRecordsByYear(ctx, yearID, showDeleted)
}

func (s *RecordService) GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	return s.recordsRepo.GetRecord(ctx, id)
}

// GetHistory история одной записи
func (s *RecordService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.RecordData], error) {
	return entityHistory(ctx, s.recordsRepo, id, models.ErrUnknownRecord)
}

// ensureTeachersExist проверяет, что пользователи есть и они преподаватели (удалённые тоже подходят)
func (s *RecordService) ensureTeachersExist(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	users, err := s.userRepo.GetUsersByIDs(ctx, ids)
	if err != nil {
		return err
	}
	found := make(map[uuid.UUID]bool, len(users))
	for _, u := range users {
		found[u.ID()] = u.IsTeacher()
	}
	for _, id := range ids {
		if !found[id] {
			return fmt.Errorf("%w: %v", models.ErrTeacherNotFound, id)
		}
	}
	return nil
}

// checkRecord проверяет преподавателей назначений (models.ErrTeacherNotFound): роль внешним ключом не
// выразить. Один преподаватель дважды с тем же isExtra - models.ErrBadRequest. Год, дисциплину, группы
// и аудиторию проверяют внешние ключи (models.ErrUnknown* из репозитория; удалённые допустимы)
func (s *RecordService) checkRecord(ctx context.Context, data models.RecordData) error {
	type key struct {
		teacherID uuid.UUID
		isExtra   bool
	}
	seen := map[key]bool{}
	var ids []uuid.UUID
	for _, t := range data.Teachers() {
		k := key{t.TeacherID(), t.IsExtra()}
		if seen[k] {
			return fmt.Errorf("%w: teacher %v is assigned twice with isExtra=%v", models.ErrBadRequest, t.TeacherID(), t.IsExtra())
		}
		seen[k] = true
		ids = append(ids, t.TeacherID())
	}
	return s.ensureTeachersExist(ctx, ids)
}

// CreateRecord создаёт запись в году; deletedAt данных игнорируется
func (s *RecordService) CreateRecord(ctx context.Context, yearID uuid.UUID, data models.RecordData) (*models.Record, error) {
	if err := s.checkRecord(ctx, data); err != nil {
		return nil, err
	}
	data.SetDeletedAt(nil)
	record := models.NewRecord(uuid.NewV7(), yearID, data)
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
		return s.recordsRepo.InsertRecords(ctx, []*models.Record{record})
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

// UpdateRecord заменяет данные записи целиком, вместе с преподавателями и пометкой.
// Удалённая запись остаётся удалённой
func (s *RecordService) UpdateRecord(ctx context.Context, id uuid.UUID, data models.RecordData) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkRecord(ctx, data); err != nil {
		return nil, err
	}
	yearID := record.YearID()
	_, err = inLogSet(ctx, s.transactor, models.LogSetKindUpdate, &yearID, func(ctx context.Context) error {
		states, err := s.recordsRepo.GetStates(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		current, ok := states[id]
		if !ok {
			return models.ErrUnknownRecord
		}
		data.SetDeletedAt(current.DeletedAt())
		return s.recordsRepo.SetStates(ctx, map[uuid.UUID]models.RecordData{id: data})
	})
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}

// DeleteRecord мягко удаляет запись. Назначения остаются и в нагрузку не считаются, пока запись удалена
func (s *RecordService) DeleteRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	yearID := record.YearID()
	data, err := softDelete(ctx, s.transactor, s.recordsRepo, &yearID, id, models.ErrUnknownRecord)
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}

// RestoreRecord восстанавливает удалённую запись
func (s *RecordService) RestoreRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	yearID := record.YearID()
	data, err := restore(ctx, s.transactor, s.recordsRepo, &yearID, id, models.ErrUnknownRecord)
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}

// BatchEdit массовая правка: один LogSet, по одному логу на каждую изменившуюся запись.
// Возвращает nil, если ничего не изменилось (LogSet не создаётся). Все записи должны быть из одного года
func (s *RecordService) BatchEdit(ctx context.Context, batch RecordBatch) (*models.LogSet, error) {
	if len(batch.RecordIDs) == 0 || (batch.AssignTeacher == nil && !batch.ClearTeachers && batch.SetFlagged == nil) {
		return nil, fmt.Errorf("%w: empty batch", models.ErrBadRequest)
	}
	if batch.AssignTeacher != nil && batch.ClearTeachers {
		return nil, fmt.Errorf("%w: cannot assign and clear in one batch", models.ErrBadRequest)
	}
	if batch.AssignTeacher != nil {
		if err := s.ensureTeachersExist(ctx, []uuid.UUID{*batch.AssignTeacher}); err != nil {
			return nil, err
		}
	}

	var ids []uuid.UUID
	for _, id := range batch.RecordIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	// год записи не меняется, поэтому записи читаются до LogSet: ему нужен год
	var yearID uuid.UUID
	for i, id := range ids {
		record, err := s.recordsRepo.GetRecord(ctx, id)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			yearID = record.YearID()
		} else if record.YearID() != yearID {
			return nil, fmt.Errorf("%w: records from different years", models.ErrBadRequest)
		}
	}

	logSet, err := inLogSet(ctx, s.transactor, models.LogSetKindBatchEdit, &yearID, func(ctx context.Context) error {
		current, err := s.recordsRepo.GetStates(ctx, ids)
		if err != nil {
			return err
		}
		changed := map[uuid.UUID]models.RecordData{}
		for _, id := range ids {
			cur, ok := current[id]
			if !ok {
				return models.ErrUnknownRecord
			}
			next := cur
			switch {
			case batch.ClearTeachers:
				next.SetTeachers(nil)
			case batch.AssignTeacher != nil:
				next.SetTeachers([]models.TeacherHours{models.NewTeacherHours(*batch.AssignTeacher, cur.Hours(), batch.AssignIsExtra)})
			}
			if batch.SetFlagged != nil {
				next.SetFlagged(*batch.SetFlagged)
			}
			if next.IsFlagged() != cur.IsFlagged() || !slices.Equal(next.Teachers(), cur.Teachers()) {
				changed[id] = next
			}
		}
		if len(changed) == 0 {
			return nil
		}
		return s.recordsRepo.SetStates(ctx, changed)
	})
	if err != nil {
		return nil, err
	}
	return logSet, nil
}
