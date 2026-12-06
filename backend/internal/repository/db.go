// Package repository реализация репозиториев usecases на PostgreSQL (pgx + sqlc).
//
// Запросы лежат в queries/<домен>.sql, код по ним генерирует sqlc в sqlcgen (`task backend:gen`).
// Пачки передаются одним statement'ом: массивы-параметры через unnest, если все колонки NOT NULL, иначе
// jsonb-массив строк через jsonb_populate_recordset / jsonb_to_recordset. Лог пишут триггеры БД: один лог
// на сущность в LogSet со снимком в конце LogSet, сколько бы запросов её ни меняли.
//
// Пул создаётся NewPool: он регистрирует массивы enum, без них pgx не читает record.requirements
package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
)

// conn соединение или транзакция
type conn = sqlcgen.DBTX

// DB пул соединений и Transactor. Пишущие транзакции идут по одной: внешний WithTx/WithLogSet держит
// mu от BEGIN до COMMIT/ROLLBACK. Чтение вне транзакции идёт в пул без мьютекса
type DB struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
}

func NewDB(pool *pgxpool.Pool) *DB {
	return &DB{pool: pool}
}

type txKey struct{}

// txState транзакция в ctx и текущий LogSet в ней
type txState struct {
	tx       pgx.Tx
	logSetID string // текущее app.log_set_id; пусто - вне LogSet
}

func txFrom(ctx context.Context) *txState {
	st, _ := ctx.Value(txKey{}).(*txState)
	return st
}

// conn транзакция из ctx, иначе пул
func (d *DB) conn(ctx context.Context) conn {
	if st := txFrom(ctx); st != nil {
		return st.tx
	}
	return d.pool
}

// q запросы sqlc в транзакции из ctx или в пуле
func (d *DB) q(ctx context.Context) *sqlcgen.Queries {
	return sqlcgen.New(d.conn(ctx))
}

// WithTx выполняет fn в транзакции. Внутри другой транзакции работает через savepoint и мьютекс не берёт
func (d *DB) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return d.inTx(ctx, func(ctx context.Context, _ *txState) error { return fn(ctx) })
}

