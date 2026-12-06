package models

import (
	"strings"
	"time"
	"uuid"
)

// GroupType тип группы по суффиксу в имени: б, бз, бзу, боз, бозу, с, м, мз, моз; отдельно аспиранты.
// з - заочная, оз - очно-заочная, у - ускоренная
type GroupType int

const (
	GroupTypeBachelor GroupType = iota
	GroupTypeBachelorPartTime
	GroupTypeBachelorPartTimeAccelerated
	GroupTypeBachelorEvening
	GroupTypeBachelorEveningAccelerated
	GroupTypeSpecialist
	GroupTypeMaster
	GroupTypeMasterPartTime
	GroupTypeMasterEvening
	GroupTypePostgraduate
)

// StudyForm форма обучения группы. Очно-заочные группы считаются заочными
func (g GroupType) StudyForm() (StudyForm, error) {
	switch g {
	case GroupTypeBachelor, GroupTypeSpecialist, GroupTypeMaster:
		return StudyFormFullTime, nil
	case GroupTypeBachelorPartTime, GroupTypeBachelorPartTimeAccelerated,
		GroupTypeBachelorEvening, GroupTypeBachelorEveningAccelerated,
		GroupTypeMasterPartTime, GroupTypeMasterEvening:
		return StudyFormPartTime, nil
	case GroupTypePostgraduate:
		return StudyFormPostgraduate, nil
	default:
		return 0, ErrUnexpectedGroupType
	}
}

// StudyForm форма обучения: очная, заочная (с очно-заочной), аспирантура
type StudyForm int

const (
	StudyFormFullTime StudyForm = iota
	StudyFormPartTime
	StudyFormPostgraduate
)

// StudentGroupFields поля студенческой группы `ЭТФ АСУ -21-1б`: факультет и номер
type StudentGroupFields struct {
	facultyID      uuid.UUID
	sequenceNumber int
}

func NewStudentGroupFields(facultyID uuid.UUID, sequenceNumber int) StudentGroupFields {
	return StudentGroupFields{facultyID: facultyID, sequenceNumber: sequenceNumber}
}

func (s StudentGroupFields) FacultyID() uuid.UUID {
	return s.facultyID
}

func (s StudentGroupFields) SequenceNumber() int {
	return s.sequenceNumber
}

// PostgraduateGroupFields поля группы аспирантов: кафедра и СНР
type PostgraduateGroupFields struct {
	departmentID uuid.UUID
	snr          string
}

func NewPostgraduateGroupFields(departmentID uuid.UUID, snr string) PostgraduateGroupFields {
	return PostgraduateGroupFields{departmentID: departmentID, snr: strings.TrimSpace(snr)}
}

func (p PostgraduateGroupFields) DepartmentID() uuid.UUID {
	return p.departmentID
}

func (p PostgraduateGroupFields) Snr() string {
	return p.snr
}

// GroupData состояние группы. Заполнен ровно один из блоков: postgraduate у GroupTypePostgraduate,
// student у остальных типов. У аспирантов specializationID указывает на программу (ИИС, СУО, ...).
// yearOfEnrollment всегда четыре цифры (2021)
type GroupData struct {
	specializationID uuid.UUID
	yearOfEnrollment int
	groupType        GroupType
	student          *StudentGroupFields
	postgraduate     *PostgraduateGroupFields
	deletedAt        *time.Time
}

// NewStudentGroupData группа студентов; groupType не должен быть GroupTypePostgraduate
func NewStudentGroupData(specializationID uuid.UUID, yearOfEnrollment int, groupType GroupType, fields StudentGroupFields, deletedAt *time.Time) (GroupData, error) {
	if groupType == GroupTypePostgraduate {
		return GroupData{}, ErrUnexpectedGroupType
	}
	return GroupData{specializationID: specializationID, yearOfEnrollment: yearOfEnrollment, groupType: groupType, student: &fields, deletedAt: copyPtr(deletedAt)}, nil
}

// NewPostgraduateGroupData группа аспирантов, тип GroupTypePostgraduate
func NewPostgraduateGroupData(specializationID uuid.UUID, yearOfEnrollment int, fields PostgraduateGroupFields, deletedAt *time.Time) GroupData {
	return GroupData{specializationID: specializationID, yearOfEnrollment: yearOfEnrollment, groupType: GroupTypePostgraduate, postgraduate: &fields, deletedAt: copyPtr(deletedAt)}
}

func (g GroupData) SpecializationID() uuid.UUID {
	return g.specializationID
}

func (g GroupData) YearOfEnrollment() int {
	return g.yearOfEnrollment
}

func (g GroupData) GroupType() GroupType {
	return g.groupType
}

// Student поля студенческой группы; false у аспирантов
func (g GroupData) Student() (StudentGroupFields, bool) {
	if g.student == nil {
		return StudentGroupFields{}, false
	}
	return *g.student, true
}

// Postgraduate поля группы аспирантов; false у студентов
func (g GroupData) Postgraduate() (PostgraduateGroupFields, bool) {
	if g.postgraduate == nil {
		return PostgraduateGroupFields{}, false
	}
	return *g.postgraduate, true
}

func (g GroupData) DeletedAt() *time.Time {
	return copyPtr(g.deletedAt)
}

func (g *GroupData) SetDeletedAt(deletedAt *time.Time) {
	g.deletedAt = copyPtr(deletedAt)
}

// Group студенческая или аспирантская группа
type Group struct {
	id uuid.UUID
	GroupData
}

func NewGroup(id uuid.UUID, data GroupData) *Group {
	return &Group{id: id, GroupData: data}
}

func (g Group) ID() uuid.UUID {
	return g.id
}

func (g *Group) SetID(id uuid.UUID) {
	g.id = id
}

func (g Group) Data() GroupData {
	return g.GroupData
}

func (g *Group) SetData(data GroupData) {
	g.GroupData = data
}
