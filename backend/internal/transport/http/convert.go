package httptransport

import (
	"context"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

var logSetKinds = newEnumMap(map[api.LogSetKind]models.LogSetKind{
	api.LogSetKindCreate:         models.LogSetKindCreate,
	api.LogSetKindUpdate:         models.LogSetKindUpdate,
	api.LogSetKindDelete:         models.LogSetKindDelete,
	api.LogSetKindRestore:        models.LogSetKindRestore,
	api.LogSetKindBatchEdit:      models.LogSetKindBatchEdit,
	api.LogSetKindImport:         models.LogSetKindImport,
	api.LogSetKindFileDelete:     models.LogSetKindFileDelete,
	api.LogSetKindFileRestore:    models.LogSetKindFileRestore,
	api.LogSetKindRevert:         models.LogSetKindRevert,
	api.LogSetKindAutofill:       models.LogSetKindAutofill,
	api.LogSetKindAutoremove:     models.LogSetKindAutoremove,
	api.LogSetKindPasswordChange: models.LogSetKindPasswordChange,
})

// logSetSummary операция для истории и ленты: автор с именем
func logSetSummary(ctx context.Context, r *refs, ls models.LogSet) (api.LogSetSummary, error) {
	kind, err := logSetKinds.api(ls.Kind())
	if err != nil {
		return api.LogSetSummary{}, err
	}
	author, err := r.user(ctx, ls.ActorID())
	if err != nil {
		return api.LogSetSummary{}, err
	}
	return api.LogSetSummary{
		ID:              ls.ID(),
		Author:          author,
		Kind:            kind,
		YearId:          api.NewNilUUIDFromPtr(ls.YearID()),
		RevertsLogSetId: api.NewNilUUIDFromPtr(ls.RevertsLogSetID()),
	}, nil
}

// mapSlice переводит каждый элемент; первая ошибка прерывает
func mapSlice[T, R any](items []T, f func(T) (R, error)) ([]R, error) {
	res := make([]R, 0, len(items))
	for _, item := range items {
		v, err := f(item)
		if err != nil {
			return nil, err
		}
		res = append(res, v)
	}
	return res, nil
}

// showDeleted значение параметра showDeleted, по умолчанию false
func showDeleted(p api.OptBool) bool {
	return p.Or(false)
}

// entityRef ссылка на сущность с именем; deletedAt - удалена ли она (у ссылок журнала - после изменения)
func entityRef(id uuid.UUID, name string, deletedAt *time.Time) api.EntityRef {
	return api.EntityRef{ID: id, Name: name, DeletedAt: api.NewNilDateTimeFromPtr(deletedAt)}
}
