# 06. OpenAPI: uuid года

Сначала прочитайте [README](README.md) и раздел «Зачем» и «Контракт API» в [05-year-id.md](05-year-id.md): это ваше ТЗ. Меняется только `openapi/pstu-tl.yaml`.

## Сделать

1. Схема года: `id` (uuid) и `name` (номер года, int, вместо прежнего ключа-номера). Пути и параметры ручек года — `{yearId}`.
2. Все `yearName` в схемах, параметрах, путях и query → `yearId` (uuid). Описания поправить по смыслу.
3. `GET /operations`: параметр `year` — uuid года. В description: изменения самого года — операции этого года, поэтому они попадают в ленту года; `?domain=years&id=<yearId>` — только изменения года. Убрать любые упоминания особых правил для годов, если они есть.
4. 409 при создании или правке года с занятым номером (новый код `codeDuplicateYear` в `ErrorCode`).

## Готово, когда

`grep -n yearName openapi/pstu-tl.yaml` пуст. `npx --yes @redocly/cli@1 lint openapi/pstu-tl.yaml` даёт не больше ошибок, чем до правки (сейчас 125, все старые `security-defined`, `nullable` и `struct`), новых видов нет. Коммит без атрибуции Claude, не push-ить.
