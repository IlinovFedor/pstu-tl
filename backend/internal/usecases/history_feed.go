package usecases

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

const (
	// FeedOperationActions сколько действий операции отдаёт лента; остальные через GetOperation
	FeedOperationActions = 50
	// DefaultPageLimit размер страницы, если limit не задан
	DefaultPageLimit = 50
	// MaxPageLimit наибольший размер страницы
	MaxPageLimit = 200
)

// OperationAction действие операции в ленте. Action это значение действия своего домена:
// models.RecordAction, models.DistributionAction, models.FileImportAction, models.TeacherAction,
// models.GroupAction, models.DisciplineAction, models.DepartmentAction, models.FacultyAction,
// models.SpecializationAction, models.YearAction, models.FileExportAction, models.FileReportAction
type OperationAction struct {
	Domain   models.Domain
	EntityID uuid.UUID
	Action   models.VersionedAction
}

// OperationActions операция и страница её действий по возрастанию id. ActionsTotal число всех её
// действий (в ленте с domain/id только действий этого домена или сущности)
type OperationActions struct {
	Operation    models.Operation
	Actions      []OperationAction
	ActionsTotal int
}

// pageLimit размер страницы: 0 это DefaultPageLimit, больше MaxPageLimit обрезается
func pageLimit(limit int) (int, error) {
	switch {
	case limit < 0:
		return 0, fmt.Errorf("%w: negative limit", models.ErrBadRequest)
	case limit == 0:
		return DefaultPageLimit, nil
	case limit > MaxPageLimit:
		return MaxPageLimit, nil
	}
	return limit, nil
}

// GetOperations лента операций по убыванию id; курсор следующей страницы это id последней операции.
// Обязателен Domain или YearID, EntityID только вместе с Domain, иначе models.ErrBadRequest.
// У каждой операции первые FeedOperationActions действий (с Domain/EntityID только этого домена или
// сущности) и их общее число
func (h *HistoryService) GetOperations(ctx context.Context, filter OperationFilter) ([]OperationActions, error) {
	if filter.Domain == nil && filter.YearID == nil {
		return nil, fmt.Errorf("%w: domain or year is required", models.ErrBadRequest)
	}
	if filter.EntityID != nil && filter.Domain == nil {
		return nil, fmt.Errorf("%w: id requires domain", models.ErrBadRequest)
	}
	domains := h.domains
	if filter.Domain != nil {
		d, err := h.domain(*filter.Domain)
		if err != nil {
			return nil, err
		}
		domains = []HistoryDomain{d}
	}
	limit, err := pageLimit(filter.Limit)
	if err != nil {
		return nil, err
	}
	filter.Limit = limit

	var res []OperationActions
	// одна транзакция: операции и их действия из одного снимка
	err = h.transactor.WithTx(ctx, func(ctx context.Context) error {
		ops, err := h.operationRepo.GetOperations(ctx, filter)
		if err != nil {
			return fmt.Errorf("failed to get operations: %w", err)
		}
		ids := make([]uuid.UUID, 0, len(ops))
		for _, op := range ops {
			ids = append(ids, op.Id())
		}
		byOperation, err := operationsActions(ctx, ids, domains)
		if err != nil {
			return err
		}
		res = make([]OperationActions, 0, len(ops))
		for _, op := range ops {
			actions := byOperation[op.Id()]
			if filter.EntityID != nil {
				actions = slices.DeleteFunc(actions, func(a OperationAction) bool { return a.EntityID != *filter.EntityID })
			}
			res = append(res, OperationActions{
				Operation:    op,
				Actions:      actions[:min(len(actions), FeedOperationActions)],
				ActionsTotal: len(actions),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetOperation операция со страницей всех её действий по возрастанию id. cursor это id последнего
// действия предыдущей страницы
func (h *HistoryService) GetOperation(ctx context.Context, id uuid.UUID, cursor *uuid.UUID, limit int) (*OperationActions, error) {
	limit, err := pageLimit(limit)
	if err != nil {
		return nil, err
	}
	var op *models.Operation
	var actions []OperationAction
	err = h.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		if op, err = h.operationRepo.GetOperation(ctx, id); err != nil {
			return err
		}
		byOperation, err := operationsActions(ctx, []uuid.UUID{id}, h.domains)
		actions = byOperation[id]
		return err
	})
	if err != nil {
		return nil, err
	}
	page := actions
	if cursor != nil {
		start := slices.IndexFunc(actions, func(a OperationAction) bool { return a.Action.Id().Compare(*cursor) > 0 })
		if start < 0 {
			start = len(actions)
		}
		page = actions[start:]
	}
	return &OperationActions{Operation: *op, Actions: page[:min(len(page), limit)], ActionsTotal: len(actions)}, nil
}

// domain зарегистрированный домен по имени
func (h *HistoryService) domain(name models.Domain) (HistoryDomain, error) {
	for _, d := range h.domains {
		if d.Domain() == name {
			return d, nil
		}
	}
	return nil, fmt.Errorf("%w: unknown domain %q", models.ErrBadRequest, name)
}

// operationsActions действия операций ids в доменах domains: по одному запросу на домен, без цикла
// по операциям. Внутри операции по возрастанию id
func operationsActions(ctx context.Context, ids []uuid.UUID, domains []HistoryDomain) (map[uuid.UUID][]OperationAction, error) {
	res := make(map[uuid.UUID][]OperationAction, len(ids))
	if len(ids) == 0 {
		return res, nil
	}
	for _, d := range domains {
		actions, err := d.OperationActions(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("failed to get %s actions: %w", d.Domain(), err)
		}
		for opID, list := range actions {
			res[opID] = append(res[opID], list...)
		}
	}
	for _, list := range res {
		slices.SortFunc(list, func(a, b OperationAction) int { return a.Action.Id().Compare(b.Action.Id()) })
	}
	return res, nil
}