// WithLogSet см. usecases.Transactor. actorID берётся из ctx (models.ActorFrom)
func (d *DB) WithLogSet(ctx context.Context, logSet *models.LogSet, fn func(ctx context.Context) error) (*models.LogSet, error) {
	stored := models.NewLogSet(logSet.ID(), models.ActorFrom(ctx), logSet.Kind(), logSet.YearID(), logSet.RevertsLogSetID())
	kind, err := logSetKinds.pg(stored.Kind())
	if err != nil {
		return nil, err
	}
	err = d.inTx(ctx, func(ctx context.Context, st *txState) error {
		if err := sqlcgen.New(st.tx).InsertLogSet(ctx, sqlcgen.InsertLogSetParams{
			ID:              stored.ID(),
			ActorID:         stored.ActorID(),
			Kind:            kind,
			YearID:          stored.YearID(),
			RevertsLogSetID: stored.RevertsLogSetID(),
		}); err != nil {
			return fmt.Errorf("insert log set: %w", mapErr(err))
		}
		prev := st.logSetID
		if err := setLogSetID(ctx, st, stored.ID().String()); err != nil {
			return err
		}
		if err := fn(ctx); err != nil {
			return err
		}
		changed, err := sqlcgen.New(st.tx).LogSetHasLogs(ctx, stored.ID())
		if err != nil {
			return fmt.Errorf("log set has logs: %w", err)
		}
		if !changed {
			return errEmptyLogSet
		}
		// закрыть логи LogSet сейчас, а не при COMMIT: следующий LogSet той же транзакции может снова
		// изменить те же сущности, и снимок этого LogSet должен быть до его правок
		if _, err := st.tx.Exec(ctx, "SET CONSTRAINTS log_close IMMEDIATE; SET CONSTRAINTS log_close DEFERRED"); err != nil {
			return fmt.Errorf("close logs: %w", err)
		}
		// внешний LogSet снова текущий; при ошибке это сделает откат savepoint'а
		return setLogSetID(ctx, st, prev)
	})
	if errors.Is(err, errEmptyLogSet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return stored, nil
}

// errEmptyLogSet откатывает LogSet, который ничего не изменил
var errEmptyLogSet = errors.New("empty log set")

func setLogSetID(ctx context.Context, st *txState, id string) error {
	if _, err := st.tx.Exec(ctx, "SELECT set_config('app.log_set_id', $1, true)", id); err != nil {
		return fmt.Errorf("set app.log_set_id: %w", err)
	}
	st.logSetID = id
	return nil
}

// inTx внешняя транзакция под мьютексом или savepoint во вложенной. fn получает ctx с новым txState
func (d *DB) inTx(ctx context.Context, fn func(ctx context.Context, st *txState) error) (err error) {
	parent := txFrom(ctx)
	var tx pgx.Tx
	if parent != nil {
		tx, err = parent.tx.Begin(ctx)
	} else {
		d.mu.Lock()
		defer d.mu.Unlock()
		tx, err = d.pool.Begin(ctx)
	}
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	st := &txState{tx: tx}
	if parent != nil {
		st.logSetID = parent.logSetID
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if err = fn(context.WithValue(ctx, txKey{}, st), st); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// fkErrors ошибки домена на нарушение внешних ключей, которые ссылаются на сущности из запроса.
// Внешних ключей, которые ставит сам сервер (актор и откат LogSet, связки записи с ней самой), здесь нет:
// их нарушение - внутренняя ошибка
var fkErrors = map[string]error{
	"log_set_year_id_fkey":                models.ErrUnknownYear,
	"record_year_id_fkey":                 models.ErrUnknownYear,
	"file_import_year_id_fkey":            models.ErrUnknownYear,
	"classroom_building_id_fkey":          models.ErrUnknownBuilding,
	"group_specialization_id_fkey":        models.ErrUnknownSpecialization,
	"group_faculty_id_fkey":               models.ErrUnknownFaculty,
	"group_department_id_fkey":            models.ErrUnknownDepartment,
	"year_teacher_year_id_fkey":           models.ErrUnknownYear,
	"year_teacher_user_id_fkey":           models.ErrUnknownUser,
	"record_discipline_id_fkey":           models.ErrUnknownDiscipline,
	"record_classroom_id_fkey":            models.ErrUnknownClassroom,
	"record_group_group_id_fkey":          models.ErrUnknownGroup,
	"record_teacher_year_teacher_id_fkey": models.ErrTeacherNotFound,
}

// mapErr переводит нарушения ограничений в ошибки домена. Уникальность: login пользователя -
// ErrDuplicateLogin, вторая живая шахматка года - ErrLiveFileExists, вторая строка человека в составе года -
// ErrAlreadyInYear, остальные уникальные ключи - ErrDuplicateName. Внешний ключ - ошибка из fkErrors (ссылка на сущность, которой нет; удалённая есть).
// Прочие ошибки возвращаются как есть
func mapErr(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23503" {
		if domainErr, ok := fkErrors[pgErr.ConstraintName]; ok {
			return fmt.Errorf("%w: %s", domainErr, pgErr.Detail)
		}
		return err
	}
	if pgErr.Code != "23505" {
		return err
	}
	switch pgErr.ConstraintName {
	case "users_login_key":
		return fmt.Errorf("%w: %s", models.ErrDuplicateLogin, pgErr.Detail)
	case "file_import_live_year":
		return fmt.Errorf("%w: %s", models.ErrLiveFileExists, pgErr.Detail)
	case "year_teacher_year_id_user_id_key":
		return fmt.Errorf("%w: %s", models.ErrAlreadyInYear, pgErr.Detail)
	}
	return fmt.Errorf("%w: %s: %s", models.ErrDuplicateName, pgErr.TableName, pgErr.Detail)
}

// ensureYearIfEmpty выборка года пуста: года нет - models.ErrUnknownYear. Пустой год - не ошибка, поэтому
// год проверяется отдельным запросом и только тогда, когда выборка ничего не вернула
func ensureYearIfEmpty[T any](ctx context.Context, d *DB, yearID uuid.UUID, rows []T) error {
	if len(rows) > 0 {
		return nil
	}
	exists, err := d.q(ctx).YearExists(ctx, yearID)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: %v", models.ErrUnknownYear, yearID)
	}
	return nil
}

// notFound переводит pgx.ErrNoRows в ошибку домена
func notFound(err error, domainErr error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domainErr
	}
	return err
}
