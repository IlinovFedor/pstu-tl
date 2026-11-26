# 04. OpenAPI

Сначала прочитайте [README.md](README.md). Начинать после 00: схемы повторяют модели из `backend/internal/models`.

## Владеет

`openapi/pstu-tl.yaml`.

## Что сделать

- **`POST /years/{yearName}/import`:** вместо `type`, `term`, `isExtra` поля `mode` (`replace` / `increment`) и `zeroForms` (`fullTime` / `partTime` / `postgraduate`). Описать три вида шапки РНК (таблица в README) вместо трёх «схем» из текущего описания. Убрать «Records перезаписываются…». Ошибки: 400 с ячейками разбора и неверными параметрами, 404 года, 409 дубль.
- **Удаление, восстановление, откат файла:** 409, если файл не последний / не последний удалённый.
- **`RecordType`:** 14 значений по колонкам РНК, старые удалить.
- **`WorkType`** (новый enum), **`Plan`** (студенты бюджет/контракт, часы по видам, ставки, почасовые часы, рубли).
- **`RecordBase` / `RecordResponse`:** поля `RecordData`; убрать `importFileId`, `importFile`, `type`, `goalHours`, `currentHours`, `teachersHours`, `isError`.
- **CRUD записей:** `POST /years/{yearName}/records`, `PUT` и `DELETE /records/{recordId}`, восстановление, история, откат.
- **`Distribution`:** `GET` / `PUT /records/{recordId}/distribution`, история, откат. `/records/batch` перевести на пары «запись + вид», одна операция на запрос.
- **`Operation`** и новые `RecordAction` / `DistributionAction` вместо текущего `RecordAction`.
- **Группы:** схемы студентов и аспирантов, `GroupType` с `б бз бзу с сз сзу м мз` и аспирантами. Кафедры: CRUD как у факультетов.
- `FileImportType` удалить, `FileImportBase` дополнить `mode` и `zeroForms`.
- Ответы, которые сейчас собирают `importFiles` для записей (`/records/batch`, `/years/{yearName}/disciplines`, …), поправить: у записи больше нет одного файла.

`autofill`, `autoremove`, `diff`, экспорт, отчёты и калькуляции не трогать, кроме ссылок на удалённые схемы.

## Готово, когда

Файл валиден (линтер, если используется; в `.gitignore` есть `openapi/report.html`), ссылок на удалённые схемы нет, отчёт приложен.
