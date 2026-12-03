package models

import (
	"time"
	"uuid"
)

// DepartmentData состояние кафедры: кафедра преподавателя и группы аспирантов
type DepartmentData struct {
	namedData
}

func NewDepartmentData(name string, deletedAt *time.Time) DepartmentData {
	return DepartmentData{namedData: newNamedData(name, deletedAt)}
}

// Department кафедра
type Department struct {
	id uuid.UUID
	DepartmentData
}

func NewDepartment(id uuid.UUID, data DepartmentData) *Department {
	return &Department{id: id, DepartmentData: data}
}

func (d Department) ID() uuid.UUID {
	return d.id
}

func (d *Department) SetID(id uuid.UUID) {
	d.id = id
}

func (d Department) Data() DepartmentData {
	return d.DepartmentData
}

func (d *Department) SetData(data DepartmentData) {
	d.DepartmentData = data
}
