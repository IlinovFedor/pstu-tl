package models

import (
	"context"
	"uuid"
)

type actorKey struct{}

// WithActor кладёт в ctx id пользователя, от имени которого идут операции
func WithActor(ctx context.Context, actorID uuid.UUID) context.Context {
	return context.WithValue(ctx, actorKey{}, actorID)
}

// ActorFrom id пользователя из ctx. Без него операция записывается на системного пользователя.
//
// TODO: это говно надо править. Фолбэк на SystemUserID оставлен, пока нет авторизации: после неё
// запрос без пользователя в ctx должен быть ошибкой, а не тихо писаться на system
func ActorFrom(ctx context.Context) uuid.UUID {
	if id, ok := ctx.Value(actorKey{}).(uuid.UUID); ok {
		return id
	}
	return SystemUserID
}
