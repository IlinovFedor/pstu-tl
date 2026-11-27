# 00. Ядро Write/Revert: записи, распределение, файлы импорта

Сначала прочитайте [README](README.md) и [ADR 0001](../adr/0001-unified-history-write-revert.md).

## Сейчас

- `models/action_stack.go`: `ActionStack[S]`, это готовое ядро, не переписывать без нужды.
- Логика отката продублирована в `RecordService.RevertOperation`, `DistributionService.RevertOperation`, `FileImportService.DeleteFile/RestoreFile/RevertAction/applyReverts`. Правила разные: `RevertOperation` падает, если действие не на вершине, а `DeleteFile` молча затирает поздние правки.
- `ensureUniqueKeys` (`usecases/record_keys.go`) вызывается вручную в нескольких местах.
- `FileImportAction` живёт отдельно от `Operation`.

## Сделать

1. **Модели.** `Operation` по контракту README (`yearName *int`, `actorName` в операции). `ErrRevertConflict` и `RevertConflict` в `models/errors.go`. У `FileImportAction` появляется `operationID`, `actorName` уходит. Состояние файла (`deletedAt`) меняется действием в той же операции, что и записи.
2. **Ядро отката** в `usecases`: общий механизм, который по `operationID` собирает действия всех зарегистрированных доменов, строит стеки, проверяет вершины, собирает конфликт и пишет откатные действия под новой операцией (`kind` Revert, `revertsOperationID`). Домены подключаются через небольшой интерфейс-адаптер (форму выберите сами; зарегистрировать его потом должны справочники в задаче 01 без правок ядра). Подключить записи, распределение, файлы импорта.
3. **Write-точка записей**: одна функция, через которую идут все изменения записей (CreateRecord, правка, импорт, откат). Она проверяет уникальность ключей изменённых записей и вызывает `ApplyRecordActions`. Убрать ручные вызовы `ensureUniqueKeys` из вызывающих.
4. **Сервисы.** `RecordService.RevertOperation`, `DistributionService.RevertOperation`, `FileImportService.RevertAction` заменить одним `Revert(ctx, operationID, force)` (отдельный сервис, например `HistoryService`). `DeleteFile` = Revert операции импорта с `force` (по ADR клиент предупреждает заранее, сервер не блокирует). `RestoreFile` = Revert последней операции удаления (без `force`: конфликт, если записи файла меняли после удаления; `force` пробросьте параметром). Ограничение «удалять только последний файл года» убрать: его заменяют конфликты и предупреждение.
5. **Тесты.** Перенести существующие тесты отката на новый вход и добавить сценарий из ADR целиком: импорт F1 → распределение → правка записи → удаление F1 (конфликт без force, успех с force, распределение не тронуто) → импорт F2 полной РНК (запись восстановлена по ключу с тем же id) → восстановление F1 даёт конфликт. Отдельно: откат возвращает ключ, занятый другой записью → `ErrDuplicateRecordKey`; redo через откат отката.

## Владение

`backend/internal/models/`, `backend/internal/usecases/` (кроме сервисов справочников: faculty, department, specialization, discipline, group, teacher, year, file_export, file_report), их тесты и фейки. Справочники не переводить, это задача 01. Если общий интерфейс в `interfaces.go` мешает справочникам компилироваться, сделайте минимальную правку и опишите её в отчёте.

## Готово, когда

- `go build/vet/test` зелёные.
- В `usecases` нет второй копии логики отката.
- В отчёте описан адаптер домена: какие методы, как его подключить, с примером на записях. По этому описанию задача 01 подключает справочники.
