# 03. Отчёт: ленты операций, один откат, инварианты в repo, блокировки

`go build ./... && go vet ./... && go test ./...` в `backend/` проходят, `go test -race ./internal/usecases/` тоже.

## Что сделано

1. **Ленты** (`usecases/history_feed.go`).
   - `HistoryService.GetOperations(ctx, OperationFilter)`. Без `Domain` и без `YearName` возвращает `ErrBadRequest`. `EntityID` без `Domain` и неизвестный домен тоже дают `ErrBadRequest`. Операции идут по убыванию id, курсор = id последней операции страницы. У каждой операции первые `FeedOperationActions = 50` действий и `ActionsTotal`. С `Domain`/`EntityID` в операции остаются только действия этого домена или этой сущности.
   - `HistoryService.GetOperation(ctx, id, cursor, limit)` отдаёт операцию со всеми действиями постранично, по возрастанию id. Курсор = id последнего действия.
   - Действие в ответе — `OperationAction{Domain, EntityID, Action}`, где `Action` — значение действия своего домена. Транспорт разбирает его через type switch.
   - Фильтр уходит в репозиторий одним методом `OperationRepository.GetOperations(ctx, OperationFilter)`. Этот же тип использует сервис.
   - Действия грузятся через существующие `Get*ActionsByOperation` каждого домена. Для этого у `HistoryDomain` появились `Domain()` и `OperationActions()`, а `NewHistoryDomain` теперь принимает имя домена.
   - Имена доменов: `models.Domain`, `models.Domains`, `models.ParseDomain`.
   - Удалены:
     - у всех сервисов `GetHistory`, `GetHistoryByID`, `GetHistoryByYear`, `GetHistoryByName`, а также `RecordService.GetOperations`;
     - методы репозиториев «весь лог»: `Get*sActions`, `GetFilesImportsActionsByYearName`, `GetFilesReportsActionsByYearName`, `GetFilesExportsActions`, `GetYearsActions`;
     - `GetRecordActions`, `GetRecordsActionsByYear`, `GetDistributionActions`, `GetDistributionsActionsByYear`, `GetOperationsByYear`, `GetOperationsByFile`.
   - `Get<X>Actions(id)` у справочников, файлов и годов остались: по ним ядро строит стеки.
2. **Один откат на операцию.**
   - Если `revertsOperationID` уже занят, `InsertOperation` возвращает `*models.AlreadyReverted` (`ErrAlreadyReverted`, геттер `RevertedBy()`). Фейк эмулирует уникальный индекс.
   - В `HistoryService.revert` операция отката вставляется первой, до расчёта стеков. Поэтому повторный откат получает ошибку из repo, а не `RevertConflict`: откат исходной операции сам по себе «поздняя» операция. Ошибка приходит и с `force`.
   - Тест `TestRevert_Chain` проходит цепочку X ← R1 ← R2 ← R3: X, R1 и R2 повторно не откатываются, R3 откатывается в R4.
3. **Уникальность в repo.**
   - `ensureUniqueKeys` удалён. `recordWriter` только пишет: сначала правки, потом вставки.
   - Контракт `RecordsRepository`: индекс проверяется по итоговому состоянию вызова (`DEFERRABLE`). Фейки проверяют его в `InsertRecords` и `ApplyRecordActions`. Тест на ключи переписан на контракт repo (`TestRecordKeyIndex`).
   - Предпроверка импорта (`matchRecords`, ошибки строк) осталась.
   - Хеш файла: `GetFileImportByHash` и предпроверка удалены. `InsertFileImport` и `ApplyFileImportActions` возвращают `ErrDuplicateFileData`, фейк эмулирует частичный индекс.
   - `TestRestoreFile_DuplicateHash` проверяет, что `RestoreFile` и `Revert` удаления F1 при живом F2 с тем же хешем дают `ErrDuplicateFileData`.
