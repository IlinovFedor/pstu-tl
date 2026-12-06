package httptransport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/IlinovFedor/pstu-tl/internal/chess"
	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// maxImportFileSize наибольший размер загружаемой шахматки
const maxImportFileSize = 20 << 20

// cellErrorCodes коды ошибок ячеек (ImportCellError.code): ошибки разбора chess и ошибка импорта
var cellErrorCodes = []struct {
	err  error
	code api.ImportCellErrorCode
}{
	{chess.ErrMissingColumn, api.ImportCellErrorCodeMissingColumn},
	{chess.ErrUnknownDepartment, api.ImportCellErrorCodeUnknownDepartment},
	{chess.ErrUnexpectedJob, api.ImportCellErrorCodeUnexpectedJob},
	{chess.ErrUnknownTeacher, api.ImportCellErrorCodeUnknownTeacher},
	{chess.ErrEmptyDiscipline, api.ImportCellErrorCodeEmptyDiscipline},
	{chess.ErrUnparsableGroupCell, api.ImportCellErrorCodeUnparsableGroupCell},
	{chess.ErrUnexpectedGroupType, api.ImportCellErrorCodeUnexpectedGroupType},
	{chess.ErrUnexpectedSubgroup, api.ImportCellErrorCodeUnexpectedSubgroup},
	{chess.ErrUnexpectedRecordType, api.ImportCellErrorCodeUnexpectedRecordType},
	{chess.ErrUnparsableNumber, api.ImportCellErrorCodeUnparsableNumber},
	{chess.ErrUnexpectedRequirement, api.ImportCellErrorCodeUnexpectedRequirement},
	{chess.ErrUnknownBuilding, api.ImportCellErrorCodeUnknownBuilding},
	{chess.ErrUnknownClassroom, api.ImportCellErrorCodeUnknownClassroom},
	{chess.ErrIncompleteClassroom, api.ImportCellErrorCodeIncompleteClassroom},
	{chess.ErrDuplicateTeacherColumn, api.ImportCellErrorCodeDuplicateTeacherColumn},
	{models.ErrTeacherNotFound, api.ImportCellErrorCodeTeacherNotFound},
}

func importCellError(c chess.CellError) (api.ImportCellError, error) {
	for _, e := range cellErrorCodes {
		if errors.Is(c.Err(), e.err) {
			return api.ImportCellError{Sheet: c.Sheet(), Cell: c.Cell(), Value: c.Value(), Code: e.code}, nil
		}
	}
	return api.ImportCellError{}, fmt.Errorf("unexpected cell error: %w", c)
}

// importError ответ 400 на models.ErrInvalidFileData: ошибки ячеек из *chess.ParseError в cells
func importError(err error) (*api.ImportError, error) {
	res := &api.ImportError{Code: api.ErrorCodeInvalidFileData, Message: api.NewOptString(err.Error())}
	var parseErr *chess.ParseError
	if errors.As(err, &parseErr) {
		cells, err := mapSlice(parseErr.Cells(), importCellError)
		if err != nil {
			return nil, err
		}
		res.Cells = cells
		// текст ParseError перечисляет все ячейки, они уже в cells
		res.Message = api.NewOptString(fmt.Sprintf("%v: %d cell errors", models.ErrInvalidFileData, len(cells)))
	}
	return res, nil
}

func fileImportData(d models.FileImportData) api.FileImportData {
	return api.FileImportData{
		Name:         d.Name(),
		Hash:         d.Hash(),
		TeacherHours: d.TeacherHours(),
		DeletedAt:    api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}
}

func fileImportResponse(f *models.FileImport) *api.FileImportResponse {
	d := fileImportData(f.Data())
	return &api.FileImportResponse{
		ID:           f.ID(),
		YearId:       f.YearID(),
		Name:         d.Name,
		Hash:         d.Hash,
		TeacherHours: d.TeacherHours,
		DeletedAt:    d.DeletedAt,
	}
}

