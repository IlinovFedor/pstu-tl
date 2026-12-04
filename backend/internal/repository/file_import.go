package repository

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.FileImportRepository = (*FileImportRepository)(nil)

// FileImportRepository файлы импорта РНК. Байты файла хранит FileStorage, в БД только описание
type FileImportRepository struct {
	logStore[models.FileImportData]
	db *DB
}

func NewFileImportRepository(db *DB) *FileImportRepository {
	return &FileImportRepository{
		logStore: logStore[models.FileImportData]{db: db, domain: sqlcgen.LogDomainFileImport, decode: decodeSnapshot(fileImportData)},
		db:       db,
	}
}

func fileImportData(r sqlcgen.FileImport) (models.FileImportData, error) {
	mode, err := importModes.goValue(r.Mode)
	if err != nil {
		return models.FileImportData{}, err
	}
	forms, err := mapSlice(r.ZeroForms, studyForms.goValue)
	if err != nil {
		return models.FileImportData{}, err
	}
	return models.NewFileImportData(r.Name, r.Hash, models.NewImportOptions(mode, forms), r.DeletedAt), nil
}

func toFileImport(r sqlcgen.FileImport) (models.FileImport, error) {
	d, err := fileImportData(r)
	if err != nil {
		return models.FileImport{}, err
	}
	return *models.NewFileImport(r.ID, r.YearID, d), nil
}

func fileImportRow(id, yearID uuid.UUID, d models.FileImportData) (sqlcgen.FileImport, error) {
	mode, err := importModes.pg(d.Options().Mode())
	if err != nil {
		return sqlcgen.FileImport{}, err
	}
	forms, err := mapSlice(d.Options().ZeroForms(), studyForms.pg)
	if err != nil {
		return sqlcgen.FileImport{}, err
	}
	return sqlcgen.FileImport{
		ID: id, YearID: yearID, Name: d.Name(), Hash: d.Hash(), Mode: mode, ZeroForms: forms, DeletedAt: d.DeletedAt(),
	}, nil
}

func (r *FileImportRepository) InsertFileImport(ctx context.Context, fileImport *models.FileImport) error {
	row, err := fileImportRow(fileImport.ID(), fileImport.YearID(), fileImport.Data())
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).InsertFileImport(ctx, sqlcgen.InsertFileImportParams(row)))
}

func (r *FileImportRepository) GetFileImport(ctx context.Context, id uuid.UUID) (*models.FileImport, error) {
	row, err := r.db.q(ctx).GetFileImport(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrFileNotFound)
	}
	f, err := toFileImport(row)
	return &f, err
}

// GetFileImportData байтов в БД нет (ADR 0004): их отдаёт FileStorage по id файла
func (r *FileImportRepository) GetFileImportData(_ context.Context, id uuid.UUID) ([]byte, error) {
	return nil, fmt.Errorf("%w: file import %v: data is kept in FileStorage, not in the database", errors.ErrUnsupported, id)
}

func (r *FileImportRepository) GetFileImportByHash(ctx context.Context, yearID uuid.UUID, hash string) (*models.FileImport, error) {
	row, err := r.db.q(ctx).GetFileImportByHash(ctx, sqlcgen.GetFileImportByHashParams{YearID: yearID, Hash: hash})
	if err != nil {
		return nil, notFound(err, models.ErrFileNotFound)
	}
	f, err := toFileImport(row)
	return &f, err
}

func (r *FileImportRepository) GetFileImportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	rows, err := r.db.q(ctx).GetFileImportsByYear(ctx, sqlcgen.GetFileImportsByYearParams{YearID: yearID, ShowDeleted: showDeleted})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toFileImport)
}

func (r *FileImportRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.FileImportData, error) {
	rows, err := r.db.q(ctx).GetFileImportStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.FileImportData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = fileImportData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// SetStates меняет только deletedAt: остальное у файла неизменно (поколоночные права сервиса)
func (r *FileImportRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.FileImportData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, func(id uuid.UUID, d models.FileImportData) (sqlcgen.FileImport, error) {
		return fileImportRow(id, uuid.Nil(), d)
	})
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetFileImportStates(ctx, data))
}
