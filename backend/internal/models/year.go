package models

import (
	"time"
	"uuid"
)

// YearData состояние учебного года. name - год начала (2023), не уникален: годы различаются по id
type YearData struct {
	name               int
	wageNormalHours    int
	extHourlyWageTier1 int
	extHourlyWageTier2 int
	extHourlyWageTier3 int
	wageTolerance      int
	deletedAt          *time.Time
}

func NewYearData(name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int, deletedAt *time.Time) YearData {
	return YearData{name: name, wageNormalHours: wageNormalHours, extHourlyWageTier1: extHourlyWageTier1, extHourlyWageTier2: extHourlyWageTier2, extHourlyWageTier3: extHourlyWageTier3, wageTolerance: wageTolerance, deletedAt: copyPtr(deletedAt)}
}

func (y YearData) Name() int {
	return y.name
}

func (y *YearData) SetName(name int) {
	y.name = name
}

func (y YearData) WageNormalHours() int {
	return y.wageNormalHours
}

func (y *YearData) SetWageNormalHours(wageNormalHours int) {
	y.wageNormalHours = wageNormalHours
}

func (y YearData) ExtHourlyWageTier1() int {
	return y.extHourlyWageTier1
}

func (y *YearData) SetExtHourlyWageTier1(extHourlyWageTier1 int) {
	y.extHourlyWageTier1 = extHourlyWageTier1
}

func (y YearData) ExtHourlyWageTier2() int {
	return y.extHourlyWageTier2
}

func (y *YearData) SetExtHourlyWageTier2(extHourlyWageTier2 int) {
	y.extHourlyWageTier2 = extHourlyWageTier2
}

func (y YearData) ExtHourlyWageTier3() int {
	return y.extHourlyWageTier3
}

func (y *YearData) SetExtHourlyWageTier3(extHourlyWageTier3 int) {
	y.extHourlyWageTier3 = extHourlyWageTier3
}

func (y YearData) WageTolerance() int {
	return y.wageTolerance
}

func (y *YearData) SetWageTolerance(wageTolerance int) {
	y.wageTolerance = wageTolerance
}

func (y YearData) DeletedAt() *time.Time {
	return copyPtr(y.deletedAt)
}

func (y *YearData) SetDeletedAt(deletedAt *time.Time) {
	y.deletedAt = copyPtr(deletedAt)
}

type Year struct {
	id uuid.UUID
	YearData
}

func NewYear(id uuid.UUID, data YearData) *Year {
	return &Year{id: id, YearData: data}
}

func (y Year) ID() uuid.UUID {
	return y.id
}

func (y Year) Data() YearData {
	return y.YearData
}

func (y *Year) SetData(data YearData) {
	y.YearData = data
}
