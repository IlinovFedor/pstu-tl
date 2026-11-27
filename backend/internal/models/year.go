package models

import (
	"time"
	"uuid"
)

// Year учебный год. id ключ года, на него ссылаются записи, файлы и операции. Номер (name)
// уникален среди годов, держит это репозиторий (models.ErrDuplicateYear)
type Year struct {
	id                 uuid.UUID
	name               int
	wageNormalHours    int
	extHourlyWageTier1 int
	extHourlyWageTier2 int
	extHourlyWageTier3 int
	wageTolerance      int
	deletedAt          *time.Time
}

func NewYear(id uuid.UUID, name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int, deletedAt *time.Time) *Year {
	return &Year{id: id, name: name, wageNormalHours: wageNormalHours, extHourlyWageTier1: extHourlyWageTier1, extHourlyWageTier2: extHourlyWageTier2, extHourlyWageTier3: extHourlyWageTier3, wageTolerance: wageTolerance, deletedAt: deletedAt}
}

func (y *Year) Id() uuid.UUID {
	return y.id
}

func (y *Year) DeletedAt() *time.Time {
	return y.deletedAt
}

func (y *Year) SetDeletedAt(deletedAt *time.Time) {
	y.deletedAt = deletedAt
}

func (y *Year) Name() int {
	return y.name
}

func (y *Year) SetName(name int) {
	y.name = name
}

func (y *Year) WageNormalHours() int {
	return y.wageNormalHours
}

func (y *Year) SetWageNormalHours(wageNormalHours int) {
	y.wageNormalHours = wageNormalHours
}

func (y *Year) ExtHourlyWageTier1() int {
	return y.extHourlyWageTier1
}

func (y *Year) SetExtHourlyWageTier1(extHourlyWageTier1 int) {
	y.extHourlyWageTier1 = extHourlyWageTier1
}

func (y *Year) ExtHourlyWageTier2() int {
	return y.extHourlyWageTier2
}

func (y *Year) SetExtHourlyWageTier2(extHourlyWageTier2 int) {
	y.extHourlyWageTier2 = extHourlyWageTier2
}

func (y *Year) ExtHourlyWageTier3() int {
	return y.extHourlyWageTier3
}

func (y *Year) SetExtHourlyWageTier3(extHourlyWageTier3 int) {
	y.extHourlyWageTier3 = extHourlyWageTier3
}

func (y *Year) WageTolerance() int {
	return y.wageTolerance
}

func (y *Year) SetWageTolerance(wageTolerance int) {
	y.wageTolerance = wageTolerance
}

// YearAction модель изменения года: состояние после изменения целиком. Получается только
// из репозитория, append-only
type YearAction struct {
	id                    uuid.UUID
	operationID           uuid.UUID
	revertsActionID       *uuid.UUID
	yearID                uuid.UUID
	newName               int
	newWageNormalHours    int
	newExtHourlyWageTier1 int
	newExtHourlyWageTier2 int
	newExtHourlyWageTier3 int
	newWageTolerance      int
	newDeletedAt          *time.Time
}

func NewYearAction(id uuid.UUID, operationID uuid.UUID, revertsActionID *uuid.UUID, yearID uuid.UUID, newName int, newWageNormalHours int, newExtHourlyWageTier1 int, newExtHourlyWageTier2 int, newExtHourlyWageTier3 int, newWageTolerance int, newDeletedAt *time.Time) *YearAction {
	return &YearAction{id: id, operationID: operationID, revertsActionID: revertsActionID, yearID: yearID, newName: newName, newWageNormalHours: newWageNormalHours, newExtHourlyWageTier1: newExtHourlyWageTier1, newExtHourlyWageTier2: newExtHourlyWageTier2, newExtHourlyWageTier3: newExtHourlyWageTier3, newWageTolerance: newWageTolerance, newDeletedAt: newDeletedAt}
}

// NewYearActionOf действие, которое приводит год в состояние y
func NewYearActionOf(id uuid.UUID, operationID uuid.UUID, revertsActionID *uuid.UUID, y Year) *YearAction {
	return NewYearAction(id, operationID, revertsActionID, y.id, y.name, y.wageNormalHours, y.extHourlyWageTier1,
		y.extHourlyWageTier2, y.extHourlyWageTier3, y.wageTolerance, y.deletedAt)
}

func (y YearAction) NewDeletedAt() *time.Time {
	return y.newDeletedAt
}

func (y YearAction) NewWageTolerance() int {
	return y.newWageTolerance
}

func (y YearAction) NewExtHourlyWageTier3() int {
	return y.newExtHourlyWageTier3
}

func (y YearAction) NewExtHourlyWageTier2() int {
	return y.newExtHourlyWageTier2
}

func (y YearAction) NewExtHourlyWageTier1() int {
	return y.newExtHourlyWageTier1
}

func (y YearAction) NewWageNormalHours() int {
	return y.newWageNormalHours
}

func (y YearAction) YearID() uuid.UUID {
	return y.yearID
}

func (y YearAction) NewName() int {
	return y.newName
}

func (y YearAction) RevertsActionID() *uuid.UUID {
	return y.revertsActionID
}

func (y YearAction) OperationID() uuid.UUID {
	return y.operationID
}

func (y YearAction) Id() uuid.UUID {
	return y.id
}

// NewYear состояние после изменения
func (y YearAction) NewYear() Year {
	return Year{id: y.yearID, name: y.newName, wageNormalHours: y.newWageNormalHours, extHourlyWageTier1: y.newExtHourlyWageTier1,
		extHourlyWageTier2: y.newExtHourlyWageTier2, extHourlyWageTier3: y.newExtHourlyWageTier3,
		wageTolerance: y.newWageTolerance, deletedAt: y.newDeletedAt}
}
