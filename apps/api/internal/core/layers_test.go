package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// 阻止业务层直接操作存储或接收 Gin 请求，上下文和事务可沿调用链传递。
func TestDomainLayers(t *testing.T) {
	for _, module := range []string{"team", "library", "comments", "demo", "core", "search", "share", "transfer", "storage", "assist", "aiadmin", "aimarkdown", "aiprovider", "airedact", "connector"} {
		files, err := filepath.Glob(filepath.Join("..", module, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s 未找到业务代码", module)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			name := filepath.Base(path)
			handler := strings.HasSuffix(name, "handler.go") || (module == "core" && name == "core.go")
			storage := strings.HasSuffix(name, "repository.go") || name == "schema.go" || name == "migrate.go" || (module == "demo" && name == "store.go")
			positions := token.NewFileSet()
			file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, pkg := range file.Imports {
				if !handler && (pkg.Path.Value == `"net/http"` || pkg.Path.Value == `"github.com/gin-gonic/gin"`) {
					t.Errorf("%s 业务层和仓储层不应依赖 HTTP", path)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CallExpr:
					sel, ok := node.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					switch sel.Sel.Name {
					case "AutoMigrate":
						t.Errorf("%s 请使用显式迁移，禁止自动更改已有表", positions.Position(node.Pos()))
					case "ExecContext", "QueryContext", "QueryRowContext", "PrepareContext", "QueryRow", "Prepare", "BeginTx":
						t.Errorf("%s 数据访问应通过 GORM", positions.Position(node.Pos()))
					case "Query":
						if len(node.Args) > 0 {
							t.Errorf("%s 使用 GORM 查询并绑定上下文", positions.Position(node.Pos()))
						}
					case "Exec", "Raw":
						if !storage || !withContext(sel.X) {
							t.Errorf("%s 原始 SQL 仅允许在仓储或迁移中显式绑定上下文后执行", positions.Position(node.Pos()))
						}
					case "Table", "Model", "Find", "Take", "Create", "Update", "Updates", "Delete", "First", "Save", "Where", "Joins", "Pluck":
						if !storage {
							t.Errorf("%s GORM 读写须放在仓储或迁移文件", positions.Position(node.Pos()))
						}
					}
				case *ast.TypeSpec:
					if name != "contract.go" && name != "dto.go" {
						return true
					}
					st, ok := node.Type.(*ast.StructType)
					if !ok || node.Name.Name == "listQuery" {
						return true
					}
					for _, field := range st.Fields.List {
						if len(field.Names) > 0 && (field.Tag == nil || !strings.Contains(field.Tag.Value, `json:"`)) {
							t.Errorf("%s 接口字段缺少显式 JSON 名称", positions.Position(field.Pos()))
						}
					}
				}
				return true
			})
		}
	}
}

func withContext(expr ast.Expr) bool {
	for {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return false
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if selector.Sel.Name == "WithContext" {
			return len(call.Args) == 1
		}
		expr = selector.X
	}
}
