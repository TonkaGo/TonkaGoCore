package messages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestCatalogIsComplete(t *testing.T) {
	if len(catalog()) == 0 {
		t.Fatal("messages.json is empty or invalid")
	}
	for key, row := range catalog() {
		want := verb.FindAllString(key, -1)
		for i, text := range row {
			if strings.TrimSpace(text) == "" {
				t.Errorf("%q has no %s text", key, languages[i])
			}
			if got := verb.FindAllString(text, -1); !slices.Equal(got, want) {
				t.Errorf("%q (%s): verbs %v, want %v in this order", key, languages[i], got, want)
			}
		}
	}
}

func TestLocalize(t *testing.T) {
	for _, test := range []struct{ language, text, want string }{
		{"de", "Invalid JSON.", "Ungültiges JSON."},
		{"de-CH", "Invalid JSON.", "Ungültiges JSON."},
		{"fr", "CSV line 12 is unreadable.", "Ligne 12 du CSV illisible."},
		{"en", "Invalid JSON.", "Invalid JSON."},
		{"pt", "Invalid JSON.", "Invalid JSON."},
		{"de", "publish: Object is locked: /a/b", "Veröffentlichen: Objekt ist gesperrt: /a/b"},
		// Input inside quotes is never translated, and verbs in it stay text.
		{"de", `unknown permission "Date"`, `unbekanntes Recht "Date"`},
		{"de", `unknown permission "%s%d"`, `unbekanntes Recht "%s%d"`},
		{"de", "a text of a bundle", "a text of a bundle"},
	} {
		if got := Localize(test.language, test.text); got != test.want {
			t.Errorf("Localize(%q, %q) = %q, want %q", test.language, test.text, got, test.want)
		}
	}
}

func TestMatch(t *testing.T) {
	for accept, want := range map[string]string{
		"": "en", "de": "de", "pt-BR,fr-CH;q=0.8,en;q=0.5": "fr", "en-US,de": "en", "it_CH": "it", "xx": "en",
	} {
		if got := Match(accept); got != want {
			t.Errorf("Match(%q) = %q, want %q", accept, got, want)
		}
	}
}

// messageTypes are the error types whose Message reaches the Studio.
var messageTypes = []string{"CodedError", "ConflictError", "InvalidDataError", "ValidationError", "DataLossWarning", "PasswordPolicyError", "HookVetoError"}

// Every error text that can reach the Studio needs a catalog row: the
// message of writeAPIError and coded errors, validation messages and
// the errors that wrap ErrInvalid or ErrConflict.
func TestServerMessagesHaveTranslations(t *testing.T) {
	checked := 0
	check := func(position token.Position, text string) {
		text = strings.TrimPrefix(text, "%w: ")
		// Formats made of values only have nothing to translate.
		if strings.Trim(verb.ReplaceAllString(text, ""), " :.()") == "" {
			return
		}
		checked++
		if key := strings.ReplaceAll(text, "%w", "%v"); !Known(text) && !Known(key) {
			t.Errorf("%s: %q is missing in messages.json", position, text)
		}
	}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && slices.Contains([]string{"vendor", "node_modules", ".git", "testdata"}, entry.Name()) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			var text ast.Expr
			switch node := node.(type) {
			case *ast.CallExpr:
				args := node.Args
				switch name(node.Fun) {
				case "writeAPIError":
					if len(args) == 6 {
						text = args[4]
					}
				case "NewCodedError", "NewCodedConflict":
					text = args[len(args)-1]
				case "Errorf":
					if len(args) > 1 && (name(args[1]) == "ErrInvalid" || name(args[1]) == "ErrConflict") {
						text = args[0]
					}
				}
			case *ast.CompositeLit:
				if !slices.Contains(messageTypes, name(node.Type)) {
					break
				}
				for _, element := range node.Elts {
					if field, ok := element.(*ast.KeyValueExpr); ok && name(field.Key) == "Message" {
						text = field.Value
					}
				}
			}
			if call, ok := text.(*ast.CallExpr); ok && name(call.Fun) == "Sprintf" {
				text = call.Args[0]
			}
			if literal, ok := text.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if value, err := strconv.Unquote(literal.Value); err == nil {
					check(files.Position(literal.Pos()), value)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 400 {
		t.Fatalf("only %d messages found, the scan no longer matches the code", checked)
	}
}

func name(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.SelectorExpr:
		return expression.Sel.Name
	}
	return ""
}
