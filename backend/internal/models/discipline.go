package models

import (
	"time"
	"uuid"
)

// DisciplineData состояние дисциплины
type DisciplineData struct {
	namedData
}

func NewDisciplineData(name string, deletedAt *time.Time) DisciplineData {
	return DisciplineData{namedData: newNamedData(name, deletedAt)}
}

// Discipline дисциплина
type Discipline struct {
	id uuid.UUID
	DisciplineData
}

func NewDiscipline(id uuid.UUID, data DisciplineData) *Discipline {
	return &Discipline{id: id, DisciplineData: data}
}

func (d Discipline) ID() uuid.UUID {
	return d.id
}

func (d *Discipline) SetID(id uuid.UUID) {
	d.id = id
}

func (d Discipline) Data() DisciplineData {
	return d.DisciplineData
}

func (d *Discipline) SetData(data DisciplineData) {
	d.DisciplineData = data
}
