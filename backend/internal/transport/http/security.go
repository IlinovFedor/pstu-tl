package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// security проверка cookieAuth. Кука session обязательна по спеке, ogen отвечает 401 без неё.
//
// TODO: проверять сессию из куки и класть её пользователя в ctx (models.WithActor); сейчас подходит
// любое значение, а операции пишутся на системного пользователя
type security struct{}

func (security) HandleCookieAuth(ctx context.Context, _ api.OperationName, _ api.CookieAuth) (context.Context, error) {
	return ctx, nil
}
