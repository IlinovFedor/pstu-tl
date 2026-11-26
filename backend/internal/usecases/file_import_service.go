package usecases

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FileImportService загрузка РНК, удаление и восстановление файлов.
// Импорт, удаление и восстановление в одном году идут под мьютексом года и в одной транзакции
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
	operationRepo       OperationRepository
	storage             FileStorage

	yearLocksMu sync.Mutex
	yearLocks   map[int]*sync.Mutex
}

// lockYear берёт мьютекс года и возвращает функцию его освобождения
func (f *FileImportService) lockYear(yearName int) func() {
	f.yearLocksMu.Lock()
	if f.yearLocks == nil {
		f.yearLocks = map[int]*sync.Mutex{}
	}
	mu, ok := f.yearLocks[yearName]
	if !ok {
		mu = &sync.Mutex{}
		f.yearLocks[yearName] = mu
	}
	f.yearLocksMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// ImportFile загружает РНК в год. При любой ошибке возвращает nil. Реализует задача 02
func (f *FileImportService) ImportFile(ctx context.Context,
	yearName int,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, error) {
	return nil, errors.ErrUnsupported
}

func (f *FileImportService) GetFiles(ctx context.Context, year int, showDeleted bool) ([]models.FileImport, error) {
	return f.fileRepo.GetFilesImportsByYearName(ctx, showDeleted, year)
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

// DeleteFile удаляет последний действующий файл года вместе с его действиями на записях.
// Реализует задача 02
func (f *FileImportService) DeleteFile(ctx context.Context, id uuid.UUID) (*models.Operation, error) {
	return nil, errors.ErrUnsupported
}

// RestoreFile восстанавливает последний удалённый файл года. Реализует задача 02
func (f *FileImportService) RestoreFile(ctx context.Context, id uuid.UUID) (*models.Operation, error) {
	return nil, errors.ErrUnsupported
}

func (f *FileImportService) GetHistoryByYear(ctx context.Context, year int) ([]models.FileImportAction, error) {
	return f.fileRepo.GetFilesImportsActionsByYearName(ctx, year)
}

func (f *FileImportService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.FileImportAction, error) {
	return f.fileRepo.GetFileImportActions(ctx, id)
}

// RevertAction откат действия файла сводится к удалению или восстановлению. Реализует задача 02
func (f *FileImportService) RevertAction(ctx context.Context, actionID uuid.UUID) (*models.Operation, error) {
	return nil, errors.ErrUnsupported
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
