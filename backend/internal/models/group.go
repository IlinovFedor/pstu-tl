package models

import (
	"strings"
	"time"
	"uuid"
)

// GroupType тип группы (б, бз, бзу, с, сз, сзу, м, мз, аспиранты)
type GroupType int

const (
	GroupTypeBachelorPartTime GroupType = iota
	GroupTypeBachelorPartTimeAccelerated
	GroupTypeBachelor
	GroupTypeSpecialistPartTime
	GroupTypeSpecialistPartTimeAccelerated
	GroupTypeSpecialist
	GroupTypeMaster
	GroupTypeMasterPartTime
	GroupTypePostgraduate
)

// StudyForm форма обучения. Определяет, какие записи обнуляет галочка импорта
func (g GroupType) StudyForm() (StudyForm, error) {
	switch g {
	case GroupTypeBachelor, GroupTypeSpecialist, GroupTypeMaster:
		return StudyFormFullTime, nil
	case GroupTypeBachelorPartTime, GroupTypeBachelorPartTimeAccelerated,
		GroupTypeSpecialistPartTime, GroupTypeSpecialistPartTimeAccelerated, GroupTypeMasterPartTime:
		return StudyFormPartTime, nil
	case GroupTypePostgraduate:
		return StudyFormPostgraduate, nil
	default:
		return 0, ErrUnexpectedGroupType
	}
}

// StudyForm форма обучения: очная, заочная, аспирантура
type StudyForm int

const (
	StudyFormFullTime StudyForm = iota
	StudyFormPartTime
	StudyFormPostgraduate
)

// Group общий интерфейс студенческих и аспирантских групп
type Group interface {
	ID() uuid.UUID
	SpecializationID() uuid.UUID
	YearOfEnrollment() int
	GroupType() GroupType
	DeletedAt() *time.Time
}

// BaseGroup общие поля групп. У аспирантов specializationID указывает на программу (ИИС, СУО, ...).
// yearOfEnrollment всегда четыре цифры (2021)
type BaseGroup struct {
	id               uuid.UUID
	specializationID uuid.UUID
	yearOfEnrollment int
	groupType        GroupType
	deletedAt        *time.Time
}

func NewBaseGroup(id uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, groupType GroupType, deletedAt *time.Time) BaseGroup {
	return BaseGroup{id: id, specializationID: specializationID, yearOfEnrollment: yearOfEnrollment, groupType: groupType, deletedAt: deletedAt}
}

func (g BaseGroup) ID() uuid.UUID {
	return g.id
}

func (g *BaseGroup) SetID(id uuid.UUID) {
	g.id = id
}

func (g BaseGroup) SpecializationID() uuid.UUID {
	return g.specializationID
}

func (g *BaseGroup) SetSpecializationID(specializationID uuid.UUID) {
	g.specializationID = specializationID
}

func (g BaseGroup) YearOfEnrollment() int {
	return g.yearOfEnrollment
}

func (g *BaseGroup) SetYearOfEnrollment(yearOfEnrollment int) {
	g.yearOfEnrollment = yearOfEnrollment
}

func (g BaseGroup) GroupType() GroupType {
	return g.groupType
}

func (g *BaseGroup) SetGroupType(groupType GroupType) {
	g.groupType = groupType
}

func (g BaseGroup) DeletedAt() *time.Time {
	return g.deletedAt
}

func (g *BaseGroup) SetDeletedAt(deletedAt *time.Time) {
	g.deletedAt = deletedAt
}

// StudentGroup группа студентов: `ЭТФ АСУ -21-1б` (факультет, специальность, год, номер, тип)
type StudentGroup struct {
	BaseGroup
	facultyID      uuid.UUID
	sequenceNumber int
}

func NewStudentGroup(id uuid.UUID, facultyID uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, sequenceNumber int, groupType GroupType, deletedAt *time.Time) *StudentGroup {
	return &StudentGroup{
		BaseGroup:      NewBaseGroup(id, specializationID, yearOfEnrollment, groupType, deletedAt),
		facultyID:      facultyID,
		sequenceNumber: sequenceNumber,
	}
}

func (g StudentGroup) FacultyID() uuid.UUID {
	return g.facultyID
}

