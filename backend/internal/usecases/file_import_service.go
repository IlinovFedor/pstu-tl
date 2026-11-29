package usecases

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FileImportService загрузка РНК, удаление и восстановление файлов.
// Импорт, удаление и восстановление в одном году идут под мьютексом года (LogSetService.lockYear) и в одной транзакции
type FileImportService struct {
	transactor          Transactor
	yearRepo            YearRepository
	fileRepo            FileImportRepository
	disciplineRepo      DisciplineRepository
	facultyRepo         FacultyRepository
	specializationsRepo SpecializationRepository
	departmentRepo      DepartmentRepository
	groupRepo           GroupRepository
	recordsRepo         RecordsRepository
	logSets             *LogSetService
	storage             FileStorage
}

// ImportFile загружает РНК в год одним LogSet вида Import. При любой ошибке возвращает nil. Реализует задача 02
func (f *FileImportService) ImportFile(ctx context.Context,
	yearID uuid.UUID,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, error) {
	return nil, errors.ErrUnsupported
}

func (f *FileImportService) GetFiles(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	return f.fileRepo.GetFileImportsByYear(ctx, yearID, showDeleted)
}

func (f *FileImportService) GetFile(ctx context.Context, id uuid.UUID) (*models.FileImport, error) {
	return f.fileRepo.GetFileImport(ctx, id)
}

func (f *FileImportService) GetFileData(ctx context.Context, id uuid.UUID) ([]byte, string, error) {
	data, err := f.storage.GetFile(id)
	if err != nil {
		return nil, "", fmt.Errorf("cannot get file data: %w", err)
	}
	fileImport, err := f.fileRepo.GetFileImport(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return data, fileImport.Name(), nil
}

// DeleteFile удаляет файл вместе с его изменениями записей и справочников: откатывает LogSet импорта.
// Более поздние правки этих сущностей перезаписываются, но остаются в логе
func (f *FileImportService) DeleteFile(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	return f.logSets.DeleteFile(ctx, id)
}

// RestoreFile восстанавливает файл: откатывает LogSet его последнего удаления
func (f *FileImportService) RestoreFile(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	return f.logSets.RestoreFile(ctx, id)
}

// GetHistory история файла: импорт, удаления и восстановления
func (f *FileImportService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.FileImportData], error) {
	return f.fileRepo.GetEntityLogs(ctx, id)
}

// intern возвращает уже известный объект с тем же значением или запоминает новый
func intern[T comparable](m map[T]*T, v *T) *T {
	if ref, ok := m[*v]; ok {
		return ref
	}
	m[*v] = v
	return v
}

// upsertBatch отправляет все значения map одной пачкой. Репозиторий обязан вернуть результаты
// в том же порядке, что и входные данные: i-й результат записывается в i-й переданный объект
func upsertBatch[K comparable, M any](
	ctx context.Context,
	items map[K]*K,
	model func(*K) *M,
	upsert func(context.Context, []*M) ([]M, error),
) error {
	batch := make([]*M, 0, len(items))
	for _, item := range items {
		batch = append(batch, model(item))
	}

	upserted, err := upsert(ctx, batch)
	if err != nil {
		return err
	}
	if len(upserted) != len(batch) {
		return fmt.Errorf("repository returned %d items, expected %d", len(upserted), len(batch))
	}
	for i := range batch {
		*batch[i] = upserted[i]
	}
	return nil
}
