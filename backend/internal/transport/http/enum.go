package httptransport

import (
	"errors"
	"fmt"
)

// errUnexpectedEnum значения enum нет в соответствии API и models. Значения запроса ogen уже сверил
// со схемой, так что это рассинхрон соответствия со спекой или models - внутренняя ошибка (500)
var errUnexpectedEnum = errors.New("unexpected enum value")

func unexpectedEnum(v any) error {
	return fmt.Errorf("%w: %T %v", errUnexpectedEnum, v, v)
}

// enumMap взаимно однозначное соответствие значений enum API и models
type enumMap[A, M comparable] struct {
	toModel map[A]M
	toAPI   map[M]A
}

// newEnumMap соответствие по m; два значения API на одно значение models - паника при старте
func newEnumMap[A, M comparable](m map[A]M) enumMap[A, M] {
	e := enumMap[A, M]{toModel: m, toAPI: make(map[M]A, len(m))}
	for a, v := range m {
		if _, dup := e.toAPI[v]; dup {
			panic(fmt.Sprintf("enum %T: value %v mapped twice", v, v))
		}
		e.toAPI[v] = a
	}
	return e
}

func (e enumMap[A, M]) model(a A) (M, error) {
	if v, ok := e.toModel[a]; ok {
		return v, nil
	}
	var zero M
	return zero, unexpectedEnum(a)
}

func (e enumMap[A, M]) api(m M) (A, error) {
	if v, ok := e.toAPI[m]; ok {
		return v, nil
	}
	var zero A
	return zero, unexpectedEnum(m)
}
