package httptransport

import (
	"mime"
	"testing"
)

func TestAttachmentDisposition(t *testing.T) {
	for name, want := range map[string]string{
		"chess.xlsm":         "attachment; filename*=UTF-8''chess.xlsm",
		"Шахматка 2024.xlsm": "attachment; filename*=UTF-8''%D0%A8%D0%B0%D1%85%D0%BC%D0%B0%D1%82%D0%BA%D0%B0%202024.xlsm",
		`a"b';c,d%e*f.xlsm`:  "attachment; filename*=UTF-8''a%22b%27%3Bc%2Cd%25e%2Af.xlsm",
	} {
		got := attachmentDisposition(name)
		if got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
		if _, params, err := mime.ParseMediaType(got); err != nil || params["filename"] != name {
			t.Errorf("%q: parsed %v, %v", name, params, err)
		}
	}
}
