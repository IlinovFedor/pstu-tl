package usecases

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// HistoryDomain домен в ядре отката (записи, распределение, файлы импорта, справочники...).
// Обычно это NewHistoryDomain поверх DomainLog
type HistoryDomain interface {
	// Domain имя домена в ленте операций
	Domain() models.Domain
	// OperationActions действия домена в операциях operationIDs одним запросом к репозиторию,
	// по операциям, внутри операции по возрастанию id; операции без действий в map нет
	OperationActions(ctx context.Context, operationIDs []uuid.UUID) (map[uuid.UUID][]OperationAction, error)
	// PrepareRevert готовит откат действий домена в операции op. nil, если у домена нет действий в op.
	// Ничего не пишет
	PrepareRevert(ctx context.Context, op *models.Operation, now time.Time) (DomainRevert, error)
}

// DomainRevert подготовленный откат одного домена
type DomainRevert interface {
	// Later id поздних операций, которые меняли сущности op после неё. Непустой список это конфликт
	Later() []uuid.UUID
	// Apply пишет откатные действия под операцией revertOp через Write-точку домена
	Apply(ctx context.Context, revertOp *models.Operation) error
}

// RevertState откат одной сущности: вернуть её в state, откатывая действие revertsActionID
type RevertState[S any] struct {
	EntityID        uuid.UUID
	RevertsActionID uuid.UUID
	State           S
}

// DomainLog лог домена для NewHistoryDomain: действия типа A, состояние сущности после действия типа S
type DomainLog[A models.VersionedAction, S any] interface {
	// ActionsByOperations действия домена в операциях operationIDs одним запросом
	ActionsByOperations(ctx context.Context, operationIDs []uuid.UUID) ([]A, error)
	// EntityActions полный лог каждой сущности из ids (в любом порядке, ядро сортирует по id)
	EntityActions(ctx context.Context, op *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]A, error)
	EntityID(a A) uuid.UUID
	OperationID(a A) uuid.UUID
	// State состояние сущности после обычного действия
	State(a A) S
	// Removed состояние после отката, после которого версии нет (откат создания): last это текущее
	// состояние сущности, обычно его возвращают с deletedAt = now
	Removed(entityID uuid.UUID, last S, now time.Time) S
	// WriteReverts пишет откатные действия под операцией op через Write-точку домена
	WriteReverts(ctx context.Context, op *models.Operation, reverts []RevertState[S]) error
}

// NewHistoryDomain адаптер DomainLog к ядру отката и ленте: деревья версий, head и состояние до действия
// считает ядро
func NewHistoryDomain[A models.VersionedAction, S any](domain models.Domain, log DomainLog[A, S]) HistoryDomain {
	return historyDomain[A, S]{domain: domain, log: log}
}

type historyDomain[A models.VersionedAction, S any] struct {
	domain models.Domain
	log    DomainLog[A, S]
}

func (d historyDomain[A, S]) Domain() models.Domain { return d.domain }

func (d historyDomain[A, S]) OperationActions(ctx context.Context, operationIDs []uuid.UUID) (map[uuid.UUID][]OperationAction, error) {
	if len(operationIDs) == 0 {
		return nil, nil
	}
	actions, err := d.log.ActionsByOperations(ctx, operationIDs)
	if err != nil {
		return nil, err
	}
	res := map[uuid.UUID][]OperationAction{}
	for _, a := range actions {
		opID := d.log.OperationID(a)
		res[opID] = append(res[opID], OperationAction{Domain: d.domain, EntityID: d.log.EntityID(a), Action: a})
	}
	for _, list := range res {
		slices.SortFunc(list, func(a, b OperationAction) int { return a.Action.Id().Compare(b.Action.Id()) })
	}
	return res, nil
}

type domainRevert[S any] struct {
	later   []uuid.UUID
	reverts []RevertState[S]
	write   func(ctx context.Context, op *models.Operation, reverts []RevertState[S]) error
}

func (d domainRevert[S]) Later() []uuid.UUID { return d.later }

func (d domainRevert[S]) Apply(ctx context.Context, revertOp *models.Operation) error {
	return d.write(ctx, revertOp, d.reverts)
}

