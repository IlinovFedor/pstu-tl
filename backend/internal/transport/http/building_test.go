package httptransport_test

import "testing"

func TestBuildings(t *testing.T) {
	testNamedCatalog(t, namedCatalog{path: "/buildings", entityType: "building", unknownCode: "codeUnknownBuilding"})
}
