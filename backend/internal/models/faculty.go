package models

import (
	"time"
	"uuid"
)

// FacultyData состояние факультета
type FacultyData struct {
	namedData
}

func NewFacultyData(name string, deletedAt *time.Time) FacultyData {
	return FacultyData{namedData: newNamedData(name, deletedAt)}
}

// Faculty факультет
type Faculty struct {
	id uuid.UUID
	FacultyData
}

func NewFaculty(id uuid.UUID, data FacultyData) *Faculty {
	return &Faculty{id: id, FacultyData: data}
}

func (d Faculty) ID() uuid.UUID {
	return d.id
}

func (d *Faculty) SetID(id uuid.UUID) {
	d.id = id
}

func (d Faculty) Data() FacultyData {
	return d.FacultyData
}

func (d *Faculty) SetData(data FacultyData) {
	d.FacultyData = data
}
