package models

import (
	"strings"
	"time"
)

// namedData общее состояние справочников с именем: факультет, кафедра, дисциплина, специальность, корпус, аудитория.
// Встраивается в их Data, чтобы у каждого домена был свой тип лога
type namedData struct {
	name      string
	deletedAt *time.Time
}

func newNamedData(name string, deletedAt *time.Time) namedData {
	return namedData{name: normalizeName(name), deletedAt: copyPtr(deletedAt)}
}

// normalizeName имена справочников хранятся в нижнем регистре без пробелов по краям
func normalizeName(name string) string {
	return strings.TrimSpace(strings.ToLower(name))
}

func (d namedData) Name() string {
	return d.name
}

func (d *namedData) SetName(name string) {
	d.name = normalizeName(name)
}

func (d namedData) DeletedAt() *time.Time {
	return copyPtr(d.deletedAt)
}

func (d *namedData) SetDeletedAt(deletedAt *time.Time) {
	d.deletedAt = copyPtr(deletedAt)
}
