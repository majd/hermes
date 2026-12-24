package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const maximumTestCodePercent = 5

type testPolicyMetrics struct {
	businessLines int
	testLines     int
	missing       []string
}

func TestRepositoryTestPolicy(t *testing.T) {
	metrics, err := collectTestPolicy(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics.missing) != 0 {
		sort.Strings(metrics.missing)
		t.Fatalf("business logic without unit tests:\n%s", strings.Join(metrics.missing, "\n"))
	}
	if metrics.testLines*100 > metrics.businessLines*maximumTestCodePercent {
		t.Fatalf("test code is %d lines; limit is %d%% of %d business lines", metrics.testLines, maximumTestCodePercent, metrics.businessLines)
	}
	t.Logf("test code: %d; business code: %d", metrics.testLines, metrics.businessLines)
}

func collectTestPolicy(root string) (testPolicyMetrics, error) {
	var metrics testPolicyMetrics
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		lines, logic, err := inspectPolicyFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			metrics.testLines += lines
			if !hasUnitTest(path) {
				metrics.missing = append(metrics.missing, path+" (no executable test)")
			}
		} else if logic {
			metrics.businessLines += lines
			if !hasUnitTest(strings.TrimSuffix(path, ".go") + "_test.go") {
				metrics.missing = append(metrics.missing, path)
			}
		}
		return nil
	})
	return metrics, err
}

func inspectPolicyFile(path string) (int, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false, err
	}
	set := token.NewFileSet()
	parsed, err := parser.ParseFile(set, path, data, 0)
	if err != nil {
		return 0, false, err
	}
	return executableLines(set, parsed), hasBusinessLogic(parsed), nil
}

func hasBusinessLogic(file *ast.File) bool {
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil || len(function.Body.List) == 0 {
			continue
		}
		if file.Name.Name != "main" || function.Name.Name != "main" {
			return true
		}
	}
	return false
}

func hasUnitTest(path string) bool {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return false
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && strings.HasPrefix(function.Name.Name, "Test") && function.Body != nil && len(function.Body.List) != 0 {
			return true
		}
	}
	return false
}

func executableLines(set *token.FileSet, file *ast.File) int {
	lines := map[int]struct{}{}
	ast.Inspect(file, func(node ast.Node) bool {
		statement, ok := node.(ast.Stmt)
		if !ok {
			return true
		}
		switch statement.(type) {
		case *ast.BlockStmt, *ast.EmptyStmt:
			return true
		}
		lines[set.Position(statement.Pos()).Line] = struct{}{}
		return true
	})
	return len(lines)
}
