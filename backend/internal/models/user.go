package models

import (
	"time"
	"uuid"
)

type UserRole int

const (
	UserRoleTeacher UserRole = iota
	UserRoleEditor
	UserRoleAdmin
)

func (u UserRole) IsAdminOrEditor() bool {
	return u == UserRoleAdmin || u == UserRoleEditor
}

// UserData состояние пользователя, которое попадает в лог. Хеша пароля здесь нет:
// его смена лог не пишет, а откат не возвращает старый пароль
type UserData struct {
	name                string
	role                UserRole
	associatedTeacherID *uuid.UUID
	deletedAt           *time.Time // удалённый пользователь не может войти
}

func NewUserData(name string, role UserRole, associatedTeacherID *uuid.UUID, deletedAt *time.Time) UserData {
	return UserData{name: normalizeName(name), role: role, associatedTeacherID: copyPtr(associatedTeacherID), deletedAt: copyPtr(deletedAt)}
}

func (u UserData) Name() string {
	return u.name
}

func (u UserData) Role() UserRole {
	return u.role
}

func (u *UserData) SetRole(role UserRole) {
	u.role = role
}

func (u UserData) AssociatedTeacherID() *uuid.UUID {
	return copyPtr(u.associatedTeacherID)
}

func (u *UserData) SetAssociatedTeacherID(associatedTeacherID *uuid.UUID) {
	u.associatedTeacherID = copyPtr(associatedTeacherID)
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
	passwordHash string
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

func (u *User) SetPasswordHash(passwordHash string) {
	u.passwordHash = passwordHash
}
