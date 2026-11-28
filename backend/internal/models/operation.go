package models

import "uuid"

// OperationKind вид операции: всё, что меняет записи или распределение
type OperationKind int

const (
	OperationKindImport      OperationKind = iota // импорт файла
	OperationKindFileDelete                       // удаление файла
	OperationKindFileRestore                      // восстановление файла
	OperationKindEdit                             // правка человеком
	OperationKindBatchEdit                        // массовая правка
	OperationKindRevert                           // откат операции человека
)

// Operation одно изменение. Все его RecordAction и DistributionAction ссылаются на него,
// откат идёт по операции целиком
type Operation struct {
	id                 uuid.UUID // v7, задаёт порядок
	yearName           int
	actorName          string
	kind               OperationKind
	fileID             *uuid.UUID // импорт, удаление и восстановление файла
	revertsOperationID *uuid.UUID // откат, удаление и восстановление файла
}

// NewOperation создаёт операцию; actorName ставит репозиторий при вставке, сервисы передают пустую строку
func NewOperation(id uuid.UUID, yearName int, actorName string, kind OperationKind, fileID *uuid.UUID, revertsOperationID *uuid.UUID) *Operation {
	return &Operation{id: id, yearName: yearName, actorName: actorName, kind: kind, fileID: copyPtr(fileID), revertsOperationID: copyPtr(revertsOperationID)}
}

func (o Operation) ID() uuid.UUID {
	return o.id
}

func (o Operation) YearName() int {
	return o.yearName
}

func (o Operation) ActorName() string {
	return o.actorName
}

func (o Operation) Kind() OperationKind {
	return o.kind
}

func (o Operation) FileID() *uuid.UUID {
	return copyPtr(o.fileID)
}

func (o Operation) RevertsOperationID() *uuid.UUID {
	return copyPtr(o.revertsOperationID)
}

// IsHuman операция человека: её можно откатить через RecordService / DistributionService
func (o Operation) IsHuman() bool {
	return o.kind == OperationKindEdit || o.kind == OperationKindBatchEdit || o.kind == OperationKindRevert
}
