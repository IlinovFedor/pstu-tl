package models

import (
	"bytes"
	"fmt"
	"slices"
	"time"
	"uuid"
)

// StackAction действие лога любого домена: RecordAction, DistributionAction, FileImportAction и т.д.
type StackAction interface {
	Id() uuid.UUID
	RevertsActionID() *uuid.UUID
}

type stackNode[S any] struct {
	actionID uuid.UUID
	state    S
	parent   *stackNode[S]
}

// ActionStack стек отката одной сущности в логе своего домена.
//
// Обычное действие кладёт своё состояние на стек. Откат действия j возвращает стек к состоянию
// до j, причём j может быть откатом (тогда это redo). Сам стек откат разрешает для любого j:
// так удаление файла откатывает импорт вместе с более поздними правками. Правило «откатывать
// только с вершины» проверяет вызывающий через IsOnTop.
type ActionStack[S any] struct {
	current *stackNode[S]
	before  map[uuid.UUID]*stackNode[S]
	after   map[uuid.UUID]*stackNode[S]
	last    *uuid.UUID
}

func NewActionStack[S any]() *ActionStack[S] {
	return &ActionStack[S]{
		before: map[uuid.UUID]*stackNode[S]{},
		after:  map[uuid.UUID]*stackNode[S]{},
	}
}

// BuildActionStack строит стек по действиям одной записи; порядок задают id (v7).
// state возвращает состояние обычного действия, у откатов не вызывается
func BuildActionStack[A StackAction, S any](actions []A, state func(A) S) (*ActionStack[S], error) {
	sorted := slices.Clone(actions)
	slices.SortFunc(sorted, func(a, b A) int { return compareIDs(a.Id(), b.Id()) })

	s := NewActionStack[S]()
	for _, a := range sorted {
		var err error
		if reverts := a.RevertsActionID(); reverts != nil {
			err = s.Revert(a.Id(), *reverts)
		} else {
			err = s.Push(a.Id(), state(a))
		}
		if err != nil {
			return nil, err
		}
	}
	return s, nil
}

// NewRecordStack стек записи по её RecordAction
func NewRecordStack(actions []RecordAction) (*ActionStack[RecordData], error) {
	return BuildActionStack(actions, RecordAction.NewData)
}

// NewDistributionStack стек распределения записи по её DistributionAction
func NewDistributionStack(actions []DistributionAction) (*ActionStack[Distribution], error) {
	return BuildActionStack(actions, DistributionAction.NewDistribution)
}

func compareIDs(a, b uuid.UUID) int {
	return bytes.Compare(a[:], b[:])
}

func (s *ActionStack[S]) checkNext(id uuid.UUID) error {
	if _, ok := s.after[id]; ok {
		return fmt.Errorf("%w: action %v applied twice", ErrInvalidActionLog, id)
	}
	if s.last != nil && compareIDs(id, *s.last) <= 0 {
		return fmt.Errorf("%w: action %v is not after %v", ErrInvalidActionLog, id, *s.last)
	}
	return nil
}

// Push применяет обычное действие
func (s *ActionStack[S]) Push(id uuid.UUID, state S) error {
	if err := s.checkNext(id); err != nil {
		return err
	}
	s.before[id] = s.current
	s.current = &stackNode[S]{actionID: id, state: state, parent: s.current}
	s.after[id] = s.current
	s.last = &id
	return nil
}

// Revert применяет действие id, откатывающее действие revertedID: стек возвращается к состоянию до revertedID
func (s *ActionStack[S]) Revert(id uuid.UUID, revertedID uuid.UUID) error {
	if err := s.checkNext(id); err != nil {
		return err
	}
	target, ok := s.before[revertedID]
	if !ok {
		return fmt.Errorf("%w: reverted action %v is not in the log", ErrUnknownAction, revertedID)
	}
	s.before[id] = s.current
	s.current = target
	s.after[id] = s.current
	s.last = &id
	return nil
}

// State текущее состояние; false, если стек пуст
func (s *ActionStack[S]) State() (S, bool) {
	if s.current == nil {
		var zero S
		return zero, false
	}
	return s.current.state, true
}

// StateBefore состояние, к которому вернёт стек откат действия id; false, если стек станет пустым
func (s *ActionStack[S]) StateBefore(id uuid.UUID) (S, bool, error) {
	var zero S
	node, ok := s.before[id]
	if !ok {
		return zero, false, fmt.Errorf("%w: action %v is not in the log", ErrUnknownAction, id)
	}
	if node == nil {
		return zero, false, nil
	}
	return node.state, true, nil
}

// Has действие есть в логе
func (s *ActionStack[S]) Has(id uuid.UUID) bool {
	_, ok := s.after[id]
	return ok
}

// IsOnTop после действия id стек не менялся: его можно откатить по правилу LIFO.
// На вершине бывает несколько действий: после отката B вершина и откат (его можно откатить = redo B),
// и действие под B
func (s *ActionStack[S]) IsOnTop(id uuid.UUID) bool {
	node, ok := s.after[id]
	return ok && node == s.current
}

// LastActionID последнее применённое действие; false, если лог пуст
func (s *ActionStack[S]) LastActionID() (uuid.UUID, bool) {
	if s.last == nil {
		return uuid.Nil(), false
	}
	return *s.last, true
}

// RecordState текущее состояние записи. Пустой стек означает удалённую запись: возвращается
// fallback (обычно данные первого действия) с deletedAt
func RecordState(s *ActionStack[RecordData], fallback RecordData, deletedAt time.Time) RecordData {
	if data, ok := s.State(); ok {
		return data
	}
	fallback.SetDeletedAt(&deletedAt)
	return fallback
}
