package models

import "uuid"

// OperationKind вид операции. Это только метка для UI: поведение задают Write и Revert
type OperationKind int

const (
	OperationKindImport         OperationKind = iota // импорт файла
	OperationKindFileDelete                          // удаление файла (откат импорта)
	OperationKindFileRestore                         // восстановление файла (откат удаления)
	OperationKindEdit                                // правка человеком
	OperationKindBatchEdit                           // массовая правка
	OperationKindRevert                              // откат операции
	OperationKindImportCatalogs                      // справочники из импорта файла (без года, с fileID)
)

// Operation одно изменение любого домена. Действия всех доменов ссылаются на неё и хранят полное
// состояние сущности после изменения; откат идёт по операции целиком. Журнал только дописывается
type Operation struct {
	id                 uuid.UUID // v7, задаёт порядок
	actorName          string
	kind               OperationKind
	yearName           *int       // nil у операций справочников
	fileID             *uuid.UUID // импорт, удаление и восстановление файла
	revertsOperationID *uuid.UUID // откат, удаление и восстановление файла
}

// NewOperation создаёт операцию; actorName ставит репозиторий при вставке, сервисы передают пустую строку
func NewOperation(id uuid.UUID, yearName *int, actorName string, kind OperationKind, fileID *uuid.UUID, revertsOperationID *uuid.UUID) *Operation {
	return &Operation{
		id:                 id,
		actorName:          actorName,
		kind:               kind,
		yearName:           copyPtr(yearName),
		fileID:             copyPtr(fileID),
		revertsOperationID: copyPtr(revertsOperationID),
	}
}

func (o Operation) Id() uuid.UUID {
	return o.id
}

// YearName учебный год; nil у операций справочников
func (o Operation) YearName() *int {
	return copyPtr(o.yearName)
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
