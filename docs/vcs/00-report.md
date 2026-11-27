# 00. Отчёт: ядро Write/Revert

`go build ./... && go vet ./... && go test ./...` в `backend/` проходят.

## Что сделано

1. **Модели.**
   - `Operation` переехала в `models/operation.go`. Поля: `id`, `actorName`, `kind`, `yearName *int`, `fileID`, `revertsOperationID`. Сигнатура: `NewOperation(id, yearName *int, actorName, kind, fileID, revertsOperationID)`. `IsHuman` удалён: откат больше не зависит от вида операции.
   - В `models/errors.go` добавлены `ErrRevertConflict` и `*RevertConflict` (`NewRevertConflict`, `Operations()`, `Unwrap() == ErrRevertConflict`).
   - У `FileImportAction` теперь есть `operationID`, а `actorName` убран. Сигнатура: `NewFileImportAction(id, operationID, fileID, revertsActionID, newDeletedAt)`. Состояние файла (`deletedAt`) меняется только действием в операции. Действие создания пишет импорт, удаление и восстановление — это откатные действия в той же операции, что и откат записей.
2. **Ядро отката** (`usecases/history_service.go`): `HistoryDomain`, `DomainRevert`, `DomainLog[A, S]`, `NewHistoryDomain`, `HistoryService`. Адаптеры записей, распределения и файлов импорта лежат в `usecases/history_domains.go`.
3. **Write-точка записей**: `recordWriter.write` в `usecases/record_keys.go`. Через неё идут `CreateRecord`, правка/удаление/восстановление записи, импорт (`applyImportPlan`) и откат. Ручных вызовов `ensureUniqueKeys` больше нет, остался один вызов внутри `recordWriter`.
4. **Сервисы.**
   - `RecordService.RevertOperation`, `DistributionService.RevertOperation` и `FileImportService.RevertAction` удалены. Их заменяет `HistoryService.Revert(ctx, operationID, force)`.
   - `DeleteFile` делает `revert(importOp, force=true)` с меткой `FileDelete`.
   - `RestoreFile(ctx, id, force)` делает `revert(операция последнего действия файла, force)` с меткой `FileRestore`.
   - Ограничения «удалять только последний файл года», «восстанавливать только последний удалённый» и «после удаления не было импортов» убраны. Их заменяют конфликты.
   - Удалены `lastDeleteOperation`, `lastFileOperation`, `recordStacks`, `applyReverts`.
5. **Тесты.**
   - Тесты отката перенесены на `Revert`; ожидания «не на вершине» теперь проверяют `ErrRevertConflict` и точный список операций.
   - Добавлены:
     - `TestHistory_ADRScenario` — сценарий ADR целиком;
     - `TestHistory_RevertAcrossDomains` — одна операция над записью и распределением откатывается одной операцией;
     - `TestRevert_FileImportOperation` — Revert импорта общим входом и redo;
     - тест force не с вершины;
     - тест «force не отменяет проверку ключа».
   - Сценарии «откат в занятый ключ → `ErrDuplicateRecordKey`» (`TestCrudRecord_RevertIntoTakenKey`, `TestDeleteFile_RevertIntoTakenKey`) и «redo через откат отката» (`TestCrudRecord_RevertLIFOAndRedo`, `...CreationDeletesRecord`, `...RevertBatchAndRedo`) сохранены на новом входе.

## Адаптер домена (для задачи 01)

Ядро работает с одним интерфейсом:

```go
type HistoryDomain interface {
	// nil, если у домена нет действий в op. Ничего не пишет
	PrepareRevert(ctx context.Context, op *models.Operation, now time.Time) (DomainRevert, error)
}
```

Вручную его реализовывать не нужно. Домен описывает свой лог через `DomainLog[A, S]`, а `NewHistoryDomain` делает из него `HistoryDomain`. Здесь `A` — тип действия, который реализует `models.StackAction` (`Id()`, `RevertsActionID()`), а `S` — полное состояние сущности после действия.

```go
type DomainLog[A models.StackAction, S any] interface {
	ActionsByOperation(ctx, operationID uuid.UUID) ([]A, error)           // действия домена в операции
	EntityActions(ctx, op *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]A, error) // полный лог сущностей
	EntityID(a A) uuid.UUID
	OperationID(a A) uuid.UUID
	State(a A) S                                                          // состояние после обычного действия
	Removed(entityID uuid.UUID, last S, now time.Time) S                  // стек опустел (откат создания)
	WriteReverts(ctx, op *models.Operation, reverts []RevertState[S]) error // Write-точка домена
}
type RevertState[S any] struct { EntityID, RevertsActionID uuid.UUID; State S }
```

Что делает ядро (`historyDomain.PrepareRevert`) на каждой сущности операции:

1. Строит `ActionStack` по `EntityActions` (сортирует по id).
2. Проверяет `IsOnTop` по последнему действию op. Если сущность не на вершине, собирает `OperationID` всех более поздних действий сущности (кроме самой op) в список конфликтов.
3. Берёт `StateBefore` первого действия op. Если стек станет пустым, берёт `Removed(id, текущее состояние, now)`.
4. Кладёт `RevertState{RevertsActionID: первое действие op}` в план.

`HistoryService.Revert` делает следующее:

1. Опрашивает все домены.
2. Если у op нет действий ни в одном домене, возвращает `ErrCannotRevertAction`.
3. Собирает конфликты, сортирует их по возрастанию. Если они есть и нет `force`, возвращает `*RevertConflict`.
4. Иначе вставляет операцию: `kind` Revert, `yearName` и `fileID` берёт из op, `revertsOperationID` = op.
5. Вызывает `Apply` (то есть `WriteReverts`) каждого домена.

