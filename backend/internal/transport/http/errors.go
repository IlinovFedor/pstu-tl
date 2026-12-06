package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	ht "github.com/ogen-go/ogen/http"
	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/ogen-go/ogen/validate"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// errorStatus статус и код ответа на ошибку models
type errorStatus struct {
	err    error
	status int
	code   api.ErrorCode
}

// errorStatuses ошибки models по порядку проверки errors.Is. Ошибки без строки здесь - 500 internal
var errorStatuses = []errorStatus{
	{models.ErrUnauthorized, http.StatusUnauthorized, api.ErrorCodeUnauthorized},
	{models.ErrForbidden, http.StatusForbidden, api.ErrorCodeForbidden},

	{models.ErrUnknownYear, http.StatusNotFound, api.ErrorCodeUnknownYear},
	{models.ErrTeacherNotFound, http.StatusNotFound, api.ErrorCodeTeacherNotFound},
	{models.ErrUnknownYearTeacher, http.StatusNotFound, api.ErrorCodeUnknownYearTeacher},
	{models.ErrUnknownGroup, http.StatusNotFound, api.ErrorCodeUnknownGroup},
	{models.ErrUnknownDiscipline, http.StatusNotFound, api.ErrorCodeUnknownDiscipline},
	{models.ErrUnknownFaculty, http.StatusNotFound, api.ErrorCodeUnknownFaculty},
	{models.ErrUnknownSpecialization, http.StatusNotFound, api.ErrorCodeUnknownSpecialization},
	{models.ErrUnknownDepartment, http.StatusNotFound, api.ErrorCodeUnknownDepartment},
	{models.ErrUnknownBuilding, http.StatusNotFound, api.ErrorCodeUnknownBuilding},
	{models.ErrUnknownClassroom, http.StatusNotFound, api.ErrorCodeUnknownClassroom},
	{models.ErrUnknownUser, http.StatusNotFound, api.ErrorCodeUnknownUser},
	{models.ErrFileNotFound, http.StatusNotFound, api.ErrorCodeFileNotFound},
	{models.ErrUnknownRecord, http.StatusNotFound, api.ErrorCodeUnknownRecord},
	{models.ErrUnknownLogSet, http.StatusNotFound, api.ErrorCodeUnknownLogSet},

	{models.ErrCannotRevert, http.StatusConflict, api.ErrorCodeCannotRevert},
	{models.ErrDuplicateFileName, http.StatusConflict, api.ErrorCodeDuplicateFileName},
	{models.ErrDuplicateFileData, http.StatusConflict, api.ErrorCodeDuplicateFileData},
	{models.ErrLiveFileExists, http.StatusConflict, api.ErrorCodeLiveFileExists},
	{models.ErrDuplicateLogin, http.StatusConflict, api.ErrorCodeDuplicateLogin},
	{models.ErrDuplicateName, http.StatusConflict, api.ErrorCodeDuplicateName},
	{models.ErrTeacherHasHours, http.StatusConflict, api.ErrorCodeTeacherHasHours},
	{models.ErrAlreadyInYear, http.StatusConflict, api.ErrorCodeAlreadyInYear},

	{models.ErrInvalidFileData, http.StatusBadRequest, api.ErrorCodeInvalidFileData},
	{models.ErrJobRequired, http.StatusBadRequest, api.ErrorCodeJobRequired},
	{models.ErrUnexpectedGroupType, http.StatusBadRequest, api.ErrorCodeBadRequest},
	{models.ErrBadRequest, http.StatusBadRequest, api.ErrorCodeBadRequest},
}

// statusOf статус и код ответа на err; ok false - внутренняя ошибка
func statusOf(err error) (status int, code api.ErrorCode, ok bool) {
	var (
		ctErr   *validate.InvalidContentTypeError
		ogenErr ogenerrors.Error
	)
	switch {
	case errors.Is(err, ht.ErrNotImplemented):
		return http.StatusNotImplemented, api.ErrorCodeNotImplemented, true
	case errors.As(err, &ctErr):
		return http.StatusUnsupportedMediaType, api.ErrorCodeBadRequest, true
	case errors.As(err, &ogenErr):
		// разбор и проверка запроса по схеме (400), нет куки сессии (401)
		if ogenErr.Code() == http.StatusUnauthorized {
			return http.StatusUnauthorized, api.ErrorCodeUnauthorized, true
		}
		return ogenErr.Code(), api.ErrorCodeBadRequest, true
	}
	for _, s := range errorStatuses {
		if errors.Is(err, s.err) {
			return s.status, s.code, true
		}
	}
	return http.StatusInternalServerError, api.ErrorCodeInternal, false
}

// handleError ответ на ошибку хендлера или ogen: Error с кодом. Текст внутренней ошибки только в лог
func handleError(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) {
	status, code, ok := statusOf(err)
	if !ok {
		slog.ErrorContext(ctx, "request failed", slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Any("error", err))
		writeInternal(w)
		return
	}
	writeError(w, status, code, err.Error())
}

func writeInternal(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, api.ErrorCodeInternal, "internal server error")
}

func writeError(w http.ResponseWriter, status int, code api.ErrorCode, message string) {
	body := &api.Error{Code: code}
	if message != "" {
		body.Message = api.NewOptString(message)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