4. **Журнал по сущностям.** Добавлены `GetRecordActionsByRecords(ids)` и `GetDistributionActionsByRecords(ids)`. Журнал года ядро больше не читает.
5. **Блокировки** (`usecases/locks.go`).
   - Один `*Locks` на процесс (`NewLocks`) передаётся в конструкторы. Методы: `Catalogs()`, `Year(y)`, `CatalogsAndYear(y)` (справочники, потом год) и `Operation(op)` (год, если он есть, иначе справочники).
   - Кто какие блокировки берёт:
     - импорт берёт обе;
     - правки справочников и годов (`catalogOps.write`) берут справочники;
     - `Revert` берёт область операции;
     - `DeleteFile` и `RestoreFile` берут год.
   - `TestLocks_NoDeadlock` запускает параллельно импорты, создание, правку и откат факультетов, создание и откат записей и ленту. Тест проходит под `-race` с таймаутом.
6. **Вопросы из 01.**
   - Пустой операции справочников при импорте нет. `Upsert*` принимают `LazyOperation`: импорт создаёт операцию при первом вызове, то есть только когда upsert что-то пишет.
   - Upsert восстанавливает удалённый справочник или группу с тем же ключом (тот же id): пишет действие с `deletedAt = nil` под операцией справочников.
   - Повторное удаление или восстановление факультета, кафедры, дисциплины, специальности, преподавателя, группы или года даёт `ErrBadRequest`, операция не пишется.

## Отклонения и решения

- **Год у правок записей и распределения.** `RecordService` и `DistributionService` тоже берут мьютекс года, хотя в карточке это не сказано. Иначе откат операций года мог бы пропустить параллельную правку, и конфликт был бы неточным. Год записи читается до блокировки: он не меняется.
- **`DeleteFile`** откатывает операцию последнего действия файла, а не операцию импорта. При правиле «один откат» удаление после восстановления — это откат восстановления (`TestDeleteFile_AfterRestore`). `RestoreFile` работает как раньше.
- **Конструкторы** получили параметр `locks *Locks`: `NewHistoryService(tx, opRepo, locks, domains...)`, `NewFileImportService(tx, locks, ...)`, `NewXService(tx, locks, opRepo, repo)` у справочников и годов, `NewRecordService(tx, locks, ...)`, `NewDistributionService(tx, locks, ...)`.
- **Лимиты.** По умолчанию 50, больше 200 обрезается до 200, отрицательный лимит даёт `ErrBadRequest`. Обе ленты читают в одной транзакции, чтобы операции и действия были из одного снимка.
- **Лента года** содержит только операции с этим годом. Операция справочников импорта (без года) в неё не входит, она видна по `fileId` или `domain`.
- **`id` для `domain=years`.** Это `models.YearEntityID(номер)`: функция переехала из `usecases` в `models`, чтобы ею пользовались транспорт и repo.
- **Фейки.**
  - `fakeTransactor` выполняет транзакции по одной (как SERIALIZABLE).
  - У `fakeOperationRepo` свой мьютекс: `GetOperation` вызывается до блокировки, вне транзакции.
  - `GetOperationsByYear` и `GetOperationsByFile` остались только как помощники тестов.
- **`setDeleted` и `update`** (`catalog_ops.go`) — общие помощники для запрета повторного удаления. Функция `change` в `changeEntity` теперь возвращает ошибку.

## Открытые вопросы

1. Как задавать `id` года в API: числом (транспорт переводит его в `YearEntityID`) или uuid? Это для 04.
2. Лента делает `Get*ActionsByOperation` по каждому домену на каждую операцию страницы, это до 12×50 запросов. Пакетный метод по списку операций можно добавить, когда появится repo.
3. `EntityActions` справочников, файлов и годов по-прежнему читает лог по одному id. Для операций справочников импорта с сотнями сущностей нужен пакетный метод, как у записей.
4. В БД нужны: unique-индекс `reverts_operation_id`, отложенный (`DEFERRABLE`) unique-индекс ключа записи и частичный `(year_name, hash) WHERE deleted_at IS NULL`.
5. Чтения до блокировки (`GetOperation` в `Revert`, файл в `inFileYear`, запись в `RecordService.change` и `DistributionService`) в фейках потокобезопасны только у операций. Поэтому `DeleteFile`, `UpdateRecord` и `SetDistribution` в тест на гонки не входят.
