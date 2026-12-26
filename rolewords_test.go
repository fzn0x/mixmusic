package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// englishRoles are the roles MyGo calls by an English word on Windows that the
// app gives nothing: one that takes one of them up needs its word in roleWord.
var englishRoles = []ui.AccessRole{ui.RoleLog, ui.RoleTimer, ui.RoleArticle, ui.RoleDeletion, ui.RoleInsertion,
	ui.RoleRowHeader, ui.RoleTabPanel, ui.RoleBanner, ui.RoleContentInfo}

// englishRole reports whether Windows calls a by an English word that roleWord
// has no other for.
func englishRole(a ui.AccessInfo) bool {
	return slices.Contains(englishRoles, a.Role) || a.Role == ui.RoleTextField && a.Search
}

// TestRoleWordsInEnglish keeps the words MyGo itself says in English, so that
// nothing changes there.
func TestRoleWordsInEnglish(t *testing.T) {
	for role, want := range map[ui.AccessRole]string{
		ui.RoleAlert: "alert", ui.RoleAlertDialog: "alert dialog", ui.RoleComplementary: "complementary", ui.RoleDialog: "dialog",
		ui.RoleHeading: "heading", ui.RoleMain: "main", ui.RoleMenuButton: "menu button", ui.RolePopup: "popup",
		ui.RoleRadioGroup: "radio group", ui.RoleRegion: "region", ui.RoleSwitch: "toggle switch",
	} {
		if got := roleWord(role); got != want {
			t.Errorf("role %d is called %q, not %q", role, got, want)
		}
	}
}

// TestRolesSpeakTheLanguage goes through every page of a computer's window in
// German, as on Windows, with its dialogs and its panels: each switch, heading
// and the like is called by a German word (#1669).
func TestRolesSpeakTheLanguage(t *testing.T) {
	was, words := i18n.Locale(), wordsRoles
	i18n.SetLocaleFunc(func() string { return "de" })
	wordsRoles = true
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }); wordsRoles = words })
	s := accessShell(t)
	tt := testerOf(t, s, 1280, 900)
	met := map[ui.AccessRole]string{}
	walked := func(where string) {
		t.Helper()
		accessible(t, where, tt)
		for _, a := range laidOut(tt) {
			if a.RoleDescription != "" {
				met[a.Role] = a.RoleDescription
			}
		}
	}
	for _, p := range accessPaths() {
		show(s, tt, p)
		settle(tt)
		walked(p)
	}
	for _, panel := range []string{panelQueue, panelLyrics, panelComments} {
		s.showPanel(panel)
		drain(s)
		settle(tt)
		walked("the panel " + panel)
	}
	s.paletteOpen.Set(true)
	settle(tt)
	walked("the palette")
	s.paletteOpen.Set(false)
	settle(tt)
	s.ask("Titel", "Frage", "Ja", func() {})
	settle(tt)
	walked("a question")
	s.asking.Set(nil)
	settle(tt)
	click(t, s, tt, "Geschwindigkeit")
	settle(tt)
	walked("the speed's panel")
	for role, want := range map[ui.AccessRole]string{ui.RoleSwitch: "Umschalter", ui.RoleMain: "Hauptinhalt", ui.RoleHeading: roleWord(ui.RoleHeading),
		ui.RoleRadioGroup: roleWord(ui.RoleRadioGroup), ui.RoleComplementary: roleWord(ui.RoleComplementary),
		ui.RoleMenuButton: "Menüschaltfläche", ui.RoleDialog: "Dialogfeld", ui.RoleAlertDialog: "Warndialog", ui.RolePopup: "Popup"} {
		if met[role] != want {
			t.Errorf("role %d is called %q on the pages, not %q", role, met[role], want)
		}
	}

	wordsRoles = false
	s = accessShell(t)
	for _, a := range laidOut(testerOf(t, s, 1280, 900)) {
		if a.RoleDescription != "" {
			t.Errorf("on another system, %q is called %q", a.Name, a.RoleDescription)
		}
	}
}

// TestRolesHaveWords finds no role that Windows calls by an English word given
// with Role alone in the app's code, which a page the tests don't open would
// say in English.
func TestRolesHaveWords(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{"Log": true, "Timer": true, "Article": true, "Deletion": true, "Insertion": true, "RowHeader": true,
		"TabPanel": true, "Banner": true, "ContentInfo": true, "Alert": true, "AlertDialog": true, "Complementary": true, "Dialog": true,
		"Heading": true, "Main": true, "MenuButton": true, "Popup": true, "RadioGroup": true, "Region": true, "Switch": true}
	// What MyGo makes with such a role, which its caller words.
	makes := map[string]string{"Switch": "RoleSwitch", "SwitchBase": "RoleSwitch", "SegmentedBase": "RoleRadioGroup", "Segmented": "RoleRadioGroup",
		"RadioGroup": "RoleRadioGroup", "PopoverBase": "RolePopup", "PopoverMenuButton": "RoleMenuButton", "MenuButton": "RoleMenuButton",
		"MenuButtonBase": "RoleMenuButton", "Popover": "RolePopup", "Menu": "RoleMenuButton", "MenuBase": "RoleMenuButton",
		"Dialog": "RoleDialog", "DialogBase": "RoleDialog", "DialogFor": "RoleDialog", "AlertDialog": "RoleAlertDialog", "ColorWell": "RolePopup"}
	// The panel of a colour well is MyGo's, out of the app's reach.
	beyond := map[string]bool{"colorWellOf": true}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "rolewords.go" {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			made, worded := map[string]token.Pos{}, map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch f := call.Fun.(type) {
				case *ast.Ident:
					if (f.Name == "wordRole" || f.Name == "withRole") && len(call.Args) == 2 {
						worded[roleArg(call.Args[1])] = true
					}
				case *ast.SelectorExpr:
					if f.Sel.Name == "Role" && len(call.Args) == 1 && names[strings.TrimPrefix(roleArg(call.Args[0]), "Role")] {
						t.Errorf("%s: %s is given with Role alone, not withRole", fset.Position(call.Pos()), roleArg(call.Args[0]))
					}
					if role := makes[f.Sel.Name]; role != "" && !hiddenChain(f.X) {
						made[role] = call.Pos()
					}
				}
				return true
			})
			for role, at := range made {
				if !worded[role] && !beyond[fn.Name.Name] {
					t.Errorf("%s: MyGo gives this %s, and %s has no wordRole for it", fset.Position(at), role, fn.Name.Name)
				}
			}
		}
	}
}

// hiddenChain reports whether x, an element with what is set on it, is hidden
// from screen readers, as the button a phone's menu opens from is.
func hiddenChain(x ast.Expr) bool {
	for {
		call, ok := x.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if sel.Sel.Name == "AccessHidden" {
			return true
		}
		x = sel.X
	}
}

// roleArg is the name of the role that x, an argument, gives: RoleSwitch.
func roleArg(x ast.Expr) string {
	if sel, ok := x.(*ast.SelectorExpr); ok && fmt.Sprint(sel.X) == "ui" {
		return sel.Sel.Name
	}
	return ""
}
