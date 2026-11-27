# 01. Отчёт: справочники, годы, экспорты и отчёты на операциях

`go build ./... && go vet ./... && go test ./...` в `backend/` проходят (и `go test -race ./internal/usecases/`).

## Что сделано

1. **Модели.** Во всех действиях (`FacultyAction`, `DepartmentAction`, `DisciplineAction`, `SpecializationAction`, `TeacherAction`, `GroupAction`, `YearAction`, `FileExportAction`, `FileReportAction`) поле `actorName` заменено на `operationID`, добавлен геттер `OperationID()`. Конструкторы `NewXAction(id, operationID, revertsActionID, ...)`.
   - Геттеры полного состояния после действия: `NewFaculty()`, `NewDepartment()`, `NewDiscipline()`, `NewSpecialization()`, `NewTeacher()`, `NewGroup()` (`*StudentGroup` или `*PostgraduateGroup`), `NewYear()`.
   - Новые хелперы: `NewGroupActionOf(id, opID, reverts, group)`, `GroupWithDeletedAt(group, deletedAt)`, `NewYearActionOf(id, opID, reverts, year)`.
   - Попутно исправлено: у `FacultyAction` поле называлось `disciplineID`; `NewYearAction` не принимал `name`. `FileExportAction.fileID` теперь `uuid.UUID`, а не указатель. У `FileReport` появился `yearName`: `NewFileReport(id, yearName, deletedAt, teacherID)`.
   - `OperationKindImportCatalogs` добавлен в конец `iota`, поэтому значения прежних меток не изменились. В `openapi/pstu-tl.yaml` в enum `OperationKind` добавлено `importCatalogs`.
2. **Репозитории** (`interfaces.go`). Справочники, группы, преподаватели и годы устроены как файлы импорта:
   - `InsertX(ctx, x, operationID)` и `UpsertXs(ctx, xs, operationID)` пишут действие создания;
   - `ApplyXActions` служит Write-точкой (жёстких проверок нет);
   - добавлен `GetXActionsByOperation`.
   Удалены `EditX`, `SoftDeleteX`, `RestoreX`, `RevertXAction`.
   У экспортов и отчётов: `ApplyFileXActions` и `GetFileXActionsByOperation`, удалены `SoftDelete/Restore/Revert*`.
3. **Адаптеры** (`usecases/catalog_history.go`). Это `NewFacultyHistory`, `NewDepartmentHistory`, `NewDisciplineHistory`, `NewSpecializationHistory`, `NewGroupHistory`, `NewTeacherHistory`, `NewYearHistory`, `NewFileExportHistory`, `NewFileReportHistory`. Все построены на одном обобщённом `entityLog[A, S]` (лог по id сущности, откат через `Apply*Actions`) поверх `NewHistoryDomain`, строго по примеру из 00.
4. **Сервисы.** У каждого сервиса справочника и года есть конструктор `NewXService(transactor, operationRepo, repo)`. Каждое изменение выполняется одной транзакцией: операция `Edit` с `yearName = nil`, затем чтение текущего состояния, затем одно действие с новым состоянием. Общий код лежит в `usecases/catalog_ops.go` (`catalogOps.write`, `insertEntity`, `changeEntity`). Методы `RevertAction` удалены: откат идёт только через `HistoryService.Revert`. Методы `GetHistory`/`GetHistoryByID`/`GetHistoryByName` оставлены. Проверок ссылок при удалении нет (ADR).
5. **Импорт = две операции в одной транзакции.** Порядок такой:
   1. файл;
   2. операция `ImportCatalogs` (`yearName` nil, `fileID` файла), под ней `resolveRows` делает upsert справочников и групп;
   3. операция `Import` (файл и записи).
   `InsertFileImport` переехал перед `resolveRows`, потому что обе операции ссылаются на файл.
