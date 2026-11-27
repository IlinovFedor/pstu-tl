# 00. Фундамент: `.xls`, модели, интерфейсы, стек

Сначала прочитайте [README.md](README.md). Задача делается **одна, до остальных**. Её результат станет контрактом для 01–04, поэтому сигнатуры должны быть окончательными.

## Владеет

`backend/internal/models/*`, `backend/internal/usecases/interfaces.go`, `backend/internal/usecases/rnk_types.go` (новый), удаление старого парсера и его тестов, правки существующих сервисов ровно настолько, чтобы всё собиралось.

## 1. Выбор библиотеки `.xls` (до кода)

excelize бинарный `.xls` не читает. Кандидаты: `github.com/shakinm/xlsReader`, `github.com/extrame/xls`, `github.com/pbnjay/grate`.

1. Во временном модуле **вне репозитория** прочитать ими семь образцов (пути в README) и сравнить поячеечно с конвертацией LibreOffice (`soffice --headless --convert-to csv`).
2. Обязательно совпадают: кириллица; **сырые числа** (ставка `0.059518`, а не показанное `0.060`); номера строк; пустые ячейки; отрицательные значения.
3. Записать в отчёт, какая библиотека выбрана и почему, плюс расхождения у остальных.

Скачивание пакетов требует разрешения пользователя. Если ни одна библиотека не подошла, **остановиться и спросить**.

## 2. Модели

**`group.go`**
- `Group` → `BaseGroup` (id, specializationID, yearOfEnrollment, groupType, deletedAt) + `StudentGroup` (+ facultyID, sequenceNumber) + `PostgraduateGroup` (+ departmentID, snr). Интерфейс `Group` с геттерами `BaseGroup`. У аспирантов `specializationID` указывает на программу (ИИС, СУО, …).
- `GroupType`: `б бз бзу с сз сзу м мз` + аспиранты. Сейчас `м` ошибочно `GroupTypePostgraduate`: переименовать в `GroupTypeMaster`, добавить `GroupTypeMasterPartTime` (`мз`) и `GroupTypePostgraduate`.
- `StudyForm` (очная, заочная, аспирантура) и `GroupType.StudyForm()`: очная `б с м`, заочная `бз бзу сз сзу мз`.
- `GroupAction`: поправить под новые поля.

**`department.go`** (новый): `Department` и `DepartmentAction` по образцу `faculty.go`.

**`record.go`**
- `RecordType`, 14 значений = колонки часов: лекций, практик, КСР, лаборат., экзамены, зачеты, КР и КП, контр. раб., уч. прак., ВКР, ГЭК, рец. ВКР, НКР, рец. НКР. Старые `КП`, `КР`, `ДифЗач`, `ГосЭкз`, `ПрПр`, `ПредПр`, `УчПр` удалить.
- `WorkType` (колонка «Тип»): пусто, `Дисциплины (модули)`, `Дисциплины (модули)в`, `П`, `Пв`, `МиЕН`, `МиЕНв`, `ПиНИР`, `М`, `У`, `Научные исследования`, `Практики`. Сокращения не расшифровывать, значения известны только как строки.
- Новые типы:

```go
type BudgetContract struct{ budget, contract float64 }

type Plan struct {
	students    BudgetContract
	hours       map[RecordType]int // только ненулевые
	rates       *BudgetContract    // nil в почасовом фонде и у заочников с рублями
	hourlyHours *BudgetContract    // только «ИГА (почасовой фонд)»
	costRub     *int               // прирост заочников с рублями
}

type RecordData struct {
	term         Term
	section      string // подраздел РНК, часть ключа
	disciplineID uuid.UUID
	groups       []GroupsSubgroups // из РНК подгруппа всегда Both
	workType     WorkType
	laborHours   int
	plan         Plan
	deletedAt    *time.Time
}

type Record struct {
	id       uuid.UUID
	yearName int
	RecordData
}

type OperationKind int // импорт, удаление файла, восстановление файла, правка, массовая правка, откат

type Operation struct {
	id                 uuid.UUID // v7, задаёт порядок
	actorName          string
	kind               OperationKind
	fileID             *uuid.UUID
	revertsOperationID *uuid.UUID
}

type RecordAction struct {
	id          uuid.UUID
	operationID uuid.UUID
	recordID    uuid.UUID
	newData     RecordData // состояние целиком
}
```

- Методы `Plan`: сложение (доп. нагрузка) и проверка «часы ниже нуля». Ставки, рубли и `hourlyHours` складываются, `nil` считается нулём, но остаётся `nil`, если `nil` с обеих сторон.
- Убрать у `Record` `importFileID`, `recordType`, `goalHours`, `studentsAmount`, `teachersHours`, `isError`. Перенести `TeacherHours` в `distribution.go` без изменений.

