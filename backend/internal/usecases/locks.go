package usecases

import (
	"sync"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Locks блокировки областей истории в памяти (сервер работает одним процессом). Областей две:
// «справочники» (один мьютекс на все операции без года) и «год» (мьютекс на каждый учебный год по его id).
// Кто берёт обе (импорт), берёт их всегда в порядке «справочники, потом год», поэтому взаимных
// блокировок нет. Блокировка берётся до транзакции и отпускается после неё.
// Один экземпляр на процесс, его получают все сервисы, которые пишут операции
type Locks struct {
	catalogs sync.Mutex

	yearsMu sync.Mutex
	years   map[uuid.UUID]*sync.Mutex
}

func NewLocks() *Locks {
	return &Locks{years: map[uuid.UUID]*sync.Mutex{}}
}

// Catalogs берёт мьютекс справочников и возвращает функцию его освобождения
func (l *Locks) Catalogs() func() {
	l.catalogs.Lock()
	return l.catalogs.Unlock
}

// Year берёт мьютекс года и возвращает функцию его освобождения
func (l *Locks) Year(yearID uuid.UUID) func() {
	l.yearsMu.Lock()
	mu, ok := l.years[yearID]
	if !ok {
		mu = &sync.Mutex{}
		l.years[yearID] = mu
	}
	l.yearsMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// CatalogsAndYear берёт обе области в обязательном порядке: справочники, потом год
func (l *Locks) CatalogsAndYear(yearID uuid.UUID) func() {
	unlockCatalogs := l.Catalogs()
	unlockYear := l.Year(yearID)
	return func() {
		unlockYear()
		unlockCatalogs()
	}
}

// Operation область операции: год, если он у неё есть, иначе справочники
func (l *Locks) Operation(op *models.Operation) func() {
	if year := op.YearID(); year != nil {
		return l.Year(*year)
	}
	return l.Catalogs()
}