func (g *StudentGroup) SetFacultyID(facultyID uuid.UUID) {
	g.facultyID = facultyID
}

func (g StudentGroup) SequenceNumber() int {
	return g.sequenceNumber
}

func (g *StudentGroup) SetSequenceNumber(sequenceNumber int) {
	g.sequenceNumber = sequenceNumber
}

// PostgraduateGroup группа аспирантов: программа (specializationID), кафедра, СНР, год набора.
// Конструктор ставит GroupTypePostgraduate, SetGroupType может сменить тип
type PostgraduateGroup struct {
	BaseGroup
	departmentID uuid.UUID
	snr          string
}

func NewPostgraduateGroup(id uuid.UUID, specializationID uuid.UUID, departmentID uuid.UUID, snr string, yearOfEnrollment int, deletedAt *time.Time) *PostgraduateGroup {
	return &PostgraduateGroup{
		BaseGroup:    NewBaseGroup(id, specializationID, yearOfEnrollment, GroupTypePostgraduate, deletedAt),
		departmentID: departmentID,
		snr:          strings.TrimSpace(snr),
	}
}

func (g PostgraduateGroup) DepartmentID() uuid.UUID {
	return g.departmentID
}

func (g *PostgraduateGroup) SetDepartmentID(departmentID uuid.UUID) {
	g.departmentID = departmentID
}

func (g PostgraduateGroup) Snr() string {
	return g.snr
}

func (g *PostgraduateGroup) SetSnr(snr string) {
	g.snr = strings.TrimSpace(snr)
}

// GroupAction модель изменения группы, состояние после изменения целиком.
// Получается только из репозитория, append-only
type GroupAction struct {
	id                  uuid.UUID
	actorName           string
	revertsActionID     *uuid.UUID
	groupID             uuid.UUID
	newSpecializationID uuid.UUID
	newYearOfEnrollment int
	newGroupType        GroupType
	newFacultyID        *uuid.UUID // только студенты
	newSequenceNumber   int        // только студенты
	newDepartmentID     *uuid.UUID // только аспиранты
	newSnr              string     // только аспиранты
	newDeletedAt        *time.Time
}

func NewGroupAction(
	id uuid.UUID,
	actorName string,
	revertsActionID *uuid.UUID,
	groupID uuid.UUID,
	newSpecializationID uuid.UUID,
	newYearOfEnrollment int,
	newGroupType GroupType,
	newFacultyID *uuid.UUID,
	newSequenceNumber int,
	newDepartmentID *uuid.UUID,
	newSnr string,
	newDeletedAt *time.Time,
) *GroupAction {
	return &GroupAction{
		id:                  id,
		actorName:           actorName,
		revertsActionID:     revertsActionID,
		groupID:             groupID,
		newSpecializationID: newSpecializationID,
		newYearOfEnrollment: newYearOfEnrollment,
		newGroupType:        newGroupType,
		newFacultyID:        newFacultyID,
		newSequenceNumber:   newSequenceNumber,
		newDepartmentID:     newDepartmentID,
		newSnr:              newSnr,
		newDeletedAt:        newDeletedAt,
	}
}

func (g GroupAction) ID() uuid.UUID {
	return g.id
}

func (g GroupAction) ActorName() string {
	return g.actorName
}

func (g GroupAction) RevertsActionID() *uuid.UUID {
	return g.revertsActionID
}

func (g GroupAction) GroupID() uuid.UUID {
	return g.groupID
}

func (g GroupAction) NewSpecializationID() uuid.UUID {
	return g.newSpecializationID
}

func (g GroupAction) NewYearOfEnrollment() int {
	return g.newYearOfEnrollment
}

func (g GroupAction) NewGroupType() GroupType {
	return g.newGroupType
}

func (g GroupAction) NewFacultyID() *uuid.UUID {
	return g.newFacultyID
}

func (g GroupAction) NewSequenceNumber() int {
	return g.newSequenceNumber
}

func (g GroupAction) NewDepartmentID() *uuid.UUID {
	return g.newDepartmentID
}

func (g GroupAction) NewSnr() string {
	return g.newSnr
}

func (g GroupAction) NewDeletedAt() *time.Time {
	return g.newDeletedAt
}
