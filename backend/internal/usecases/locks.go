package usecases

import (
	"sync"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Locks блокировки областей истории в памяти (сервер работает одним процессом). Областей две:
// «справочники» (один мьютекс на все операции без года) и «год» (мьютекс на каждый учебный год).
// Кто берёт обе (импорт), берёт их всегда в порядке «справочники, потом год», поэтому взаимных
// блокировок нет. Блокировка берётся до транзакции и отпускается после неё.
// Один экземпляр на процесс, его получают все сервисы, которые пишут операции
type Locks struct {
	catalogs sync.Mutex

	yearsMu sync.Mutex
	years   map[int]*sync.Mutex
}

func NewLocks() *Locks {
	return &Locks{years: map[int]*sync.Mutex{}}
}

// Catalogs берёт мьютекс справочников и возвращает функцию его освобождения
func (l *Locks) Catalogs() func() {
	l.catalogs.Lock()
	return l.catalogs.Unlock
}

// Year берёт мьютекс года и возвращает функцию его освобождения
func (l *Locks) Year(yearName int) func() {
	l.yearsMu.Lock()
	mu, ok := l.years[yearName]
	if !ok {
		mu = &sync.Mutex{}
		l.years[yearName] = mu
	}
	l.yearsMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// CatalogsAndYear берёт обе области в обязательном порядке: справочники, потом год
func (l *Locks) CatalogsAndYear(yearName int) func() {
	unlockCatalogs := l.Catalogs()
	unlockYear := l.Year(yearName)
	return func() {
		unlockYear()
		unlockCatalogs()
	}
}

// Operation область операции: год, если он у неё есть, иначе справочники
func (l *Locks) Operation(op *models.Operation) func() {
	if year := op.YearName(); year != nil {
		return l.Year(*year)
	}
	return l.Catalogs()
}
