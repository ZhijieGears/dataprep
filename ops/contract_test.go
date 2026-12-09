package ops

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func extensibleEnum(t *testing.T, schema string) []string {
	t.Helper()
	b, err := os.ReadFile("../contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "\n    "+schema+":\n")
	if i < 0 {
		t.Fatalf("contract has no schema %s", schema)
	}
	m := regexp.MustCompile(`x-extensible-enum: \[([^\]]*)\]`).FindStringSubmatch(s[i:])
	if m == nil {
		t.Fatalf("schema %s has no x-extensible-enum", schema)
	}
	var out []string
	for _, v := range strings.Split(m[1], ",") {
		out = append(out, strings.TrimSpace(v))
	}
	return out
}

func TestExtensibleEnumsMatchContract(t *testing.T) {
	var codes, types []string
	for _, p := range ProblemCodes {
		codes = append(codes, string(p))
	}
	for _, c := range ColumnTypes {
		types = append(types, string(c))
	}
	if want := extensibleEnum(t, "ProblemCode"); !slices.Equal(codes, want) {
		t.Errorf("ProblemCodes = %v, contract lists %v", codes, want)
	}
	if want := extensibleEnum(t, "ColumnType"); !slices.Equal(types, want) {
		t.Errorf("ColumnTypes = %v, contract lists %v", types, want)
	}
}
