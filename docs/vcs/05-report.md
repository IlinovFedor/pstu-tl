# 05. Отчёт: uuid года и пакетная загрузка действий

`go build ./... && go vet ./... && go test ./...` в `backend/` проходят, `go test -race ./internal/usecases/` тоже. `grep -rn "yearName\|YearName" backend/internal` ничего не находит: поле с номером года называется `name` (`Year.Name()`, `YearAction.NewName()`).

## Что сделано

1. **Модель года.**
   - `Year` получил `id` (`Id()`), номер остался полем `name`. Конструктор теперь `NewYear(id, name, ...)`.
   - `YearAction` ссылается на `yearID` (`YearID()`) и хранит полное состояние, включая номер (`NewName()`).
   - Новая ошибка `models.ErrDuplicateYear`. По контракту `YearRepository` номер уникален среди всех годов, включая удалённые. Нарушение возвращают `InsertYear` и `ApplyYearActions`. Фейк эмулирует индекс (`checkYearNumber`). Тест: `TestYears_DuplicateName`.
2. **Ссылки на год по id.**
   - `yearName int` заменён на `yearID uuid.UUID` в `Record`, `FileImport`, `FileExport`, `FileReport`. У `Operation` теперь `yearID *uuid.UUID` (`YearID()`), у `OperationFilter` — `YearID`. `Locks` держит мьютексы по id года.
   - Репозитории тоже переведены на id года: `CalculationRepository`, `Get{Disciplines,Specializations,Teachers,Records,Distributions}ByYear`, `YearRepository.GetYear/GetYearActions`.
   - Методы `GetFile{Import,Export,Report}sByYearName` переименованы в `GetFile{Import,Export,Report}sByYear`, `GetFileReportsDataByYearName` — в `GetFileReportsDataByYear`.
   - Сервисы (`RecordService`, `DistributionService`, `FileImportService`, `YearService`) принимают и возвращают id года.
   - Ключ записи и хеш файла уникальны в пределах `yearID`, комментарии к индексам исправлены: `(year_id, hash)`.
3. **Операции года.** Создание, правка ставок, удаление и восстановление года пишутся операцией этого года (`yearID` = id года) под мьютексом года. Для этого добавлен `catalogOps.forYear(id)`. Откат операции года тоже получает `yearID` и мьютекс года через `Locks.Operation`.
4. **`YearEntityID`/`YearNameOfEntityID` удалены** вместе с тестом. Адаптер `NewYearHistory` работает по `YearAction.YearID` и `GetYearActions(id)`. `?domain=years&id=<yearId>` использует обычный путь, как у остальных доменов.
5. **Пакетная загрузка.**
   - Во всех 12 доменах `Get*ActionsByOperation(id)` заменён на `Get*ActionsByOperations(ids)`.
   - `DomainLog.ActionsByOperations(ids)`.
   - `HistoryDomain.OperationActions(ctx, ids)` возвращает `map[operationID][]OperationAction`.
   - Лента (`GetOperations`) собирает id всех операций страницы и делает по одному вызову на домен (`operationsActions`). `GetOperation` и откат передают один id.
   - Тест `TestFeed_BatchLoadsActions` считает вызовы через счётчики в фейках записей и годов. На страницу из 1 и из 20 операций приходится ровно по одному вызову на домен.
6. **Тесты.**
   - Существующие тесты переведены: `crudYear`/`impYear` теперь `uuid`, `newFakes(ids...)` заводит годы с номерами 2023, 2024 и т.д.
   - Новые тесты:
     - `TestYears_SameRecordKeyInTwoYears`: один ключ в двух годах не конфликтует, в одном году конфликтует;
     - `TestFeed_YearHoldsOwnYearChanges`: `?year=` содержит создание и правку ставок своего года и не содержит операций другого года, `?domain=years&id=` даёт те же операции, откат правки — тоже операция года;
     - `TestYears_DuplicateName`.

## Отклонения и решения

- **Импорт читает год до блокировок.** Разбору нужен номер года (год набора аспирантов), поэтому `ImportFile(yearID, ...)` сначала читает год, потом разбирает файл с `year.Name()`. Под мьютексами год проверяется ещё раз, как и раньше. Номер года не меняется: `UpdateYear` правит только ставки.
- **Операция года берёт только мьютекс года.** Справочники она не трогает, поэтому мьютекс справочников ей не нужен. Порядок «справочники, потом год» по-прежнему соблюдает только импорт.
- **Счётчик вызовов** есть только в фейках записей и годов: этого достаточно для проверки. В остальных фейках его нет.
- **Фейк `GetOperations` с `Domain`** тоже проверяет домен одним пакетным вызовом по всем кандидатам, без цикла по операциям.
- **Параметр разбора РНК** переименован из `yearName` в `yearNumber`. Это номер года, а не ссылка на год.

## Открытые вопросы

1. Нужен ли `YearRepository.GetYearByName(number)` для транспорта, например чтобы искать год по номеру из UI? Сейчас его нет, все ручки адресуют год по `id`.
2. В БД нужны unique-индекс `years(name)` (позже `(department_id, name)`), `(year_id, hash) WHERE deleted_at IS NULL` у файлов импорта и ключ записи в пределах `year_id`.
3. `EntityActions` справочников, файлов и годов по-прежнему читает лог по одному id сущности (вопрос 3 из `03-report.md`). Пакетная загрузка в этой задаче касается только действий по операциям.
