package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// enumArrayTypes массивы enum в колонках (record.requirements, file_import.zero_forms). Без регистрации pgx
// не знает их OID: не кодирует в COPY и параметрах и не читает в Scan. Типы элементов LoadTypes подтягивает сам
var enumArrayTypes = []string{"_classroom_requirement", "_study_form"}

// RegisterTypes регистрирует в соединении массивы enum. Ставится в pgxpool.Config.AfterConnect: без неё
// записи и файлы импорта не читаются и не пишутся
func RegisterTypes(ctx context.Context, c *pgx.Conn) error {
	types, err := c.LoadTypes(ctx, enumArrayTypes)
	if err != nil {
		return fmt.Errorf("load enum array types: %w", err)
	}
	c.TypeMap().RegisterTypes(types)
	return nil
}
