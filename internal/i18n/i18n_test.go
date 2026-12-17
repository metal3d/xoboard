package i18n

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestFrenchCatalogIsCompleteAndValid(t *testing.T) {
	data, err := translationsFS.ReadFile("translations/fr.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]string
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog) == 0 {
		t.Fatal("the French catalog is empty")
	}
	if len(bundleKeys) != len(catalog) {
		t.Fatalf("loaded %d catalog keys, file has %d", len(bundleKeys), len(catalog))
	}
	for key, value := range catalog {
		if !Has(key) {
			t.Errorf("catalog key %q was not loaded", key)
		}
		if strings.TrimSpace(value) == "" {
			t.Errorf("catalog key %q has an empty translation", key)
		}
		if got, want := formatDirectives(key), formatDirectives(value); !equalStrings(got, want) {
			t.Errorf("catalog key %q directives = %v, translation %q directives = %v", key, got, value, want)
		}
		if strings.Count(key, "\n") != strings.Count(value, "\n") {
			t.Errorf("catalog key %q has %d newlines, translation %q has %d", key, strings.Count(key, "\n"), value, strings.Count(value, "\n"))
		}
	}
}

func TestTranslationHelpersAndSafeLookup(t *testing.T) {
	previous := ForceEnglish
	ForceEnglish = true
	t.Cleanup(func() { ForceEnglish = previous })

	if got := T("Overview"); got != "Overview" {
		t.Fatalf("T(Overview) = %q in forced English", got)
	}
	if got := Tf("Task %s", "task-1"); got != "Task task-1" {
		t.Fatalf("Tf = %q", got)
	}
	if got := TSafe("a VM name that is not a key"); got != "a VM name that is not a key" {
		t.Fatalf("TSafe changed a dynamic value: %q", got)
	}
	if !Has("Overview") {
		t.Fatal("French catalog does not contain Overview")
	}
}

func TestSourceTranslationKeysExistInCatalog(t *testing.T) {
	root := filepath.Join("..")
	fset := token.NewFileSet()
	checked := 0
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if filepath.Base(filepath.Dir(path)) == "i18n" {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				name = fun.Name
			case *ast.SelectorExpr:
				name = fun.Sel.Name
			}
			switch name {
			case "tr", "trf", "trSafe", "T", "Tf", "TSafe":
			default:
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err == nil {
				checked++
				if reservedCatalogKey(key) {
					return true
				}
				if !Has(key) {
					pos := fset.Position(literal.Pos())
					t.Errorf("%s: translation key %q is missing from the French catalog", pos, key)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no translation calls were checked")
	}
}

func TestDetailPairLabelsExistInCatalog(t *testing.T) {
	pattern := regexp.MustCompile(`\[2\]string\{\s*"((?:[^"\\]|\\.)*)"`)
	for _, dir := range []string{"../ui", "../xo"} {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
				key, err := strconv.Unquote(`"` + match[1] + `"`)
				if err == nil && !reservedCatalogKey(key) && !Has(key) {
					t.Errorf("%s: detail label %q is missing from the French catalog", path, key)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func formatDirectives(value string) []string {
	pattern := regexp.MustCompile(`%[#0\- +]?[0-9]*(?:\.[0-9]+)?[a-zA-Z%]`)
	out := make([]string, 0, 4)
	for _, match := range pattern.FindAllString(value, -1) {
		if match == "%%" {
			continue
		}
		out = append(out, match)
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// reservedCatalogKey reports labels whose English text is unchanged in French
// and cannot be stored as flat go-i18n message IDs (reserved field names).
func reservedCatalogKey(key string) bool {
	return key == "ID" || key == "Description"
}
