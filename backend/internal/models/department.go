package models

import (
	"strings"
	"time"
	"uuid"
)

// Department базовая модель кафедры.
type Department struct {
	id        uuid.UUID
	name      string
	deletedAt *time.Time
}

func NewDepartment(id uuid.UUID, name string, deletedAt *time.Time) *Department {
	name = strings.ToLower(name)
	return &Department{id: id, name: strings.TrimSpace(name), deletedAt: deletedAt}
}

func (d *Department) SetId(id uuid.UUID) {
	d.id = id
}

func (d *Department) DeletedAt() *time.Time {
	return d.deletedAt
}

func (d *Department) SetDeletedAt(deletedAt *time.Time) {
	d.deletedAt = deletedAt
}

func (d *Department) SetName(name string) {
	name = strings.ToLower(name)
	d.name = strings.TrimSpace(name)
}

func (d Department) Id() uuid.UUID {
	return d.id
}

func (d Department) Name() string {
	return d.name
}

// DepartmentAction модель изменения кафедры: состояние после изменения целиком. Получается только
// из репозитория, append-only
type DepartmentAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	revertsActionID *uuid.UUID
	departmentID    uuid.UUID
	newName         string
	newDeletedAt    *time.Time
}

func NewDepartmentAction(id uuid.UUID, operationID uuid.UUID, revertsActionID *uuid.UUID, departmentID uuid.UUID, newName string, newDeletedAt *time.Time) *DepartmentAction {
	return &DepartmentAction{id: id, operationID: operationID, revertsActionID: revertsActionID, departmentID: departmentID, newName: newName, newDeletedAt: newDeletedAt}
}

func (d DepartmentAction) Id() uuid.UUID {
	return d.id
}

func (d DepartmentAction) OperationID() uuid.UUID {
	return d.operationID
}

func (d DepartmentAction) RevertsActionID() *uuid.UUID {
	return d.revertsActionID
}

func (d DepartmentAction) DepartmentID() uuid.UUID {
	return d.departmentID
}

func (d DepartmentAction) NewName() string {
	return d.newName
}

func (d DepartmentAction) NewDeletedAt() *time.Time {
	return d.newDeletedAt
}

// NewDepartment состояние после изменения
func (d DepartmentAction) NewDepartment() Department {
	return Department{id: d.departmentID, name: d.newName, deletedAt: d.newDeletedAt}
}