// ImportFile загружает шахматку в год; файл больше maxImportFileSize - 400 badRequest,
// ошибки файла - ImportError
func (h *Handler) ImportFile(ctx context.Context, req *api.ImportFileReq, params api.ImportFileParams) (api.ImportFileRes, error) {
	data, err := io.ReadAll(io.LimitReader(req.File.File, maxImportFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read uploaded file: %w", err)
	}
	if len(data) > maxImportFileSize {
		return nil, fmt.Errorf("%w: file is larger than %d bytes", models.ErrBadRequest, maxImportFileSize)
	}
	file, logSet, err := h.s.Imports.ImportFile(ctx, params.YearId, data, req.File.Name, req.TeacherHours.Or(false))
	if errors.Is(err, models.ErrInvalidFileData) {
		return importError(err)
	}
	if err != nil {
		return nil, err
	}
	return &api.FileImportResult{File: *fileImportResponse(file), LogSetId: logSet.ID()}, nil
}

func (h *Handler) GetImportedFiles(ctx context.Context, params api.GetImportedFilesParams) (api.GetImportedFilesRes, error) {
	items, err := h.s.Imports.GetFiles(ctx, params.YearId, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetImportedFilesOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *fileImportResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetImportedFile(ctx context.Context, params api.GetImportedFileParams) (api.GetImportedFileRes, error) {
	file, err := h.s.Imports.GetFile(ctx, params.FileId)
	if err != nil {
		return nil, err
	}
	return fileImportResponse(file), nil
}

// DownloadImportedFile байты файла под именем, с которым его загрузили
func (h *Handler) DownloadImportedFile(ctx context.Context, params api.DownloadImportedFileParams) (api.DownloadImportedFileRes, error) {
	data, name, err := h.s.Imports.GetFileData(ctx, params.FileId)
	if err != nil {
		return nil, err
	}
	return &api.DownloadImportedFileOKHeaders{
		ContentDisposition: attachmentDisposition(name),
		Response:           api.DownloadImportedFileOK{Data: bytes.NewReader(data)},
	}, nil
}

// DeleteImportedFile удаляет файл откатом его импорта и возвращает операцию fileDelete
func (h *Handler) DeleteImportedFile(ctx context.Context, params api.DeleteImportedFileParams) (api.DeleteImportedFileRes, error) {
	logSet, err := h.s.LogSets.DeleteFile(ctx, params.FileId)
	if err != nil {
		return nil, err
	}
	return h.logSetResult(ctx, logSet.ID())
}

// RestoreImportedFile восстанавливает файл откатом его последнего удаления и возвращает операцию fileRestore
func (h *Handler) RestoreImportedFile(ctx context.Context, params api.RestoreImportedFileParams) (api.RestoreImportedFileRes, error) {
	logSet, err := h.s.LogSets.RestoreFile(ctx, params.FileId)
	if err != nil {
		return nil, err
	}
	return h.logSetResult(ctx, logSet.ID())
}

// fileImportLogChange изменение файла импорта: entity.name - имя файла
func fileImportLogChange(l models.Log[models.FileImportData]) api.FileImportLogChange {
	res := api.FileImportLogChange{
		EntityType: api.LogEntityTypeFileImport,
		Entity:     entityRef(l.EntityID(), l.New().Name(), l.New().DeletedAt()),
		Prev:       api.NilFileImportData{Null: true},
		New:        fileImportData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilFileImportData(fileImportData(prev))
	}
	return res
}

func (h *Handler) GetImportedFileHistory(ctx context.Context, params api.GetImportedFileHistoryParams) (api.GetImportedFileHistoryRes, error) {
	entries, err := h.s.Imports.GetHistory(ctx, params.FileId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.FileImportData]) (api.FileImportLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := fileImportLogChange(e.Log)
		return api.FileImportLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetImportedFileHistoryOKApplicationJSON(res)
	return &out, nil
}
