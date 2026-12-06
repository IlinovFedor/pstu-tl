package usecases

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// PasswordHasher хеширует пароли; реализацию передаёт вызывающий
type PasswordHasher interface {
	Hash(password string) (string, error)
}

// IssuedPassword временный пароль, выданный пользователю. Пароль в открытом виде есть только здесь
type IssuedPassword struct {
	User     models.User
	Password string
}

// UserService пользователи, в том числе преподаватели. Каждый вызов, который пишет данные, -
// один LogSet без года; смена паролей - LogSet password_change без видимых изменений.
// Роли admin и system через сервис не назначаются. Системного пользователя (models.SystemUserID) сервис
// не меняет никак - models.ErrBadRequest, см. checkNotSystem. Несуществующая кафедра - models.ErrUnknownDepartment;
// удалённая кафедра подходит
type UserService struct {
	transactor     Transactor
	repo           UserRepository
	departmentRepo DepartmentRepository
	recordsRepo    RecordsRepository
	hasher         PasswordHasher
}

func NewUserService(transactor Transactor, repo UserRepository, departmentRepo DepartmentRepository, recordsRepo RecordsRepository, hasher PasswordHasher) *UserService {
	return &UserService{transactor: transactor, repo: repo, departmentRepo: departmentRepo, recordsRepo: recordsRepo, hasher: hasher}
}

// GetUsers пользователи по фильтру; служебные (admin, system) только с filter.WithService
func (s *UserService) GetUsers(ctx context.Context, filter UserFilter) ([]models.User, error) {
	users, err := s.repo.GetUsers(ctx, filter)
	if err != nil || filter.WithService {
		return users, err
	}
	return slices.DeleteFunc(users, func(u models.User) bool { return u.Role().IsService() }), nil
}

func (s *UserService) GetUser(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return s.repo.GetUser(ctx, id)
}

// GetTeacher пользователь id, если он преподаватель (удалённый тоже). Нет такого пользователя или он
// не преподаватель - models.ErrTeacherNotFound
func (s *UserService) GetTeacher(ctx context.Context, id uuid.UUID) (*models.User, error) {
	user, err := s.repo.GetUser(ctx, id)
	if errors.Is(err, models.ErrUnknownUser) {
		return nil, fmt.Errorf("%w: %v", models.ErrTeacherNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	if !user.Role().IsTeacher() {
		return nil, fmt.Errorf("%w: %v", models.ErrTeacherNotFound, id)
	}
	return user, nil
}

// GetHistory история пользователя; смена пароля видна как LogSet password_change без изменений
func (s *UserService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.UserData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownUser)
}

// CreateUser создаёт пользователя. Пустой login генерируется из имени (models.LoginBase, первый свободный);
// пустой password - пользователь без пароля. deletedAt данных игнорируется
func (s *UserService) CreateUser(ctx context.Context, data models.UserData, password string) (*models.User, error) {
	if data.Role() == models.UserRoleAdmin || data.Role() == models.UserRoleSystem {
		return nil, fmt.Errorf("%w: admin and system roles are not assignable", models.ErrBadRequest)
	}
	data.SetDeletedAt(nil)
	generate := data.Login() == ""
	if generate {
		data.SetLogin(models.LoginBase(data.Name())) // для Validate; свободный login выбирается в транзакции
	}
	if err := s.validate(ctx, data); err != nil {
		return nil, err
	}
	hash, err := s.hash(password)
	if err != nil {
		return nil, err
	}
	user := models.NewUser(uuid.NewV7(), data, hash)
	_, err = inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if generate {
			logins, err := pickLogins(ctx, s.repo, []string{data.Name()})
			if err != nil {
				return err
			}
			data.SetLogin(logins[0])
			user.SetData(data)
		}
		return s.repo.InsertUser(ctx, user)
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateUser заменяет данные пользователя целиком; удалённый остаётся удалённым. Назначить роль admin или system нельзя,
// сохранить её у такого пользователя можно. Если пользователь перестаёт быть преподавателем, а у него есть часы в записях
// (включая удалённые) - models.ErrTeacherHasHours
func (s *UserService) UpdateUser(ctx context.Context, id uuid.UUID, data models.UserData) (*models.User, error) {
	if err := checkNotSystem(id); err != nil {
		return nil, err
	}
	if err := s.validate(ctx, data); err != nil {
		return nil, err
	}
	next, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownUser,
		func(cur models.UserData) (models.UserData, error) {
			if (data.Role() == models.UserRoleAdmin || data.Role() == models.UserRoleSystem) && cur.Role() != data.Role() {
				return cur, fmt.Errorf("%w: admin and system roles are not assignable", models.ErrBadRequest)
			}
			if cur.IsTeacher() && !data.IsTeacher() {
				withHours, err := s.recordsRepo.GetUsersWithHours(ctx, []uuid.UUID{id})
				if err != nil {
					return cur, err
				}
				if len(withHours) > 0 {
					return cur, fmt.Errorf("%w: %v", models.ErrTeacherHasHours, id)
				}
			}
			data.SetDeletedAt(cur.DeletedAt())
			return data, nil
		})
	if err != nil {
		return nil, err
	}
	user, err := s.repo.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	user.SetData(next)
	return user, nil
}

// DeleteUser мягко удаляет пользователя: он не может войти, а преподаватель не считается живым.
// Часы преподавателя остаются в записях
func (s *UserService) DeleteUser(ctx context.Context, id uuid.UUID) error {
	if err := checkNotSystem(id); err != nil {
		return err
	}
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownUser)
	return err
}