**`distribution.go`** (новый)

```go
type Distribution struct {
	recordID      uuid.UUID
	teachersHours map[RecordType][]TeacherHours
	isError       bool
}

type DistributionAction struct {
	id               uuid.UUID
	operationID      uuid.UUID
	recordID         uuid.UUID
	newTeachersHours map[RecordType][]TeacherHours
	newIsError       bool
}
```

**`file_import.go`**: `ImportMode` (Replace, Increment); `ImportOptions{mode, zeroForms []StudyForm}` с методом проверки; поле `options` в `FileImport`.

**Стек отката** (`models/action_stack.go`, новый), общий алгоритм для обоих логов:
- на входе действия записи в порядке id;
- обычный action кладётся на стек, откат action *j* возвращает стек к состоянию **до** *j*, а *j* может быть откатом (redo);
- на выходе текущее состояние (вершина) и признак «action на вершине». Пустой стек `Record` означает `deletedAt`.
- Покрыть тестами: откат, откат отката, откат не с вершины.

**`errors.go`**: ошибки разбора (шапка не найдена, студенты, тип, вид группы, «Итого» ≠ сумма, «Итого по кафедре» ≠ сумма, минус без базы, план ниже нуля), `ErrInvalidImportOptions`, `ErrUnknownDepartment`. Формат прежний: `CellError` / `ParseError`.

## 3. Контракт парсера (`usecases/rnk_types.go`)

Промежуточный результат разбора, который 01 заполняет, а 02 потребляет:

```go
type rnkFormat int // студенты со ставками, студенты с рублями, аспиранты

type rnkGroup struct { /* студенты: факультет, специальность, год (4 цифры), номер, тип
                         аспиранты: программа, кафедра, СНР, год набора */ }

type rnkRow struct {
	rowNum     int // номер строки листа, для ошибок
	term       models.Term
	section    string
	discipline string // без «12.», пробелы схлопнуты
	groups     []rnkGroup
	workType   models.WorkType
	laborHours int
	plan       models.Plan
}

type rnkFile struct {
	format rnkFormat
	rows   []rnkRow
	hash   string
}

// parseRNK реализует задача 01; здесь заглушка
func parseRNK(data []byte, yearName int) (*rnkFile, error)
```

Если для полей нужна другая форма, это решается здесь, до параллельных задач.

## 4. Интерфейсы (`interfaces.go`)

- `RecordsRepository`: `GetRecordsByYear(ctx, yearName, showDeleted)`, `GetRecord`, `InsertRecords(ctx, records, operationID)`, `ApplyRecordActions(ctx, actions)` (дописать лог и обновить состояние), чтение лога по записи, году и операции. Убрать `EditRecord`, `SoftDelete/Restore/RevertRecordsByFileID`.
- `DistributionRepository`: чтение по записи и году, `ApplyDistributionActions`, чтение лога.
- `OperationRepository`: вставка, получение, список по году и по файлу.
- `DepartmentRepository`: как `FacultyRepository`, плюс `UpsertDepartments`.
- `GroupRepository`: upsert и CRUD отдельно для `StudentGroup` и `PostgraduateGroup`, общее чтение `[]models.Group`.
- `FileImportRepository`: `GetFileImportAction`.

## 5. Чтобы сборка оставалась зелёной

- Удалить старый парсер из `file_import_service.go` (`parseSheet`, константы столбцов, `regexGroupName`, `hash`, `importRecord`). `intern` и `upsertBatch` можно оставить или перенести, их возьмут 01 и 02.
- `ImportFile`, `DeleteFile`, `RestoreFile`, `RevertAction` оставить с новыми сигнатурами и телом `return nil, errors.ErrUnsupported`: их реализует 02.
- Удалить `import_file_test.go`, `file_import_service_test.go`, `testdata/test1.golden`, `testdata/test1–3.xlsx`. Фейковые репозитории из `import_file_test.go` перенести в `usecases/fakes_test.go` под новые интерфейсы: их используют 02 и 03.
- `GroupService` и остальные сервисы поправить под новые модели минимально; полноценные изменения в 03.

## Готово, когда

- Библиотека `.xls` выбрана, добавлена в `go.mod`, расхождения описаны в отчёте.
- `go build`, `go vet`, `go test` проходят. Тесты стека и `Plan` есть.
- Задача закоммичена в ветке и смержена в `docs/rnk-import-plan`.
