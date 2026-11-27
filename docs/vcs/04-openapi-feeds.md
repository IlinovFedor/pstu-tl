# 04. OpenAPI: ленты операций и один откат

Сначала прочитайте [README](README.md), [ADR 0001](../adr/0001-unified-history-write-revert.md) и раздел «Контракт API» в [03-hardening.md](03-hardening.md): это ваше ТЗ. Меняется только `openapi/pstu-tl.yaml`.

## Сделать

1. Удалить все ручки `…/history` доменов и `GET /operations/{id}/actions`.
2. Убрать вложенное поле `operation` из схем `*Action` (его добавил коммит `720e0e2`). `operationId` остаётся.
3. `GET /operations` по контракту: параметры `domain` (enum), `id`, `year`, `fileId`, `cursor`, `limit`. В description: обязателен `domain` или `year`, иначе 400. Ответ — страница операций с `nextCursor`.
4. Схема операции в ответах: поля `Operation` плюс `actions[]` (дискриминатор `domain`, `oneOf` по схемам `*Action`) и `actionsTotal`. В ленте первые 50 действий.
5. `GET /operations/{id}` с `cursor`/`limit` для действий.
6. `POST /operations/{id}/revert`: добавить 409 «уже откачена» с телом `{revertedBy: Operation}`. Отличать от конфликта (`{operations: [...]}`) явным полем `code` или разными схемами. Delete и restore файлов отдают тот же вариант 409.
7. Импорт и восстановление файла: 409 `ErrDuplicateFileData`, если хеш занят действующим файлом года.

## Готово, когда

`npx --yes @redocly/cli@1 lint openapi/pstu-tl.yaml` даёт не больше ошибок, чем до правки (сейчас 136, все старые `security-defined` и `nullable`). Коммит без атрибуции Claude, не push-ить.
