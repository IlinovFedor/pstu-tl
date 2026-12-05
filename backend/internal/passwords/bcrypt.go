// Package passwords хеширование паролей пользователей
package passwords

import "golang.org/x/crypto/bcrypt"

// Bcrypt usecases.PasswordHasher на bcrypt
type Bcrypt struct{}

func (Bcrypt) Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
