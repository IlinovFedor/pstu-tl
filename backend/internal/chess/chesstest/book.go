// Package chesstest шахматка для тестов: книга excelize с листами, которые разбирает chess.Parse.
// Все данные выдуманы
package chesstest

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

// Листы шахматки
const (
	Autumn           = "Осенний семестр"
	Spring           = "Весенний семестр"
	SheetBuildings   = "КорпусMap"
	SheetDepartments = "КафедраMap" // парсер не читает
)

// Book шахматка кафедры ТЕСТ: справочники, оба листа семестров и три строки данных.
// Осенний семестр: строка 12 - «Информатика», ЭТФ РИС -21-1,2бз, подгруппа 1, Лаб 32 ч, поток 3, гл. 101,
// требования ИД и МА; строка 14 - «Базы данных», ЭТФ АСУ9-22-1м, РукВКР 8 ч. Весенний семестр: строка 12 -
// «Сети», СФ МАУС-23-3с, подгруппа 2, Экз 7 ч. Колонки преподавателей: R - Сидоров С. С.
// (Доц.), S - вакансия, T - Кузнецов К. К. (Зав. каф.), U - Смирнов А. Б. (Ст. пр.), V - вакансия-формула
type Book struct {
	t    testing.TB
	File *excelize.File
}

func NewBook(t testing.TB) *Book {
	t.Helper()
	b := &Book{t: t, File: excelize.NewFile()}
	b.must(b.File.SetSheetName("Sheet1", SheetBuildings))
	b.Row(SheetBuildings, 1, "A", "гл.", "Корпус1", "101", "102")
	b.Row(SheetBuildings, 2, "A", "к.А (ЭТФ)", "Корпус2", "05", "317-б")
	b.Sheet(SheetDepartments)
	b.Row(SheetDepartments, 1, "A", "АТ", "Кафедра1", "Асс. Иванов И. И.", "Декан Петров П. П.", "Вакансия 1")
	b.Row(SheetDepartments, 2, "A", "ТЕСТ", "Кафедра2", "Доц. Сидоров С. С.", "Зав. каф. Кузнецов К. К.",
		"Ст. пр. Смирнов А. Б.", "Вакансия В.")
	b.Row(SheetDepartments, 3, "A", "ПУСТ", "Кафедра3", "Вакансия 2")
	// листы 1С с GUID: парсер их не открывает
	b.Sheet("КорпусPKMap")
	b.Row("КорпусPKMap", 1, "A", "гл.", "КорпусPK1", "{05103526-c36c-44bd-bced-bcc9fc2d03c4}")
	for _, s := range []string{SheetBuildings, SheetDepartments, "КорпусPKMap"} {
		b.must(b.File.SetSheetVisible(s, false))
	}

	for _, s := range []string{Autumn, Spring} {
		b.Sheet(s)
		b.Row(s, 1, "A", "ПНИПУ", "РАСПРЕДЕЛЕНИЕ УЧЕБНОЙ НАГРУЗКИ")
		// R - S - T - U - V: преподаватель, вакансия, преподаватель, преподаватель, вакансия-формула
		b.Row(s, 1, "R", "Доц. Сидоров С. С.", "Вакансия В.", "Зав. каф. Кузнецов К. К.", "Ст. пр. Смирнов А. Б.")
		b.must(b.File.SetCellFormula(s, "V1", "Вакансии!C5"))
		b.Row(s, 2, "A", "Факультет: Электротехнический (ЭТФ)")
		b.Row(s, 3, "A", `Кафедра: Кафедра "Тестовая" (ТЕСТ)`)
		b.Row(s, 6, "A", "Наименование дисциплины", "Факультет,\nгруппа", "Кол. студ.", "Подгруппа", "Виды занятий",
			"Кол-во часов", "Сумма часов", "№ потока", "Корпус", "Аудитория", "Требования к аудитории *",
			"Комментарий", "До смены\nрасписания", "", "После смены\nрасписания", "", "PK")
		b.Row(s, 7, "M", "1 нед", "2 нед", "1 нед", "2 нед")
		b.must(b.File.SetCellFormula(s, "R8", "SUM(R10:R100)"))
		b.Row(s, 11, "A", "Дисциплины")
	}
	// полная строка: все поля, две группы, подгруппа
	b.Row(Autumn, 12, "A", "Информатика", "ЭТФ   РИС -21-1,2бз", 25, 1, "Лаб", 32, "", 3, "гл.", "101", "ИД, МА",
		"  после пар  ", 2, 4, "", 2, "{92c19b64-b893-44e0-bc9a-4c7e4e289763}")
	b.Row(Autumn, 13, "A", "Дисциплины специальности 23100001.62 (РИС  б)")
	// минимальная строка
	b.Row(Autumn, 14, "A", "Базы  данных", "ЭТФ   АСУ9-22-1м", 18, "", "РукВКР", 8)
	b.Row(Spring, 12, "A", "Сети", "СФ   МАУС-23-3с", 10, 2, "Экз", 7)
	return b
}

func (b *Book) Sheet(name string) {
	b.t.Helper()
	_, err := b.File.NewSheet(name)
	b.must(err)
}

// Row пишет значения подряд с колонки col; пустая строка - пропуск
func (b *Book) Row(sheet string, r int, col string, values ...any) {
	b.t.Helper()
	c, err := excelize.ColumnNameToNumber(col)
	b.must(err)
	for i, v := range values {
		if v == "" {
			continue
		}
		name, _ := excelize.CoordinatesToCellName(c+i, r)
		b.must(b.File.SetCellValue(sheet, name, v))
	}
}

func (b *Book) Set(sheet, cell string, v any) {
	b.t.Helper()
	b.must(b.File.SetCellValue(sheet, cell, v))
}

// Bytes файл книги (.xlsx; разбор по содержимому, макросы не нужны)
func (b *Book) Bytes() []byte {
	b.t.Helper()
	buf, err := b.File.WriteToBuffer()
	b.must(err)
	return buf.Bytes()
}

func (b *Book) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}
