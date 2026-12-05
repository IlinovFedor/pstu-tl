package chess

import "github.com/IlinovFedor/pstu-tl/internal/models"

// Options что разбирать помимо строк и справочников
type Options struct {
	// TeacherHours читать часы преподавателей (колонки после PK). Без него Row.Teachers пусты,
	// а колонки преподавателей не читаются вовсе
	TeacherHours bool
}

// Building корпус с аудиториями из листа КорпусMap. Строки как в файле, пробелы схлопнуты
type Building struct {
	Name       string
	Classrooms []string
}

// Teacher преподаватель из листа КафедраMap: «Доц. Архипов А. В.» даёт Job = доцент, Name = «Архипов А. В.».
// Ключ - (Department, Name)
type Teacher struct {
	Department string
	Name       string
	Job        models.UserRole
}

// Group группа из ячейки «Факультет, группа»: `ЭТФ   РИС -21-1,2бз` даёт две группы с номерами 1 и 2.
// Структура сравнима и годится ключом
type Group struct {
	Faculty          string
	Specialization   string
	YearOfEnrollment int // четыре цифры
	SequenceNumber   int
	GroupType        models.GroupType
}

// TeacherHours часы преподавателя кафедры файла (File.Department) в строке
type TeacherHours struct {
	Teacher string // Teacher.Name
	Hours   int
	Cell    string `json:"-"` // ячейка часов (`R14`), для ошибок импорта
}

// Row строка листа семестра, поля models.RecordData
type Row struct {
	RowNum       int    `json:"-"` // номер строки листа с 1, для ошибок; в хеш не входит
	Sheet        string `json:"-"` // лист семестра, для ошибок; в хеш не входит
	Term         models.Term
	Discipline   string
	Groups       []Group
	Subgroup     models.SubgroupType
	Students     int
	RecordType   models.RecordType
	Hours        int
	Stream       *int
	Building     string // пусто, если аудитории нет
	Classroom    string // пусто, если аудитории нет; иначе есть в Building из File.Buildings
	Requirements models.ClassroomRequirements
	Comment      string
	BeforeWeek1  int
	BeforeWeek2  int
	AfterWeek1   int
	AfterWeek2   int
	// Teachers ненулевые часы преподавателей в порядке колонок; только с Options.TeacherHours. В хеш не входят
	Teachers []TeacherHours
}

// File результат разбора шахматки.
//
// Справочники идут отдельными списками для upsert при импорте (ADR 0002). В списках убраны только точные
// повторы, порядок - порядок появления в файле; варианты одного имени в разном регистре остаются, их
// склеивает БД. Ссылки строк на корпус, аудиторию и преподавателей в написании КорпусMap и КафедраMap,
// поэтому каждая ссылка строки точно есть в своём списке
type File struct {
	Department  string   // кафедра файла (`ИТАС`) в написании КафедраMap: чьи колонки преподавателей на листах семестров
	Departments []string // все кафедры КафедраMap, и с одними вакансиями тоже; Department среди них
	Buildings   []Building
	Teachers    []Teacher // все кафедры листа КафедраMap
	// Disciplines, Faculties, Specializations и Groups собраны из Rows
	Disciplines     []string
	Faculties       []string
	Specializations []string
	Groups          []Group
	Rows            []Row
	// Hash SHA-256 (hex) плана строк: по нему не загружают один план дважды. Справочники, кафедра файла и часы
	// преподавателей не входят, порядок строк не важен: план с распределением и без него - один хеш
	Hash string
}
