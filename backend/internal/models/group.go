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

// NewGroupTypeFromString разбирает суффикс названия группы РНК (`б`, `мз`, ...).
// Аспиранты в РНК суффикса не имеют, для них принимается `асп`
func NewGroupTypeFromString(s string) (GroupType, error) {
	s = strings.ToLower(s)
	s = strings.TrimSpace(s)
	switch s {
	case "б":
		return GroupTypeBachelor, nil
	case "бз":
		return GroupTypeBachelorPartTime, nil
	case "бзу":
		return GroupTypeBachelorPartTimeAccelerated, nil
	case "с":
		return GroupTypeSpecialist, nil
	case "сз":
		return GroupTypeSpecialistPartTime, nil
	case "сзу":
		return GroupTypeSpecialistPartTimeAccelerated, nil
	case "м":
		return GroupTypeMaster, nil
	case "мз":
		return GroupTypeMasterPartTime, nil
	case "асп":
		return GroupTypePostgraduate, nil
	default:
		return 0, ErrUnexpectedGroupType
	}
}

func (g GroupType) String() (string, error) {
	switch g {
	case GroupTypeBachelor:
		return "б", nil
	case GroupTypeBachelorPartTime:
		return "бз", nil
	case GroupTypeBachelorPartTimeAccelerated:
		return "бзу", nil
	case GroupTypeSpecialist:
		return "с", nil
	case GroupTypeSpecialistPartTime:
		return "сз", nil
	case GroupTypeSpecialistPartTimeAccelerated:
		return "сзу", nil
	case GroupTypeMaster:
		return "м", nil
	case GroupTypeMasterPartTime:
		return "мз", nil
	case GroupTypePostgraduate:
		return "асп", nil
	default:
		return "", ErrUnexpectedGroupType
	}
}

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

// NewStudyFormFromString разбирает имя формы из API: fullTime, partTime, postgraduate
func NewStudyFormFromString(s string) (StudyForm, error) {
	switch strings.TrimSpace(s) {
	case "fullTime":
		return StudyFormFullTime, nil
	case "partTime":
		return StudyFormPartTime, nil
	case "postgraduate":
		return StudyFormPostgraduate, nil
	default:
		return 0, ErrUnexpectedStudyForm
	}
}

func (s StudyForm) String() (string, error) {
	switch s {
	case StudyFormFullTime:
		return "fullTime", nil
	case StudyFormPartTime:
		return "partTime", nil
	case StudyFormPostgraduate:
		return "postgraduate", nil
	default:
		return "", ErrUnexpectedStudyForm
	}
}

// Group общий интерфейс студенческих и аспирантских групп
type Group interface {
	Id() uuid.UUID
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

func (g BaseGroup) Id() uuid.UUID {
	return g.id
}

func (g *BaseGroup) SetId(id uuid.UUID) {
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
// Тип всегда GroupTypePostgraduate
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

// GroupWithDeletedAt копия группы с другим deletedAt; исходная группа не меняется
func GroupWithDeletedAt(g Group, deletedAt *time.Time) Group {
	switch g := g.(type) {
	case *StudentGroup:
		c := *g
		c.SetDeletedAt(deletedAt)
		return &c
	case StudentGroup:
		g.SetDeletedAt(deletedAt)
		return &g
	case *PostgraduateGroup:
		c := *g
		c.SetDeletedAt(deletedAt)
		return &c
	case PostgraduateGroup:
		g.SetDeletedAt(deletedAt)
		return &g
	}
	return g
}

// GroupAction модель изменения группы, состояние после изменения целиком.
// Получается только из репозитория, append-only
type GroupAction struct {
	id                  uuid.UUID
	operationID         uuid.UUID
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
	operationID uuid.UUID,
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
		operationID:         operationID,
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

// NewGroupActionOf действие, которое приводит группу в состояние g (*StudentGroup или *PostgraduateGroup)
func NewGroupActionOf(id uuid.UUID, operationID uuid.UUID, revertsActionID *uuid.UUID, g Group) *GroupAction {
	var facultyID, departmentID *uuid.UUID
	var sequenceNumber int
	var snr string
	switch g := g.(type) {
	case *StudentGroup:
		f := g.FacultyID()
		facultyID, sequenceNumber = &f, g.SequenceNumber()
	case StudentGroup:
		f := g.FacultyID()
		facultyID, sequenceNumber = &f, g.SequenceNumber()
	case *PostgraduateGroup:
		d := g.DepartmentID()
		departmentID, snr = &d, g.Snr()
	case PostgraduateGroup:
		d := g.DepartmentID()
		departmentID, snr = &d, g.Snr()
	}
	return NewGroupAction(id, operationID, revertsActionID, g.Id(), g.SpecializationID(), g.YearOfEnrollment(),
		g.GroupType(), facultyID, sequenceNumber, departmentID, snr, g.DeletedAt())
}

func (g GroupAction) Id() uuid.UUID {
	return g.id
}

func (g GroupAction) OperationID() uuid.UUID {
	return g.operationID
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

// NewGroup состояние после изменения: *PostgraduateGroup для аспирантов, иначе *StudentGroup
func (g GroupAction) NewGroup() Group {
	if g.newGroupType == GroupTypePostgraduate {
		var departmentID uuid.UUID
		if g.newDepartmentID != nil {
			departmentID = *g.newDepartmentID
		}
		return NewPostgraduateGroup(g.groupID, g.newSpecializationID, departmentID, g.newSnr, g.newYearOfEnrollment, g.newDeletedAt)
	}
	var facultyID uuid.UUID
	if g.newFacultyID != nil {
		facultyID = *g.newFacultyID
	}
	return NewStudentGroup(g.groupID, facultyID, g.newSpecializationID, g.newYearOfEnrollment, g.newSequenceNumber, g.newGroupType, g.newDeletedAt)
}
