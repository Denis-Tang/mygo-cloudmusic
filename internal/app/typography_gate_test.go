package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Static typography gate: no non-test file in internal/app may pass a
// fractional float literal to FontSize(...), because fractional point sizes
// clip the last glyph at 125% display scale (see sideFont) and fragment the
// integer type scale.
func TestTypographyNoFractionalStaticFontSizeGate(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "FontSize" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.FLOAT {
				return true
			}
			pos := fset.Position(call.Pos())
			t.Errorf("%s:%d uses fractional FontSize(%s); use a whole-point integer size to prevent 125%% DPI glyph clipping", pos.Filename, pos.Line, lit.Value)
			return true
		})
	}
}

// Structural typography gate: long-form prose containers (introduction and
// artist events) must cap their reading measure with MaxWidth(<= 720), and
// inline monospace code in update notes must reduce FontSize below body size
// to match perceived x-height.
func TestTypographyProseMeasureAndInlineCodeGate(t *testing.T) {
	fset := token.NewFileSet()
	parseFunc := func(fileName, funcName string) *ast.FuncDecl {
		t.Helper()
		f, err := parser.ParseFile(fset, fileName, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", fileName, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == funcName {
				return fn
			}
		}
		t.Fatalf("function %s not found in %s", funcName, fileName)
		return nil
	}

	assertHasMaxWidth := func(fileName, funcName string, limit float64) {
		t.Helper()
		fn := parseFunc(fileName, funcName)
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "MaxWidth" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				if v, err := strconv.ParseFloat(lit.Value, 64); err == nil && v > 0 && v <= limit {
					found = true
				}
			}
			return true
		})
		if !found {
			t.Errorf("%s:%s must cap prose line length with MaxWidth(<= %.0f)", fileName, funcName, limit)
		}
	}

	assertHasMaxWidth("ui_kit.go", "introduction", 720)
	assertHasMaxWidth("ui_events.go", "event", 720)

	// Inline code spans in updateInlines must explicitly reduce FontSize (< 15).
	fn := parseFunc("ui_update_notes.go", "updateInlines")
	codeSized := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		cc, ok := n.(*ast.CaseClause)
		if !ok {
			return true
		}
		isCodeSpan := false
		for _, expr := range cc.List {
			if sel, ok := expr.(*ast.SelectorExpr); ok && sel.Sel.Name == "CodeSpan" {
				isCodeSpan = true
			}
		}
		if !isCodeSpan {
			return true
		}
		for _, stmt := range cc.Body {
			ast.Inspect(stmt, func(inner ast.Node) bool {
				call, ok := inner.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "FontSize" {
					return true
				}
				if lit, ok := call.Args[0].(*ast.BasicLit); ok {
					if v, err := strconv.ParseFloat(lit.Value, 64); err == nil && v > 0 && v < 15 {
						codeSized = true
					}
				}
				return true
			})
		}
		return false
	})
	if !codeSized {
		t.Errorf("ui_update_notes.go:updateInlines CodeSpan must set FontSize(< 15) so inline monospace matches proportional body perceived size")
	}
}

// Structural hierarchy gate: in commentRow, the main comment body must be
// strictly larger than both the quoted reply and the metadata line so visual
// hierarchy cannot invert.
func TestTypographyCommentHierarchyGate(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "ui_comments.go", nil, 0)
	if err != nil {
		t.Fatalf("parse ui_comments.go: %v", err)
	}
	var fn *ast.FuncDecl
	for _, decl := range f.Decls {
		if d, ok := decl.(*ast.FuncDecl); ok && d.Name.Name == "commentRow" {
			fn = d
			break
		}
	}
	if fn == nil {
		t.Fatal("commentRow not found in ui_comments.go")
	}

	// Walk call chains looking for FontSize(N) attached to cm.Content, r.Content (BeReplied), or meta.
	chainContainsIdent := func(expr ast.Expr, target string) bool {
		found := false
		ast.Inspect(expr, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				if v.Name == target {
					found = true
				}
			case *ast.SelectorExpr:
				if v.Sel.Name == target {
					found = true
				}
			}
			return !found
		})
		return found
	}

	var bodySize, quoteSize, metaSize float64
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "FontSize" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok {
			return true
		}
		v, err := strconv.ParseFloat(lit.Value, 64)
		if err != nil {
			return true
		}
		switch {
		case chainContainsIdent(sel.X, "Content") && chainContainsIdent(sel.X, "cm"):
			bodySize = v
		case chainContainsIdent(sel.X, "Content") && chainContainsIdent(sel.X, "r"):
			quoteSize = v
		case chainContainsIdent(sel.X, "meta"):
			metaSize = v
		}
		return true
	})

	if bodySize == 0 || quoteSize == 0 || metaSize == 0 {
		t.Fatalf("failed to extract commentRow font sizes: body=%.0f quote=%.0f meta=%.0f", bodySize, quoteSize, metaSize)
	}
	if !(bodySize > quoteSize) {
		t.Errorf("commentRow hierarchy inverted: body (%.0f) must be > quoted reply (%.0f)", bodySize, quoteSize)
	}
	if !(bodySize > metaSize) {
		t.Errorf("commentRow hierarchy flat/inverted: body (%.0f) must be > metadata (%.0f)", bodySize, metaSize)
	}
}

// Ownership gate: NowPlayingStyle may only be mutated in ui_appearance.go
// (besides defaults/migration in settings.go), and no Now Playing layout may
// render a style-switcher button.
func TestNowPlayingStyleOwnershipGate(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if name != "ui_appearance.go" && name != "settings.go" {
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "NowPlayingStyle" {
							pos := fset.Position(sel.Pos())
							t.Errorf("NowPlayingStyle assigned in %s:%d; style switching belongs exclusively in ui_appearance.go", pos.Filename, pos.Line)
						}
					}
				}
			}
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "切换播放样式") {
				pos := fset.Position(lit.Pos())
				t.Errorf("%s:%d references 切换播放样式; remove style switcher from Now Playing", pos.Filename, pos.Line)
			}
			return true
		})
	}
}
