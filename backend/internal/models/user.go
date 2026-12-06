package models

import (
	"fmt"
	"time"
	"uuid"
)

// UserRole роль пользователя: служебная (admin), диспетчер расписания или должность преподавателя.
// Преподаватель - пользователь с ролью-должностью (IsTeacher)
type UserRole int

// Нулевое значение - не роль: незаполненная роль не проходит Validate
const (
	UserRoleAdmin      UserRole = iota + 1 // служебная, через API не назначается; без кафедры и ставки
	UserRoleDispatcher                     // диспетчер расписания; кафедра есть, ставки нет
	UserRoleAssistant
	UserRoleAssociateProfessor
	UserRoleDepartmentHead
	UserRoleProfessor
	UserRoleSeniorLecturer
	UserRoleDean
	// служебный пользователь для операций без человека (data-миграции); без кафедры, ставки
	// и пароля, через API не назначается
	UserRoleSystem
)

func (r UserRole) IsValid() bool {
	return r >= UserRoleAdmin && r <= UserRoleSystem
}

// IsTeacher роль - должность преподавателя: только у таких пользователей бывают часы в записях
func (r UserRole) IsTeacher() bool {
	switch r {
	case UserRoleAssistant, UserRoleAssociateProfessor, UserRoleDepartmentHead,
		UserRoleProfessor, UserRoleSeniorLecturer, UserRoleDean:
		return true
	}
	return false
}

func (r UserRole) IsAdminOrDispatcher() bool {
	return r == UserRoleAdmin || r == UserRoleDispatcher
}

// IsService служебная роль (admin, system): такие пользователи не показываются в списке пользователей
func (r UserRole) IsService() bool {
	return r == UserRoleAdmin || r == UserRoleSystem
}

// hasNoDepartment роль без кафедры
func (r UserRole) hasNoDepartment() bool {
	return r == UserRoleAdmin || r == UserRoleSystem
}

// SystemUserID id системного пользователя: actor операций без человека. Вставляет миграция 00010_users
var SystemUserID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

type TeacherWage float32

const (
	WageQuarter TeacherWage = 0.25
	WageHalf    TeacherWage = 0.5
	WageFull    TeacherWage = 1.0
)

func (w TeacherWage) IsValid() bool {
	return w == WageQuarter || w == WageHalf || w == WageFull
}

// UserData состояние пользователя, которое попадает в лог. Хеша пароля здесь нет: смена пароля
// пишет лог без видимых изменений, а откат не возвращает старый пароль
type UserData struct {
	login        string       // уникален без учёта регистра среди всех пользователей, включая удалённых
	name         string       // ФИО; у пользователей с кафедрой уникально в паре (кафедра, имя)
	role         UserRole     //
	departmentID *uuid.UUID   // nil только у admin и system
	wage         *TeacherWage // только у преподавателей
	deletedAt    *time.Time   // удалённый пользователь не может войти и не считается живым преподавателем
}

func NewUserData(login, name string, role UserRole, departmentID *uuid.UUID, wage *TeacherWage, deletedAt *time.Time) UserData {
	return UserData{
		login:        normalizeLogin(login),
		name:         normalizeName(name),
		role:         role,
		departmentID: copyPtr(departmentID),
		wage:         copyPtr(wage),
		deletedAt:    copyPtr(deletedAt),
	}
}

// Validate проверяет сочетание полей: роль, login, непустое имя; кафедра есть у всех, кроме admin и system;
// ставка есть только у преподавателей. Ошибка - ErrBadRequest
func (u UserData) Validate() error {
	switch {
	case !u.role.IsValid():
		return fmt.Errorf("%w: unknown role %d", ErrBadRequest, u.role)
	case !ValidLogin(u.login):
		return fmt.Errorf("%w: login %q must match [a-z0-9._-]+", ErrBadRequest, u.login)
	case u.name == "":
		return fmt.Errorf("%w: empty name", ErrBadRequest)
	case u.role.hasNoDepartment() && u.departmentID != nil:
		return fmt.Errorf("%w: admin and system have no department", ErrBadRequest)
	case !u.role.hasNoDepartment() && u.departmentID == nil:
		return fmt.Errorf("%w: department is required", ErrBadRequest)
	case u.role.IsTeacher() && u.wage == nil:
		return fmt.Errorf("%w: wage is required for a teacher", ErrBadRequest)
	case !u.role.IsTeacher() && u.wage != nil:
		return fmt.Errorf("%w: only a teacher has a wage", ErrBadRequest)
	case u.wage != nil && !u.wage.IsValid():
		return fmt.Errorf("%w: unknown wage %v", ErrBadRequest, *u.wage)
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

func (u *UserData) SetRole(role UserRole) {
	u.role = role
}

// IsTeacher пользователь - преподаватель (роль-должность), удалённый тоже
func (u UserData) IsTeacher() bool {
	return u.role.IsTeacher()
}

func (u UserData) DepartmentID() *uuid.UUID {
	return copyPtr(u.departmentID)
}

func (u *UserData) SetDepartmentID(departmentID *uuid.UUID) {
	u.departmentID = copyPtr(departmentID)
}

func (u UserData) Wage() *TeacherWage {
	return copyPtr(u.wage)
}

func (u *UserData) SetWage(wage *TeacherWage) {
	u.wage = copyPtr(wage)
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
