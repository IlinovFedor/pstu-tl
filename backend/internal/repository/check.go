package repository

import "github.com/IlinovFedor/pstu-tl/internal/usecases"

// проверки реализации интерфейсов usecases
var (
	_ usecases.Transactor        = (*DB)(nil)
	_ usecases.LogSetRepository  = (*LogSetRepository)(nil)
	_ usecases.FacultyRepository = (*FacultyRepository)(nil)
)
