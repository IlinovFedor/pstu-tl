package models

import (
	"fmt"
	"uuid"
)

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
	yearID             *uuid.UUID // nil у операций справочников
	fileID             *uuid.UUID // импорт, удаление и восстановление файла
	revertsOperationID *uuid.UUID // откат, удаление и восстановление файла
}

// NewOperation создаёт операцию; actorName ставит репозиторий при вставке, сервисы передают пустую строку
func NewOperation(id uuid.UUID, yearID *uuid.UUID, actorName string, kind OperationKind, fileID *uuid.UUID, revertsOperationID *uuid.UUID) *Operation {
	return &Operation{
		id:                 id,
		actorName:          actorName,
		kind:               kind,
		yearID:             copyPtr(yearID),
		fileID:             copyPtr(fileID),
		revertsOperationID: copyPtr(revertsOperationID),
	}
}

func (o Operation) Id() uuid.UUID {
	return o.id
}

// YearID id учебного года; nil у операций справочников
func (o Operation) YearID() *uuid.UUID {
	return copyPtr(o.yearID)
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

// Domain имя домена истории: в ленте операций фильтр и метка каждого действия
type Domain string

const (
	DomainRecords         Domain = "records"
	DomainDistribution    Domain = "distribution"
	DomainFileImports     Domain = "fileImports"
	DomainTeachers        Domain = "teachers"
	DomainGroups          Domain = "groups"
	DomainDisciplines     Domain = "disciplines"
	DomainDepartments     Domain = "departments"
	DomainFaculties       Domain = "faculties"
	DomainSpecializations Domain = "specializations"
	DomainYears           Domain = "years"
	DomainFileExports     Domain = "fileExports"
	DomainFileReports     Domain = "fileReports"
)

// Domains все домены истории
var Domains = []Domain{
	DomainRecords, DomainDistribution, DomainFileImports, DomainTeachers, DomainGroups, DomainDisciplines,
	DomainDepartments, DomainFaculties, DomainSpecializations, DomainYears, DomainFileExports, DomainFileReports,
}

// ParseDomain имя домена из запроса; неизвестное имя: ErrBadRequest
func ParseDomain(s string) (Domain, error) {
	for _, d := range Domains {
		if string(d) == s {
			return d, nil
		}
	}
	return "", fmt.Errorf("%w: unknown domain %q", ErrBadRequest, s)
}
