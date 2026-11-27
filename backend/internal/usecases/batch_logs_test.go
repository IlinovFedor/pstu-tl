package usecases

import (
	"context"
	"fmt"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Откат операции, которая трогала N сущностей одного справочника, грузит журнал домена одним запросом
func TestCatalogs_RevertLoadsLogOnce(t *testing.T) {
	for _, n := range []int{1, 20} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			e := newCatEnv()
			op, err := e.f.operations.InsertOperation(e.ctx, models.NewOperation(uuid.NewV7(), nil, "", models.OperationKindBatchEdit, nil, nil))
			crudNotNil(t, err)
			items := make([]*models.Faculty, 0, n)
			for i := 0; i < n; i++ {
				items = append(items, models.NewFaculty(uuid.NewV7(), fmt.Sprint("Ф", i), nil))
			}
			_, err = e.f.faculties.UpsertFaculties(e.ctx, items, func(context.Context) (uuid.UUID, error) { return op.Id(), nil })
			crudNotNil(t, err)

			before := e.f.faculties.byIDsCalls
			_, err = e.history.Revert(e.ctx, op.Id(), false)
			crudNotNil(t, err)
			if got := e.f.faculties.byIDsCalls - before; got != 1 {
				t.Fatalf("faculty log loads: want 1, got %d", got)
			}
			if list, _ := e.f.faculties.GetFaculties(e.ctx, false); len(list) != 0 {
				t.Fatalf("revert of creation must delete %d faculties, %d left", n, len(list))
			}
		})
	}
}