func (s *UserService) RestoreUser(ctx context.Context, id uuid.UUID) (*models.User, error) {
	if err := checkNotSystem(id); err != nil {
		return nil, err
	}
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownUser)
	if err != nil {
		return nil, err
	}
	user, err := s.repo.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	user.SetData(data)
	return user, nil
}

// ChangePassword ставит пароль пользователю в LogSet password_change без видимых изменений (хеша в логе нет).
// Пустой пароль - models.ErrBadRequest
func (s *UserService) ChangePassword(ctx context.Context, id uuid.UUID, password string) (*models.User, error) {
	if err := checkNotSystem(id); err != nil {
		return nil, err
	}
	if password == "" {
		return nil, fmt.Errorf("%w: empty password", models.ErrBadRequest)
	}
	user, err := s.repo.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	hash, err := s.hash(password)
	if err != nil {
		return nil, err
	}
	if err := s.setPasswordHashes(ctx, map[uuid.UUID]string{id: hash}); err != nil {
		return nil, err
	}
	user.SetPasswordHash(hash)
	return user, nil
}

// ResetPasswords выдаёт временные пароли пользователям ids (повторы не важны) и возвращает их в порядке ids.
// Прежние пароли перестают действовать; пишется LogSet password_change без видимых изменений.
// Пустой список, удалённый пользователь, admin или системный - models.ErrBadRequest, несуществующий - models.ErrUnknownUser;
// тогда пароли не меняются ни у кого
func (s *UserService) ResetPasswords(ctx context.Context, ids []uuid.UUID) ([]IssuedPassword, error) {
	var unique []uuid.UUID
	for _, id := range ids {
		if err := checkNotSystem(id); err != nil {
			return nil, err
		}
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil, fmt.Errorf("%w: no users", models.ErrBadRequest)
	}
	users, err := s.repo.GetUsersByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]models.User, len(users))
	for _, u := range users {
		byID[u.ID()] = u
	}
	res := make([]IssuedPassword, 0, len(unique))
	hashes := make(map[uuid.UUID]string, len(unique))
	for _, id := range unique {
		user, ok := byID[id]
		switch {
		case !ok:
			return nil, fmt.Errorf("%w: %v", models.ErrUnknownUser, id)
		case user.DeletedAt() != nil:
			return nil, fmt.Errorf("%w: user %v is deleted", models.ErrBadRequest, id)
		case user.Role() == models.UserRoleAdmin || user.Role() == models.UserRoleSystem:
			return nil, fmt.Errorf("%w: admin and system passwords are not reset here", models.ErrBadRequest)
		}
		password := temporaryPassword()
		hash, err := s.hash(password)
		if err != nil {
			return nil, err
		}
		user.SetPasswordHash(hash)
		hashes[id] = hash
		res = append(res, IssuedPassword{User: user, Password: password})
	}
	if err := s.setPasswordHashes(ctx, hashes); err != nil {
		return nil, err
	}
	return res, nil
}

// checkNotSystem системного пользователя не меняют: он вставлен миграцией до триггеров лога, лога создания
// у него нет, и первая правка выглядела бы в истории и при откате как создание
func checkNotSystem(id uuid.UUID) error {
	if id == models.SystemUserID {
		return fmt.Errorf("%w: system user is read-only", models.ErrBadRequest)
	}
	return nil
}

// setPasswordHashes пишет хеши одним LogSet password_change. Хеши считаются до него: хеширование долгое,
// а LogSet держит мьютекс записи
func (s *UserService) setPasswordHashes(ctx context.Context, hashes map[uuid.UUID]string) error {
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindPasswordChange, nil, func(ctx context.Context) error {
		return s.repo.SetPasswordHashes(ctx, hashes)
	})
	return err
}

// validate данные пользователя и существование кафедры
func (s *UserService) validate(ctx context.Context, data models.UserData) error {
	if err := data.Validate(); err != nil {
		return err
	}
	if dep := data.DepartmentID(); dep != nil {
		if _, err := s.departmentRepo.GetDepartment(ctx, *dep); err != nil {
			return err
		}
	}
	return nil
}

// hash пустой пароль - пустой хеш (пароля нет)
func (s *UserService) hash(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	return s.hasher.Hash(password)
}

// temporaryPassword 12 символов base32 (60 бит) из crypto/rand
func temporaryPassword() string {
	return rand.Text()[:12]
}

// pickLogins свободные login для новых пользователей с именами names, в их порядке. Одинаковые базы в пачке
// получают разные login. Вызывать в транзакции вставки: гонку с параллельной вставкой ловит уникальный индекс
// (models.ErrDuplicateLogin)
func pickLogins(ctx context.Context, repo UserRepository, names []string) ([]string, error) {
	taken := map[string]bool{}
	loaded := map[string]bool{}
	res := make([]string, 0, len(names))
	for _, name := range names {
		base := models.LoginBase(name)
		if !loaded[base] {
			logins, err := repo.GetTakenLogins(ctx, base)
			if err != nil {
				return nil, err
			}
			for _, l := range logins {
				taken[l] = true
			}
			loaded[base] = true
		}
		login := models.PickLogin(base, func(l string) bool { return taken[l] })
		taken[login] = true
		res = append(res, login)
	}
	return res, nil
}