6. **Тесты** (`catalog_history_test.go`, фейки в `fakes_catalog_test.go`, `fakes_crud_test.go`, `fakes_test.go`).
   - `TestCatalogs_RevertScenario`: проходит на 8 доменах (факультет, кафедра, дисциплина, специальность, преподаватель, студенческая и аспирантская группа, год). Шаги: создание → правка → Revert правки → Revert отката, затем Revert создания без `force` (конфликт с точным списком из трёх операций) и с `force` (сущность удалена).
   - `TestCatalogs_DeleteRestoreRevert`: откат удаления и восстановления.
   - `TestFileExportsReports_Revert`: экспорт и отчёт.
   - `TestImportFile_CatalogsOperation`: справочники лежат только в своей операции, её `Revert` не трогает файл и записи, `DeleteFile` не трогает справочники.
   - Старые тесты, которые брали `GetOperationsByFile()[0]` как операцию импорта, переведены на хелпер `impImportOp`.

## Отклонения и решения

- **Ядро не менялось.** Единственная правка в `models/operation.go` — новая метка, её разрешило ТЗ.
- **Год как сущность ядра.** Ядро ведёт сущности по `uuid.UUID`, а ключ года — номер. В адаптере номер кладётся в последние 8 байт нулевого uuid (`yearEntityID`/`yearNameOf`). С v7 такой id не пересекается. Это вариант без правки ядра. Альтернатива — дженерик по типу ключа в `DomainLog`, но это правка ядра.
- **Экспорты и отчёты.** Сервисов у них нет, поэтому операции им пока никто не создаёт. Готовы модели, репозиторий, адаптер, фейки и тест. Будущий сервис должен создавать операцию с годом файла и писать действие через `ApplyFileXActions`, как `FileImportService`.
- **Пустая операция справочников.** Если все справочники файла уже существуют, операция `ImportCatalogs` остаётся без действий, и её `Revert` возвращает `ErrCannotRevertAction`. Чтобы её не писать, нужен upsert, который сообщает, создал ли он что-нибудь, или отдельный поиск существующих. Сделал проще и оставил вопрос.
- **Upsert не восстанавливает** удалённый справочник с тем же именем, а переиспользует его как есть. Так было и до задачи. Ссылка на удалённый справочник — мягкая ошибка.
- **Повторное удаление.** Удаление уже удалённого справочника (и восстановление живого) пишет действие и не возвращает ошибку. Записи в таком случае отвечают `ErrBadRequest`, для справочников новых запретов не добавлял.

## Блокировка при откате справочников без года

Глобальный мьютекс справочников не нужен, его я не добавлял. Хватает транзакции БД при одном условии для репозитория, оно описано ниже.

- Мьютекс года нужен записям из-за межсущностной жёсткой проверки, уникальности `RecordKey` в году. У справочников жёстких проверок нет, каждая сущность независима.
- Остаётся гонка на одной сущности. `Revert` проверил `IsOnTop`, параллельная правка закоммитилась, а откат записал состояние, рассчитанное по устаревшему стеку. По последствиям это то же, что `Revert` с `force`: данные не теряются, обе версии видны в логе, их можно откатить. Но конфликт пользователю не покажут.
- Чтобы исключить и это, реализация репозитория должна читать лог сущности в `EntityActions` (`GetXActions`) под `SELECT ... FOR UPDATE` строки сущности, либо транзакции отката должны идти с `SERIALIZABLE`. В коде usecases это не выражается, поэтому записано в открытые вопросы.
- Upsert справочников из импортов разных лет идёт под разными мьютексами года. От дублей защищает уникальный индекс по ключу справочника и `INSERT ... ON CONFLICT` в репозитории.

## Открытые вопросы

1. Писать ли пустую операцию `ImportCatalogs`, или upsert должен сообщать о созданных справочниках, чтобы её не создавать?
2. Нужна ли блокировка строк в репозитории (`FOR UPDATE` в чтении лога или `SERIALIZABLE`) для точных конфликтов на справочниках? См. раздел выше.
3. Нужно ли запрещать (`ErrBadRequest`) удаление уже удалённого и восстановление живого справочника, как у записей?
4. Должен ли upsert импорта восстанавливать удалённый справочник с тем же именем (действие под операцией `ImportCatalogs`)?
5. Сервисы экспортов и отчётов ещё не написаны. Кто создаёт их операции и с какой меткой?
6. `YearRepository.GetYearsByIDs(uuid)` выглядит лишним: у годов нет uuid. Я его не трогал.
