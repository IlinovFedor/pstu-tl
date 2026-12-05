package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// PathPrefix префикс всех ручек API (servers в openapi.yaml)
const PathPrefix = "/api/v1"

// Services сервисы usecases, которые вызывают хендлеры
type Services struct {
	Faculties       *usecases.FacultyService
	Departments     *usecases.DepartmentService
	Buildings       *usecases.BuildingService
	Classrooms      *usecases.ClassroomService
	Specializations *usecases.SpecializationService
	Disciplines     *usecases.DisciplineService
	Groups          *usecases.GroupService
	Users           *usecases.UserService
	Years           *usecases.YearService
	Records         *usecases.RecordService
	Imports         *usecases.FileImportService
	LogSets         *usecases.LogSetService
}

// Handler реализация api.Handler. Ручки без usecase достаются от api.UnimplementedHandler
type Handler struct {
	api.UnimplementedHandler
	s   Services
	log *slog.Logger
}

var _ api.Handler = (*Handler)(nil)

// NewServer HTTP-обработчик всего API под PathPrefix: роутер ogen, перехват паник и лог запросов
func NewServer(s Services, log *slog.Logger) (http.Handler, error) {
	h := &Handler{s: s, log: log}
	srv, err := api.NewServer(h, security{},
		api.WithPathPrefix(PathPrefix),
		api.WithErrorHandler(newErrorHandler(log)),
		api.WithNotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, api.ErrorCodeCodeBadRequest, "unknown path "+r.URL.Path)
		}),
		api.WithMethodNotAllowed(func(w http.ResponseWriter, r *http.Request, allowed string) {
			w.Header().Set("Allow", allowed)
			writeError(w, http.StatusMethodNotAllowed, api.ErrorCodeCodeBadRequest, "method "+r.Method+" is not allowed")
		}),
	)
	if err != nil {
		return nil, err
	}
	return withRecover(log, withAccessLog(log, srv)), nil
}
