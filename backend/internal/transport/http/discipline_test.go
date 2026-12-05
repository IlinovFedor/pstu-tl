package httptransport_test

import "testing"

func TestDisciplines(t *testing.T) {
	testNamedCatalog(t, namedCatalog{path: "/disciplines", entityType: "discipline", unknownCode: "codeUnknownDiscipline"})
}
