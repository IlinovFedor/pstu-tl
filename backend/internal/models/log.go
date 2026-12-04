package models

import "uuid"

// LogSetKind вид операции
type LogSetKind int

const (
	LogSetKindCreate         LogSetKind = iota // создание сущности человеком
	LogSetKindUpdate                           // правка
	LogSetKindDelete                           // мягкое удаление
	LogSetKindRestore                          // восстановление
	LogSetKindBatchEdit                        // массовая правка
	LogSetKindImport                           // импорт файла
	LogSetKindFileDelete                       // удаление файла: откат LogSet его импорта
	LogSetKindFileRestore                      // восстановление файла: откат LogSet его удаления
	LogSetKindRevert                           // откат другого LogSet
	LogSetKindAutofill                         // автозаполнение
	LogSetKindAutoremove                       // автоудаление
	LogSetKindPasswordChange                   // смена или сброс паролей; откатить нельзя
)

// LogSet одна операция. Может затрагивать сущности разных доменов: каждая изменённая сущность
// получает Log с этим logSetID на каждый SQL-запрос (одна сущность может иметь несколько). Логи пишут триггеры БД, см. docs/adr/0001
type LogSet struct {
	id              uuid.UUID  // v7: время и порядок
	actorID         uuid.UUID  // ставит Transactor.WithLogSet из ctx
	kind            LogSetKind //
	yearID          *uuid.UUID // nil у справочников
	revertsLogSetID *uuid.UUID // только у откатов, для аудита
}

// NewLogSet создаёт операцию; actorID ставит Transactor.WithLogSet, сервисы передают uuid.Nil()
func NewLogSet(id uuid.UUID, actorID uuid.UUID, kind LogSetKind, yearID *uuid.UUID, revertsLogSetID *uuid.UUID) *LogSet {
	return &LogSet{id: id, actorID: actorID, kind: kind, yearID: copyPtr(yearID), revertsLogSetID: copyPtr(revertsLogSetID)}
}

func (l LogSet) ID() uuid.UUID {
	return l.id
}

func (l LogSet) ActorID() uuid.UUID {
	return l.actorID
}

func (l LogSet) Kind() LogSetKind {
	return l.kind
}

func (l LogSet) YearID() *uuid.UUID {
	return copyPtr(l.yearID)
}

func (l LogSet) RevertsLogSetID() *uuid.UUID {
	return copyPtr(l.revertsLogSetID)
}

// IsFileKind операция над файлом: её откат идёт через удаление или восстановление файла
func (l LogSet) IsFileKind() bool {
	return l.kind == LogSetKindImport || l.kind == LogSetKindFileDelete || l.kind == LogSetKindFileRestore
}

// LogSetFeedItem операция в ленте: LogSet и число изменённых сущностей во всех доменах
type LogSetFeedItem struct {
	LogSet
	changesCount int
}

func NewLogSetFeedItem(logSet LogSet, changesCount int) LogSetFeedItem {
	return LogSetFeedItem{LogSet: logSet, changesCount: changesCount}
}

func (i LogSetFeedItem) ChangesCount() int {
	return i.changesCount
}

// Log изменение одной сущности одним SQL-запросом в LogSet: состояние до и после. Только читается,
// пишут триггеры БД. D - Data домена (UserData, RecordData, ...)
type Log[D any] struct {
	id       uuid.UUID // v7: порядок логов
	logSetID uuid.UUID
	entityID uuid.UUID
	prev     *D // nil - сущность создана в этом LogSet
	new      D
}

func NewLog[D any](id uuid.UUID, logSetID uuid.UUID, entityID uuid.UUID, prev *D, new D) Log[D] {
	return Log[D]{id: id, logSetID: logSetID, entityID: entityID, prev: copyPtr(prev), new: new}
}

func (l Log[D]) ID() uuid.UUID {
	return l.id
}

func (l Log[D]) LogSetID() uuid.UUID {
	return l.logSetID
}

func (l Log[D]) EntityID() uuid.UUID {
	return l.entityID
}

// Prev состояние до изменения; false, если сущность создана в этом LogSet
func (l Log[D]) Prev() (D, bool) {
	if l.prev == nil {
		var zero D
		return zero, false
	}
	return *l.prev, true
}

func (l Log[D]) New() D {
	return l.new
}

// LogEntry лог сущности вместе с его операцией: для истории в UI
type LogEntry[D any] struct {
	LogSet
	Log[D]
}

func NewLogEntry[D any](logSet LogSet, log Log[D]) LogEntry[D] {
	return LogEntry[D]{LogSet: logSet, Log: log}
}
