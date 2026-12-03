package models

import (
	"time"
	"uuid"
)

// ClassroomData состояние аудитории: имя и корпус
type ClassroomData struct {
	namedData
	buildingID uuid.UUID
}

func NewClassroomData(name string, buildingID uuid.UUID, deletedAt *time.Time) ClassroomData {
	return ClassroomData{namedData: newNamedData(name, deletedAt), buildingID: buildingID}
}

func (c ClassroomData) BuildingID() uuid.UUID {
	return c.buildingID
}

func (c *ClassroomData) SetBuildingID(buildingID uuid.UUID) {
	c.buildingID = buildingID
}

// Classroom аудитория
type Classroom struct {
	id uuid.UUID
	ClassroomData
}

func NewClassroom(id uuid.UUID, data ClassroomData) *Classroom {
	return &Classroom{id: id, ClassroomData: data}
}

func (c Classroom) ID() uuid.UUID {
	return c.id
}

func (c *Classroom) SetID(id uuid.UUID) {
	c.id = id
}

func (c Classroom) Data() ClassroomData {
	return c.ClassroomData
}

func (c *Classroom) SetData(data ClassroomData) {
	c.ClassroomData = data
}
