package httptransport_test

import "testing"

func TestSpecializations(t *testing.T) {
	testNamedCatalog(t, namedCatalog{path: "/specializations", entityType: "specialization", unknownCode: "codeUnknownSpecialization"})
}
