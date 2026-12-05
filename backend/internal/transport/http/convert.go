package httptransport

import (
	"context"
	"fmt"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

var logSetKinds = map[models.LogSetKind]api.LogSetKind{
	models.LogSetKindCreate:         api.LogSetKindCreate,
	models.LogSetKindUpdate:         api.LogSetKindUpdate,
	models.LogSetKindDelete:         api.LogSetKindDelete,
	models.LogSetKindRestore:        api.LogSetKindRestore,
	models.LogSetKindBatchEdit:      api.LogSetKindBatchEdit,
	models.LogSetKindImport:         api.LogSetKindImport,
	models.LogSetKindFileDelete:     api.LogSetKindFileDelete,
	models.LogSetKindFileRestore:    api.LogSetKindFileRestore,
	models.LogSetKindRevert:         api.LogSetKindRevert,
	models.LogSetKindAutofill:       api.LogSetKindAutofill,
	models.LogSetKindAutoremove:     api.LogSetKindAutoremove,
	models.LogSetKindPasswordChange: api.LogSetKindPasswordChange,
}

func logSetKind(k models.LogSetKind) (api.LogSetKind, error) {
	if v, ok := logSetKinds[k]; ok {
		return v, nil
	}
	return "", fmt.Errorf("unexpected log set kind %d", k)
}

// logSetSummary операция для истории и ленты: автор с именем
func logSetSummary(ctx context.Context, r *refs, ls models.LogSet) (api.LogSetSummary, error) {
	kind, err := logSetKind(ls.Kind())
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
