package httptransport_test

import "testing"

func TestDepartments(t *testing.T) {
	testNamedCatalog(t, namedCatalog{path: "/departments", entityType: "department", unknownCode: "codeUnknownDepartment"})
}
