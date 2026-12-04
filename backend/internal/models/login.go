package models

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9._-]+$`)

// ValidLogin login из строчных латинских букв, цифр, точки, подчёркивания и дефиса
func ValidLogin(login string) bool {
	return loginPattern.MatchString(login)
}

// normalizeLogin login без пробелов по краям, в нижнем регистре
func normalizeLogin(login string) string {
	return strings.ToLower(strings.TrimSpace(login))
}

// icao транслитерация кириллицы как в загранпаспорте (приказ МВД № 995, ICAO Doc 9303)
var icao = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z",
	'и': "i", 'й': "i", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r",
	'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "ie", 'ы': "y", 'ь': "", 'э': "e", 'ю': "iu", 'я': "ia",
}

// transliterate строчная транслитерация: кириллица по icao, пробелы в точки, прочее вне [a-z0-9._-] отбрасывается
func transliterate(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case icao[r] != "" || r == 'ь':
			b.WriteString(icao[r])
		case unicode.IsSpace(r):
			b.WriteByte('.')
		case r < utf8.RuneSelf && ValidLogin(string(r)):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// initialsPattern инициалы одним или несколькими словами: «А.», «А.В.»
var initialsPattern = regexp.MustCompile(`^(\p{L}\.)+$`)

// LoginBase login по имени без учёта занятых: «Архипов А. В.» - «arkhipov.av». Имя не в виде
// «Фамилия И. О.» транслитерируется целиком, пробелы становятся точками. Пустой результат - «user»
func LoginBase(name string) string {
	fields := strings.Fields(name)
	var raw string
	if len(fields) >= 2 && isInitials(fields[1:]) {
		var initials strings.Builder
		for _, f := range fields[1:] {
			for _, part := range strings.Split(strings.TrimSuffix(f, "."), ".") {
				r, _ := utf8.DecodeRuneInString(part)
				initials.WriteString(transliterate(string(r)))
			}
		}
		raw = transliterate(fields[0]) + "." + initials.String()
	} else {
		raw = transliterate(strings.Join(fields, " "))
	}
	base := strings.Trim(collapseDots(raw), ".-_")
	if base == "" {
		return "user"
	}
	return base
}

func isInitials(fields []string) bool {
	for _, f := range fields {
		if !initialsPattern.MatchString(f) {
			return false
		}
	}
	return true
}

func collapseDots(s string) string {
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", ".")
	}
	return s
}

// PickLogin первый свободный login от base: base, base2, base3, ... taken сообщает, занят ли login
func PickLogin(base string, taken func(login string) bool) string {
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if login := base + strconv.Itoa(n); !taken(login) {
			return login
		}
	}
}
