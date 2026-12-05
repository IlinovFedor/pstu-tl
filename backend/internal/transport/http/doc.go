// Package httptransport HTTP API по openapi/ поверх usecases.
//
// Роутер, разбор и проверку запросов по схеме генерирует ogen в пакет api (`task backend:gen`). Handler
// реализует api.Handler: вызывает сервисы usecases и собирает ответы спеки. Сборка ответа - задача этого
// пакета: имена связанных сущностей (EntityRef) он берёт из сервисов справочников через refs, а доменные
// правила (курс группы, мягкие ошибки записи) - из models.
//
// Ошибки хендлеры возвращают как есть, errorHandler переводит их в статус и тело Error. Ручки без
// usecase отвечает api.UnimplementedHandler: 501 codeNotImplemented
package httptransport
