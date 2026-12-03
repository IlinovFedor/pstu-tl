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
	Job        models.TeacherJob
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
}

// Row строка листа семестра, поля models.RecordData
type Row struct {
	RowNum       int `json:"-"` // номер строки листа с 1, для ошибок; в хеш не входит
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
	// Teachers ненулевые часы преподавателей в порядке колонок; только с Options.TeacherHours
	Teachers []TeacherHours
}

// File результат разбора шахматки
type File struct {
	Department string // кафедра файла (`ИТАС`): чьи колонки преподавателей на листах семестров
	Buildings  []Building
	Teachers   []Teacher // все кафедры листа КафедраMap
	Rows       []Row
	// Hash SHA-256 (hex) разобранного: кафедры, справочников и строк. Не зависит от порядка строк и
	// справочников; часы преподавателей входят, только если разбирались
	Hash string
}
