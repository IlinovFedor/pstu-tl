package models

import "testing"

func TestLoginBase(t *testing.T) {
	for name, want := range map[string]string{
		"Архипов А. В.":         "arkhipov.av",
		"Архипов А.В.":          "arkhipov.av",
		"  архипов  а. ":        "arkhipov.a",
		"Салтыков-Щедрин М. Е.": "saltykov-shchedrin.me",
		"Цой Ю. Ё.":             "tsoi.iue",
		"Подъячев Х. Ь.":        "podieiachev.kh",
		"Диспетчер ЭТФ":         "dispetcher.etf",
		"Иван Иванович Иванов":  "ivan.ivanovich.ivanov",
		"O'Brien J.":            "obrien.j",
		"!!!":                   "user",
		"Admin 2":               "admin.2",
	} {
		if got := LoginBase(name); got != want {
			t.Errorf("LoginBase(%q) = %q, want %q", name, got, want)
		}
		if !ValidLogin(LoginBase(name)) {
			t.Errorf("LoginBase(%q) is not a valid login", name)
		}
	}
}

func TestPickLogin(t *testing.T) {
	taken := map[string]bool{"a": true, "a2": true, "a4": true}
	if got := PickLogin("a", func(l string) bool { return taken[l] }); got != "a3" {
		t.Fatalf("got %q", got)
	}
	if got := PickLogin("b", func(l string) bool { return taken[l] }); got != "b" {
		t.Fatalf("got %q", got)
	}
}
