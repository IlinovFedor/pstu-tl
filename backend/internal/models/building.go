package models

import (
	"time"
	"uuid"
)

// BuildingData состояние корпуса
type BuildingData struct {
	namedData
}

func NewBuildingData(name string, deletedAt *time.Time) BuildingData {
	return BuildingData{namedData: newNamedData(name, deletedAt)}
}

// Building корпус
type Building struct {
	id uuid.UUID
	BuildingData
}

func NewBuilding(id uuid.UUID, data BuildingData) *Building {
	return &Building{id: id, BuildingData: data}
}

func (b Building) ID() uuid.UUID {
	return b.id
}

func (b *Building) SetID(id uuid.UUID) {
	b.id = id
}

func (b Building) Data() BuildingData {
	return b.BuildingData
}

func (b *Building) SetData(data BuildingData) {
	b.BuildingData = data
}
