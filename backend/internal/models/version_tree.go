package models

import (
	"bytes"
	"fmt"
	"slices"
	"time"
	"uuid"
)

// VersionedAction действие лога любого домена: RecordAction, DistributionAction, FileImportAction и т.д.
type VersionedAction interface {
	Id() uuid.UUID
	RevertsActionID() *uuid.UUID
}

// versionNode версия сущности: состояние после обычного действия и ссылка на версию до него
type versionNode[S any] struct {
	actionID uuid.UUID
	state    S
	parent   *versionNode[S]
}

// VersionTree дерево версий одной сущности в логе своего домена и head, текущая версия.
//
// Обычное действие создаёт новую версию, потомка head, и переносит head на неё. Откат действия j
// переносит head на версию до j. Это может быть любая версия в прошлом; версии не удаляются,
// поэтому откат отката возвращает head обратно (redo). Действие после отката начинает новую ветку
// от head. Правило «откатывать только то, после чего сущность не менялась» проверяет вызывающий
// через IsHead: так удаление файла с force откатывает импорт вместе с более поздними правками.
type VersionTree[S any] struct {
	head   *versionNode[S]
	before map[uuid.UUID]*versionNode[S]
	after  map[uuid.UUID]*versionNode[S]
	last   *uuid.UUID
}

func NewVersionTree[S any]() *VersionTree[S] {
	return &VersionTree[S]{
		before: map[uuid.UUID]*versionNode[S]{},
		after:  map[uuid.UUID]*versionNode[S]{},
	}
}

// BuildVersionTree строит дерево версий по действиям одной сущности; порядок задают id (v7).
// state возвращает состояние обычного действия, у откатов не вызывается
func BuildVersionTree[A VersionedAction, S any](actions []A, state func(A) S) (*VersionTree[S], error) {
	sorted := slices.Clone(actions)
	slices.SortFunc(sorted, func(a, b A) int { return compareIDs(a.Id(), b.Id()) })

	s := NewVersionTree[S]()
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

// NewRecordTree дерево версий записи по её RecordAction
func NewRecordTree(actions []RecordAction) (*VersionTree[RecordData], error) {
	return BuildVersionTree(actions, RecordAction.NewData)
}

// NewDistributionTree дерево версий распределения записи по её DistributionAction
func NewDistributionTree(actions []DistributionAction) (*VersionTree[Distribution], error) {
	return BuildVersionTree(actions, DistributionAction.NewDistribution)
}

func compareIDs(a, b uuid.UUID) int {
	return bytes.Compare(a[:], b[:])
}

func (s *VersionTree[S]) checkNext(id uuid.UUID) error {
	if _, ok := s.after[id]; ok {
		return fmt.Errorf("%w: action %v applied twice", ErrInvalidActionLog, id)
	}
	if s.last != nil && compareIDs(id, *s.last) <= 0 {
		return fmt.Errorf("%w: action %v is not after %v", ErrInvalidActionLog, id, *s.last)
	}
	return nil
}

// Push применяет обычное действие
func (s *VersionTree[S]) Push(id uuid.UUID, state S) error {
	if err := s.checkNext(id); err != nil {
		return err
	}
	s.before[id] = s.head
	s.head = &versionNode[S]{actionID: id, state: state, parent: s.head}
	s.after[id] = s.head
	s.last = &id
	return nil
}

// Revert применяет действие id, откатывающее действие revertedID: head переходит на версию до revertedID
func (s *VersionTree[S]) Revert(id uuid.UUID, revertedID uuid.UUID) error {
	if err := s.checkNext(id); err != nil {
		return err
	}
	target, ok := s.before[revertedID]
	if !ok {
		return fmt.Errorf("%w: reverted action %v is not in the log", ErrUnknownAction, revertedID)
	}
	s.before[id] = s.head
	s.head = target
	s.after[id] = s.head
	s.last = &id
	return nil
}

// State состояние head; false, если версии нет (сущности ещё нет или её создание откатили)
func (s *VersionTree[S]) State() (S, bool) {
	if s.head == nil {
		var zero S
		return zero, false
	}
	return s.head.state, true
}

// StateBefore состояние, на которое перейдёт head при откате действия id; false, если версии не будет
func (s *VersionTree[S]) StateBefore(id uuid.UUID) (S, bool, error) {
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
func (s *VersionTree[S]) Has(id uuid.UUID) bool {
	_, ok := s.after[id]
	return ok
}

// IsHead версия после действия id и есть текущая: после id сущность не менялась.
// Так бывает сразу у нескольких действий: после отката B head указывает на версию после отката
// и на версию после действия под B
func (s *VersionTree[S]) IsHead(id uuid.UUID) bool {
	node, ok := s.after[id]
	return ok && node == s.head
}

// LastActionID последнее применённое действие; false, если лог пуст
func (s *VersionTree[S]) LastActionID() (uuid.UUID, bool) {
	if s.last == nil {
		return uuid.Nil(), false
	}
	return *s.last, true
}

// RecordState текущее состояние записи. Нет версии: запись удалена: возвращается
// fallback (обычно данные первого действия) с deletedAt
func RecordState(s *VersionTree[RecordData], fallback RecordData, deletedAt time.Time) RecordData {
	if data, ok := s.State(); ok {
		return data
	}
	fallback.SetDeletedAt(&deletedAt)
	return fallback
}
