package checkdocs

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	undocumented := make(map[string][]string)

	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.Contains(path, "_test.go") ||
			strings.Contains(path, "proto/") || strings.Contains(path, "github.com/") {
			return nil
		}

		fset := token.NewFileSet()
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			return err
		}

		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if ast.IsExported(s.Name.Name) {
							if !hasDoc(d.Doc) {
								undocumented[path] = append(undocumented[path], fmt.Sprintf("type %s", s.Name.Name))
							}
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if ast.IsExported(name.Name) {
								// Check for const/var documentation
								if !hasDoc(d.Doc) {
									undocumented[path] = append(undocumented[path], fmt.Sprintf("%s %s", getKind(d.Tok), name.Name))
								}
							}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Recv == nil { // Only exported package-level functions
					if d.Doc == nil || len(d.Doc.List) == 0 {
						undocumented[path] = append(undocumented[path], fmt.Sprintf("func %s", d.Name.Name))
					}
				}
			}
		}

		return nil
	})

	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	total := 0
	for file, items := range undocumented {
		fmt.Printf("=== %s ===\n", file)
		for _, item := range items {
			fmt.Printf("  %s\n", item)
			total++
		}
		fmt.Println()
	}

	fmt.Printf("Total undocumented exports: %d\n", total)
}

func hasDoc(cg *ast.CommentGroup) bool {
	return cg != nil && len(cg.List) > 0
}

func getKind(tok token.Token) string {
	switch tok {
	case token.CONST:
		return "const"
	case token.VAR:
		return "var"
	default:
		return "unknown"
	}
}
