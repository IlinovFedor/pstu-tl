package models

import (
	"time"
	"uuid"
)

// SpecializationData состояние специальности (у аспирантов - программы)
type SpecializationData struct {
	namedData
}

func NewSpecializationData(name string, deletedAt *time.Time) SpecializationData {
	return SpecializationData{namedData: newNamedData(name, deletedAt)}
}

// Specialization специальность
type Specialization struct {
	id uuid.UUID
	SpecializationData
}

func NewSpecialization(id uuid.UUID, data SpecializationData) *Specialization {
	return &Specialization{id: id, SpecializationData: data}
}

func (d Specialization) ID() uuid.UUID {
	return d.id
}

func (d *Specialization) SetID(id uuid.UUID) {
	d.id = id
}

func (d Specialization) Data() SpecializationData {
	return d.SpecializationData
}

func (d *Specialization) SetData(data SpecializationData) {
	d.SpecializationData = data
}
