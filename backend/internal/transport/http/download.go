package httptransport

import (
	"fmt"
	"strings"
)

// attachmentDisposition заголовок Content-Disposition для скачивания файла под именем name: attachment
// и filename* в UTF-8 без языка (RFC 6266). Имя кодируется по RFC 8187: байты UTF-8 вне attr-char идут
// как %XX, поэтому кириллица, пробелы и кавычки сохраняются
func attachmentDisposition(name string) string {
	var b strings.Builder
	b.WriteString("attachment; filename*=UTF-8''")
	for i := range len(name) {
		c := name[i]
		if isAttrChar(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// isAttrChar символ, который в ext-value RFC 8187 пишется как есть
func isAttrChar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	return strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}