// PrepareRevert на каждой сущности откатывает первое действие op (head вернётся на версию до op),
// а head проверяет по последнему действию op
func (d historyDomain[A, S]) PrepareRevert(ctx context.Context, op *models.Operation, now time.Time) (DomainRevert, error) {
	actions, err := d.log.ActionsByOperations(ctx, []uuid.UUID{op.Id()})
	if err != nil {
		return nil, err
	}
	if len(actions) == 0 {
		return nil, nil
	}
	first := map[uuid.UUID]A{}
	last := map[uuid.UUID]A{}
	var ids []uuid.UUID
	for _, a := range actions {
		id := d.log.EntityID(a)
		f, ok := first[id]
		if !ok {
			ids = append(ids, id)
		}
		if !ok || a.Id().Compare(f.Id()) < 0 {
			first[id] = a
		}
		if l, ok := last[id]; !ok || a.Id().Compare(l.Id()) > 0 {
			last[id] = a
		}
	}
	logs, err := d.log.EntityActions(ctx, op, ids)
	if err != nil {
		return nil, err
	}

	res := domainRevert[S]{write: d.log.WriteReverts}
	later := map[uuid.UUID]bool{}
	for _, id := range ids {
		tree, err := models.BuildVersionTree(logs[id], d.log.State)
		if err != nil {
			return nil, fmt.Errorf("entity %v: %w", id, err)
		}
		firstID, lastID := first[id].Id(), last[id].Id()
		if !tree.Has(firstID) || !tree.Has(lastID) {
			return nil, fmt.Errorf("%w: entity %v log misses actions of operation %v", models.ErrInvalidActionLog, id, op.Id())
		}
		if !tree.IsHead(lastID) {
			for _, a := range logs[id] {
				if opID := d.log.OperationID(a); a.Id().Compare(lastID) > 0 && opID != op.Id() {
					later[opID] = true
				}
			}
		}
		state, ok, err := tree.StateBefore(firstID)
		if err != nil {
			return nil, fmt.Errorf("entity %v: %w", id, err)
		}
		if !ok {
			current, ok := tree.State()
			if !ok {
				current = d.log.State(first[id])
			}
			state = d.log.Removed(id, current, now)
		}
		res.reverts = append(res.reverts, RevertState[S]{EntityID: id, RevertsActionID: firstID, State: state})
	}
	for opID := range later {
		res.later = append(res.later, opID)
	}
	return res, nil
}

// HistoryService единственный вход отката для всех доменов: Revert(operationID, force), и лента
// операций. Откат операции откатывает её действия во всех зарегистрированных доменах в одной
// транзакции под новой операцией (revertsOperationID) и под блокировкой области операции (Locks)
type HistoryService struct {
	transactor    Transactor
	operationRepo OperationRepository
	locks         *Locks
	domains       []HistoryDomain
}

// NewHistoryService domains: все домены, которые пишут действия под операциями
func NewHistoryService(transactor Transactor, operationRepo OperationRepository, locks *Locks, domains ...HistoryDomain) *HistoryService {
	return &HistoryService{transactor: transactor, operationRepo: operationRepo, locks: locks, domains: domains}
}

// Revert возвращает каждую сущность, которую трогала операция, к состоянию до неё. Если сущность меняли
// после операции и force == false, возвращает *models.RevertConflict (models.ErrRevertConflict) со
// списком поздних операций и ничего не меняет. У операции только один откат: повторный откат даёт
// *models.AlreadyReverted (из OperationRepository.InsertOperation), даже с force. Откат отката
// повторяет исходную операцию (redo); снова отменить это откатить последнюю операцию цепочки
func (h *HistoryService) Revert(ctx context.Context, operationID uuid.UUID, force bool) (*models.Operation, error) {
	op, err := h.operationRepo.GetOperation(ctx, operationID)
	if err != nil {
		return nil, err
	}
	unlock := h.locks.Operation(op)
	defer unlock()

	var res *models.Operation
	err = h.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		res, err = h.revert(ctx, operationID, force, models.OperationKindRevert)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// revert откат внутри транзакции и под блокировкой области операции; kind метка новой операции.
// Операция отката вставляется первой: занятый откат отвечает репозиторий (models.ErrAlreadyReverted),
// при любой следующей ошибке транзакция её откатывает
func (h *HistoryService) revert(ctx context.Context, operationID uuid.UUID, force bool, kind models.OperationKind) (*models.Operation, error) {
	op, err := h.operationRepo.GetOperation(ctx, operationID)
	if err != nil {
		return nil, err
	}
	revertOp, err := h.operationRepo.InsertOperation(ctx,
		models.NewOperation(uuid.NewV7(), op.YearID(), "", kind, op.FileID(), &operationID))
	if err != nil {
		return nil, fmt.Errorf("failed to insert operation: %w", err)
	}

	now := time.Now().UTC()
	var plans []DomainRevert
	later := map[uuid.UUID]bool{}
	for _, d := range h.domains {
		plan, err := d.PrepareRevert(ctx, op, now)
		if err != nil {
			return nil, err
		}
		if plan == nil {
			continue
		}
		plans = append(plans, plan)
		for _, id := range plan.Later() {
			later[id] = true
		}
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("%w: operation %v has no actions", models.ErrCannotRevertAction, operationID)
	}
	if len(later) > 0 && !force {
		ids := make([]uuid.UUID, 0, len(later))
		for id := range later {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, uuid.UUID.Compare)
		return nil, models.NewRevertConflict(ids)
	}

	for _, plan := range plans {
		if err := plan.Apply(ctx, revertOp); err != nil {
			return nil, err
		}
	}
	return revertOp, nil
}
