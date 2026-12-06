package models

import (
	"fmt"
	"time"
	"uuid"
)

// UserRole вид учётки. Не меняется после создания: admin заводится при развёртывании, system - миграцией,
// через API создаются только user. Должность, ставка и диспетчерство - у строки состава года (YearTeacher)
type UserRole int

// Нулевое значение - не роль: незаполненная роль не проходит Validate
const (
	UserRoleSystem UserRole = iota + 1 // служебный пользователь операций без человека (data-миграции), без пароля
	UserRoleAdmin                      // служебная учётка разработчика
	UserRoleUser                       // человек: преподаватель или диспетчер, смотря по составу года
)

func (r UserRole) IsValid() bool {
	return r >= UserRoleSystem && r <= UserRoleUser
}

// IsService служебная роль (admin, system): такие пользователи не показываются в списке пользователей
func (r UserRole) IsService() bool {
	return r == UserRoleAdmin || r == UserRoleSystem
}

// SystemUserID id системного пользователя: actor операций без человека. Вставляет миграция 00010_users
var SystemUserID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// UserData состояние пользователя, которое попадает в лог. Хеша пароля здесь нет: смена пароля
// пишет лог без видимых изменений, а откат не возвращает старый пароль
type UserData struct {
	login     string     // уникален без учёта регистра среди всех пользователей, включая удалённых
	name      string     // ФИО; уникально без учёта регистра среди всех пользователей, включая удалённых
	role      UserRole   // не меняется после создания
	deletedAt *time.Time // удалённый пользователь не может войти; его строки состава года остаются
}

func NewUserData(login, name string, role UserRole, deletedAt *time.Time) UserData {
	return UserData{
		login:     normalizeLogin(login),
		name:      normalizeName(name),
		role:      role,
		deletedAt: copyPtr(deletedAt),
	}
}

// Validate проверяет роль, login и непустое имя. Ошибка - ErrBadRequest
func (u UserData) Validate() error {
	switch {
	case !u.role.IsValid():
		return fmt.Errorf("%w: unknown role %d", ErrBadRequest, u.role)
	case !ValidLogin(u.login):
		return fmt.Errorf("%w: login %q must match [a-z0-9._-]+", ErrBadRequest, u.login)
	case u.name == "":
		return fmt.Errorf("%w: empty name", ErrBadRequest)
	}
	return nil
}

func (u UserData) Login() string {
	return u.login
}

func (u *UserData) SetLogin(login string) {
	u.login = normalizeLogin(login)
}

func (u UserData) Name() string {
	return u.name
}

func (u *UserData) SetName(name string) {
	u.name = normalizeName(name)
}

func (u UserData) Role() UserRole {
	return u.role
}

func (u UserData) DeletedAt() *time.Time {
	return copyPtr(u.deletedAt)
}

func (u *UserData) SetDeletedAt(deletedAt *time.Time) {
	u.deletedAt = copyPtr(deletedAt)
}

type User struct {
	id uuid.UUID
	UserData
	passwordHash string // пусто - пароля нет, войти нельзя
}

func NewUser(id uuid.UUID, data UserData, passwordHash string) *User {
	return &User{id: id, UserData: data, passwordHash: passwordHash}
}

func (u User) ID() uuid.UUID {
	return u.id
}

func (u User) Data() UserData {
	return u.UserData
}

func (u *User) SetData(data UserData) {
	u.UserData = data
}

func (u User) PasswordHash() string {
	return u.passwordHash
}

func (u User) HasPassword() bool {
	return u.passwordHash != ""
}

func (u *User) SetPasswordHash(passwordHash string) {
	u.passwordHash = passwordHash
}
