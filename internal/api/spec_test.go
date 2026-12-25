package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Huma leaves the fields of an embedded unexported type out of the schema, while encoding/json still
// sends them: the published contract would then be wrong. Embedded types must be exported.
func TestEmbeddedTypesAreExported(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, f := range st.Fields.List {
				if id, ok := f.Type.(*ast.Ident); ok && len(f.Names) == 0 && unicode.IsLower(rune(id.Name[0])) {
					t.Errorf("%s: embedded type %s is not exported", fset.Position(f.Pos()), id.Name)
				}
			}
			return true
		})
	}
}