Всё это идёт в одной транзакции и под мьютексом года, если год у операции есть.

**Пример: записи** (`history_domains.go`):

```go
type recordHistory struct{ repo RecordsRepository }

func NewRecordHistory(repo RecordsRepository) HistoryDomain {
	return NewHistoryDomain[models.RecordAction, models.RecordData](recordHistory{repo: repo})
}
func (h recordHistory) ActionsByOperation(ctx, id) ([]models.RecordAction, error) { return h.repo.GetRecordActionsByOperation(ctx, id) }
func (h recordHistory) EntityActions(ctx, op, ids) (...) { /* GetRecordsActionsByYear(*op.YearName()) + entityLogs(..., ids, RecordAction.RecordID) */ }
func (recordHistory) EntityID(a models.RecordAction) uuid.UUID        { return a.RecordID() }
func (recordHistory) OperationID(a models.RecordAction) uuid.UUID     { return a.OperationID() }
func (recordHistory) State(a models.RecordAction) models.RecordData   { return a.NewData() }
func (recordHistory) Removed(_ uuid.UUID, last models.RecordData, now time.Time) models.RecordData {
	last.SetDeletedAt(&now); return last
}
func (h recordHistory) WriteReverts(ctx, op, reverts []RevertState[models.RecordData]) error {
	// NewRecordAction(uuid.NewV7(), op.Id(), r.EntityID, &r.RevertsActionID, r.State) для каждого r
	return recordWriter{repo: h.repo}.write(ctx, *op.YearName(), op.Id(), nil, actions)
}
```

**Подключение:** домен передаётся в конструктор, ядро не меняется:

```go
history := NewHistoryService(tx, operationRepo,
	NewRecordHistory(recordsRepo), NewDistributionHistory(distributionRepo), NewFileImportHistory(fileRepo),
	NewFacultyHistory(facultyRepo) /* задача 01 */, ...)
```

Для справочника (например, факультета):

- `S` = `models.Faculty` или его данные; `Removed` возвращает `last` с `deletedAt = now`;
- `EntityActions` читает лог по id сущностей (`GetFacultyActions(id)` по каждому id или пачкой), год не нужен;
- `WriteReverts` вызывает Write-точку справочника, например `ApplyFacultyActions(actions)` в репозитории. Жёстких проверок у справочников нет, это просто запись.

Пример без года — `fileImportHistory` (лог по id файла).

В тестах набор фейков собирает `fakes.historyService()` (`fakes_test.go`). Новые домены добавляются туда.

## Отклонения от карточки и почему

- **Ветка.** Worktree был создан от `master`, а не от `docs/rnk-import-plan`. Я перемотал его fast-forward на `docs/rnk-import-plan` (`a0ef9f1`), а потом начал работу.
- **`RevertConflict`.** Вместо экспортируемого поля `Operations` — приватное поле и геттер `Operations()`, по стилю репозитория. Достаётся через `errors.As(err, &*models.RevertConflict)`.
- **Откат в занятый ключ.** Возвращает просто `ErrDuplicateRecordKey` из Write-точки, без обёртки `ErrCannotRevertAction`. Проверка ключа работает и с `force`.
- **`ErrCannotRevertAction`** остался для некорректных запросов: у операции нет действий, файл уже удалён, файл не удалён.
- **Метки операций.** Публичный `Revert` всегда ставит `kind` Revert и копирует `fileID` отменяемой операции, поэтому `Revert` импорта тоже удаляет файл, только с меткой Revert. `FileDelete` и `FileRestore` ставят только `DeleteFile` и `RestoreFile`.
- **`RestoreFile`** откатывает операцию последнего действия файла. По логу файла это всегда то действие, которое его удалило, какой бы меткой операция ни была помечена.
- **`FileImportRepository`.**
  - Удалены `SoftDeleteFileImport`, `RestoreFileImport`, `RevertFileImportAction`, `GetFileImportAction`.
  - Добавлены `ApplyFileImportActions`, `GetFileImportActionsByOperation`.
  - `InsertFileImport` больше не пишет действие. Порядок такой: файл → операция (ссылается на файл) → действие создания (ссылается на операцию).
- **Мьютекс года** переехал из `FileImportService` в `HistoryService`. Импорт, `DeleteFile`/`RestoreFile` и `Revert` операций года берут один и тот же мьютекс. Добавлен конструктор `NewFileImportService` (его не было, а приватные поля снаружи не заполнить).
- **`recordWriter`** проверяет ключ всегда, а не только при смене ключа. Для импорта эта проверка дублирует проверку в сопоставлении.
- **Write-точки распределения нет.** Жёстких проверок у распределения нет, поэтому `WriteReverts` вызывает `ApplyDistributionActions` напрямую.
- **Несколько действий одной операции на одной сущности.** Это поддержано: откат возвращает состояние до первого действия, а вершина проверяется по последнему.
- **`interfaces.go`.** Интерфейсы справочников не трогал, они компилируются как есть.

## Открытые вопросы

1. У операций без года (справочники) нет блокировки в `Revert`. Нужен ли глобальный мьютекс справочников, или хватит транзакции БД?
2. Если сущность уже в целевом состоянии (например, откат с `force` повторно), откат всё равно пишет действие. Пропускать ли такие действия?
3. Восстановление файла не проверяет, есть ли действующий файл года с тем же хешем: дубль ловится только при импорте. Нужна ли проверка при `RestoreFile`?
4. Стеки записей строятся по `GetRecordsActionsByYear`, то есть по всему логу года. Для больших лет может понадобиться `GetRecordActionsByIDs`.
5. Какой HTTP-код у `ErrRevertConflict`? Видимо 409 со списком операций в теле (задача 02).
