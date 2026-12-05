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

// errorStatuses ошибки models по порядку проверки errors.Is. Ошибки без строки здесь - 500 codeInternal
var errorStatuses = []errorStatus{
	{models.ErrUnauthorized, http.StatusUnauthorized, api.ErrorCodeCodeUnauthorized},
	{models.ErrForbidden, http.StatusForbidden, api.ErrorCodeCodeForbidden},

	{models.ErrUnknownYear, http.StatusNotFound, api.ErrorCodeCodeUnknownYear},
	{models.ErrTeacherNotFound, http.StatusNotFound, api.ErrorCodeCodeTeacherNotFound},
	{models.ErrUnknownGroup, http.StatusNotFound, api.ErrorCodeCodeUnknownGroup},
	{models.ErrUnknownDiscipline, http.StatusNotFound, api.ErrorCodeCodeUnknownDiscipline},
	{models.ErrUnknownFaculty, http.StatusNotFound, api.ErrorCodeCodeUnknownFaculty},
	{models.ErrUnknownSpecialization, http.StatusNotFound, api.ErrorCodeCodeUnknownSpecialization},
	{models.ErrUnknownDepartment, http.StatusNotFound, api.ErrorCodeCodeUnknownDepartment},
	{models.ErrUnknownBuilding, http.StatusNotFound, api.ErrorCodeCodeUnknownBuilding},
	{models.ErrUnknownClassroom, http.StatusNotFound, api.ErrorCodeCodeUnknownClassroom},
	{models.ErrUnknownUser, http.StatusNotFound, api.ErrorCodeCodeUnknownUser},
	{models.ErrFileNotFound, http.StatusNotFound, api.ErrorCodeCodeFileNotFound},
	{models.ErrUnknownRecord, http.StatusNotFound, api.ErrorCodeCodeUnknownRecord},
	{models.ErrUnknownLogSet, http.StatusNotFound, api.ErrorCodeCodeUnknownLogSet},

	{models.ErrCannotRevert, http.StatusConflict, api.ErrorCodeCodeCannotRevert},
	{models.ErrDuplicateFileName, http.StatusConflict, api.ErrorCodeCodeDuplicateFileName},
	{models.ErrDuplicateFileData, http.StatusConflict, api.ErrorCodeCodeDuplicateFileData},
	{models.ErrLiveFileExists, http.StatusConflict, api.ErrorCodeCodeLiveFileExists},
	{models.ErrDuplicateLogin, http.StatusConflict, api.ErrorCodeCodeDuplicateLogin},
	{models.ErrDuplicateName, http.StatusConflict, api.ErrorCodeCodeDuplicateName},
	{models.ErrTeacherHasHours, http.StatusConflict, api.ErrorCodeCodeTeacherHasHours},

	{models.ErrInvalidFileData, http.StatusBadRequest, api.ErrorCodeCodeInvalidFileData},
	{models.ErrUnexpectedGroupType, http.StatusBadRequest, api.ErrorCodeCodeBadRequest},
	{models.ErrBadRequest, http.StatusBadRequest, api.ErrorCodeCodeBadRequest},
}

// statusOf статус и код ответа на err; ok false - внутренняя ошибка
func statusOf(err error) (status int, code api.ErrorCode, ok bool) {
	var (
		ctErr   *validate.InvalidContentTypeError
		ogenErr ogenerrors.Error
	)
	switch {
	case errors.Is(err, ht.ErrNotImplemented):
		return http.StatusNotImplemented, api.ErrorCodeCodeNotImplemented, true
	case errors.As(err, &ctErr):
		return http.StatusUnsupportedMediaType, api.ErrorCodeCodeBadRequest, true
	case errors.As(err, &ogenErr):
		// разбор и проверка запроса по схеме (400), нет куки сессии (401)
		if ogenErr.Code() == http.StatusUnauthorized {
			return http.StatusUnauthorized, api.ErrorCodeCodeUnauthorized, true
		}
		return ogenErr.Code(), api.ErrorCodeCodeBadRequest, true
	}
	for _, s := range errorStatuses {
		if errors.Is(err, s.err) {
			return s.status, s.code, true
		}
	}
	return http.StatusInternalServerError, api.ErrorCodeCodeInternal, false
}

// newErrorHandler ответ на ошибку хендлера или ogen: Error с кодом. Текст внутренней ошибки только в лог
func newErrorHandler(log *slog.Logger) ogenerrors.ErrorHandler {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) {
		status, code, ok := statusOf(err)
		if !ok {
			log.ErrorContext(ctx, "request failed", slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Any("error", err))
			writeInternal(w)
			return
		}
		writeError(w, status, code, err.Error())
	}
}

func writeInternal(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, api.ErrorCodeCodeInternal, "internal server error")
}

func writeError(w http.ResponseWriter, status int, code api.ErrorCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Code    api.ErrorCode `json:"code"`
		Message string        `json:"message,omitempty"`
	}{code, message})
}
