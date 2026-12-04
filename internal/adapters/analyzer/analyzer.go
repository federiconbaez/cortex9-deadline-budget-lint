// Package analyzer es el adaptador de go/analysis: traduce el AST tipado al modelo del dominio,
// guarda las necesidades como facts y reporta los hallazgos como diagnósticos.
package analyzer

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/app"
	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/domain/budget"
)

// Analyzer detecta presupuestos de context mal encadenados.
var Analyzer = &analysis.Analyzer{
	Name:      "deadlinebudget",
	Doc:       "detecta timeouts de context que exceden el presupuesto del llamador, reintentos que no entran y contextos desconectados",
	URL:       "https://github.com/federiconbaez/cortex9-deadline-budget-lint",
	Run:       run,
	FactTypes: []analysis.Fact{new(needFact)},
}

// needFact es lo que una función le pide a su ctx parámetro.
type needFact struct{ D time.Duration }

func (*needFact) AFact()           {}
func (f *needFact) String() string { return "necesita " + f.D.String() }

// Comentario de supresión en la línea del diagnóstico.
const suppress = "deadline:ok"

func run(pass *analysis.Pass) (any, error) {
	l := &loader{pass: pass, funcs: map[string]*types.Func{}}
	app.Analyze(l, &store{l}, &diagnostics{pass: pass, ok: suppressed(pass)})
	return nil, nil
}

func suppressed(pass *analysis.Pass) map[string]map[int]bool {
	out := map[string]map[int]bool{}
	for _, f := range pass.Files {
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if strings.Contains(c.Text, suppress) {
					p := pass.Fset.Position(c.Pos())
					if out[p.Filename] == nil {
						out[p.Filename] = map[int]bool{}
					}
					out[p.Filename][p.Line] = true
				}
			}
		}
	}
	return out
}

type diagnostics struct {
	pass *analysis.Pass
	ok   map[string]map[int]bool
}

func (d *diagnostics) Report(f budget.Finding) {
	pos := token.Pos(f.Pos)
	p := d.pass.Fset.Position(pos)
	if d.ok[p.Filename][p.Line] {
		return
	}
	d.pass.Report(analysis.Diagnostic{Pos: pos, Category: f.Rule, Message: f.Rule + ": " + f.Msg})
}

type store struct{ l *loader }

func (s *store) Imported(callee string) (time.Duration, bool) {
	fn, ok := s.l.funcs[callee]
	if !ok {
		return 0, false
	}
	var f needFact
	if s.l.pass.ImportObjectFact(fn, &f) {
		return f.D, true
	}
	return 0, false
}

func (s *store) Export(name string, d time.Duration) {
	if fn, ok := s.l.funcs[name]; ok && fn.Pkg() == s.l.pass.Pkg {
		s.l.pass.ExportObjectFact(fn, &needFact{D: d})
	}
}

type loader struct {
	pass  *analysis.Pass
	funcs map[string]*types.Func // clave del modelo → objeto, para facts
}

func (l *loader) Funcs() []budget.Func {
	var out []budget.Func
	for _, file := range l.pass.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn, ok := l.pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			l.funcs[fn.FullName()] = fn
			out = append(out, l.build(fd, fn))
		}
	}
	return out
}

func isContext(t types.Type) bool {
	n, ok := t.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "context" && n.Obj().Name() == "Context"
}

// builder arma el modelo de una función.
type builder struct {
	l    *loader
	refs map[*types.Var]budget.Ref
	// Variables reasignadas en un nivel de anidamiento distinto al de su declaración: no se siguen.
	untracked map[*types.Var]bool
}

func (l *loader) build(fd *ast.FuncDecl, fn *types.Func) budget.Func {
	b := &builder{l: l, refs: map[*types.Var]budget.Ref{}, untracked: map[*types.Var]bool{}}
	b.scanAssignments(fd)
	var evs []budget.Event
	sig := fn.Type().(*types.Signature)
	for i := 0; i < sig.Params().Len(); i++ {
		if v := sig.Params().At(i); isContext(v.Type()) {
			if r := b.ref(v); r != 0 {
				evs = append(evs, budget.Param{Ref: r})
			}
		}
	}
	evs = append(evs, b.stmts(fd.Body.List)...)
	return budget.Func{Name: fn.FullName(), Events: evs}
}

func (b *builder) varOf(e ast.Expr) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := b.l.pass.TypesInfo.ObjectOf(id).(*types.Var)
	return v
}

func (b *builder) ref(v *types.Var) budget.Ref {
	if v == nil || b.untracked[v] || !isContext(v.Type()) {
		return 0
	}
	if r, ok := b.refs[v]; ok {
		return r
	}
	r := budget.Ref(len(b.refs) + 1)
	b.refs[v] = r
	return r
}

// scanAssignments marca las variables de contexto asignadas dentro de bloques condicionales o loops
// más profundos que su declaración, o cuya dirección se toma.
func (b *builder) scanAssignments(fd *ast.FuncDecl) {
	declDepth := map[*types.Var]int{}
	sig := b.l.pass.TypesInfo.Defs[fd.Name].Type().(*types.Signature)
	for i := 0; i < sig.Params().Len(); i++ {
		declDepth[sig.Params().At(i)] = 0
	}
	var walk func(n ast.Node, depth int)
	walk = func(n ast.Node, depth int) {
		ast.Inspect(n, func(x ast.Node) bool {
			switch v := x.(type) {
			case *ast.FuncLit:
				// Una clausura que reasigna el ctx lo vuelve impredecible.
				ast.Inspect(v.Body, func(y ast.Node) bool {
					if as, ok := y.(*ast.AssignStmt); ok {
						for _, lhs := range as.Lhs {
							if tv := b.varOf(lhs); tv != nil && b.l.pass.TypesInfo.Uses[ast.Unparen(lhs).(*ast.Ident)] != nil {
								b.untracked[tv] = true
							}
						}
					}
					return true
				})
				return false
			case *ast.UnaryExpr:
				if v.Op == token.AND {
					if tv := b.varOf(v.X); tv != nil {
						b.untracked[tv] = true
					}
				}
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if x != n {
					walk(x, depth+1)
					return false
				}
			case *ast.AssignStmt:
				for _, lhs := range v.Lhs {
					tv := b.varOf(lhs)
					if tv == nil {
						continue
					}
					d, seen := declDepth[tv]
					if !seen {
						declDepth[tv] = depth
					} else if d != depth {
						b.untracked[tv] = true
					}
				}
			case *ast.ValueSpec:
				for _, id := range v.Names {
					if tv, ok := b.l.pass.TypesInfo.Defs[id].(*types.Var); ok {
						declDepth[tv] = depth
					}
				}
			}
			return true
		})
	}
	walk(fd.Body, 0)
}

func (b *builder) constDuration(e ast.Expr) (time.Duration, bool) {
	tv, ok := b.l.pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	n, exact := constant.Int64Val(tv.Value)
	return time.Duration(n), exact && n >= 0
}

func (b *builder) constInt(e ast.Expr) (int, bool) {
	tv, ok := b.l.pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	n, exact := constant.Int64Val(tv.Value)
	return int(n), exact && n >= 0 && n < 1<<20
}

func (b *builder) stmts(list []ast.Stmt) []budget.Event {
	var out []budget.Event
	for _, s := range list {
		out = append(out, b.stmt(s)...)
	}
	return out
}

func (b *builder) branch(evs []budget.Event) []budget.Event {
	if len(evs) == 0 {
		return nil
	}
	return []budget.Event{budget.Branch{Body: evs}}
}

func (b *builder) stmt(s ast.Stmt) []budget.Event {
	switch v := s.(type) {
	case *ast.BlockStmt:
		return b.stmts(v.List)
	case *ast.LabeledStmt:
		return b.stmt(v.Stmt)
	case *ast.IfStmt:
		var out []budget.Event
		if v.Init != nil {
			out = append(out, b.stmt(v.Init)...)
		}
		out = append(out, b.exprs(nil, v.Cond)...)
		inner := b.stmts(v.Body.List)
		if v.Else != nil {
			inner = append(inner, b.stmt(v.Else)...)
		}
		return append(out, b.branch(inner)...)
	case *ast.ForStmt:
		var out []budget.Event
		if v.Init != nil {
			out = append(out, b.stmt(v.Init)...)
		}
		body := b.stmts(v.Body.List)
		if n, ok := b.forCount(v); ok {
			return append(out, budget.Loop{N: n, Body: body, Pos: budget.Pos(v.For)})
		}
		return append(out, b.branch(body)...)
	case *ast.RangeStmt:
		body := b.stmts(v.Body.List)
		if n, ok := b.constInt(v.X); ok {
			return []budget.Event{budget.Loop{N: n, Body: body, Pos: budget.Pos(v.For)}}
		}
		return append(b.exprs(nil, v.X), b.branch(body)...)
	case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		var inner []budget.Event
		ast.Inspect(v, func(n ast.Node) bool {
			if cc, ok := n.(*ast.CaseClause); ok {
				inner = append(inner, b.stmts(cc.Body)...)
				return false
			}
			if cc, ok := n.(*ast.CommClause); ok {
				inner = append(inner, b.stmts(cc.Body)...)
				return false
			}
			return true
		})
		return b.branch(inner)
	case *ast.AssignStmt:
		if len(v.Rhs) == 1 && len(v.Lhs) >= 1 {
			return b.exprs(v.Lhs[0], v.Rhs[0])
		}
		return b.exprs(nil, v.Rhs...)
	case *ast.DeclStmt:
		gd, ok := v.Decl.(*ast.GenDecl)
		if !ok {
			return nil
		}
		var out []budget.Event
		for _, sp := range gd.Specs {
			if vs, ok := sp.(*ast.ValueSpec); ok {
				if len(vs.Values) == 1 && len(vs.Names) >= 1 {
					out = append(out, b.exprs(vs.Names[0], vs.Values[0])...)
				} else {
					out = append(out, b.exprs(nil, vs.Values...)...)
				}
			}
		}
		return out
	case *ast.ExprStmt:
		return b.exprs(nil, v.X)
	case *ast.ReturnStmt:
		return b.exprs(nil, v.Results...)
	case *ast.DeferStmt:
		return b.branch(b.exprs(nil, v.Call))
	case *ast.GoStmt:
		return nil // corre en otra goroutine: su tiempo no se descuenta de este flujo
	}
	return nil
}

// forCount reconoce `for i := 0; i < N; i++` (o `<=`) con N constante.
func (b *builder) forCount(f *ast.ForStmt) (int, bool) {
	init, ok := f.Init.(*ast.AssignStmt)
	if !ok || len(init.Lhs) != 1 || len(init.Rhs) != 1 {
		return 0, false
	}
	i := b.varOf(init.Lhs[0])
	start, ok := b.constInt(init.Rhs[0])
	if i == nil || !ok {
		return 0, false
	}
	cond, ok := f.Cond.(*ast.BinaryExpr)
	if !ok || b.varOf(cond.X) != i {
		return 0, false
	}
	end, ok := b.constInt(cond.Y)
	if !ok {
		return 0, false
	}
	post, ok := f.Post.(*ast.IncDecStmt)
	if !ok || post.Tok != token.INC || b.varOf(post.X) != i {
		return 0, false
	}
	// La variable no puede modificarse dentro del cuerpo.
	modified := false
	ast.Inspect(f.Body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			for _, l := range v.Lhs {
				if b.varOf(l) == i {
					modified = true
				}
			}
		case *ast.IncDecStmt:
			if b.varOf(v.X) == i {
				modified = true
			}
		}
		return !modified
	})
	if modified {
		return 0, false
	}
	switch cond.Op {
	case token.LSS:
		return max(end-start, 0), true
	case token.LEQ:
		return max(end-start+1, 0), true
	}
	return 0, false
}

// display da `Tipo.Método` o `paquete.Func`.
func display(fn *types.Func) string {
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		t := sig.Recv().Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := t.(*types.Named); ok {
			return n.Obj().Name() + "." + fn.Name()
		}
	}
	if fn.Pkg() != nil {
		return fn.Pkg().Name() + "." + fn.Name()
	}
	return fn.Name()
}

func (b *builder) calleeOf(call *ast.CallExpr) *types.Func {
	return typeutil.StaticCallee(b.l.pass.TypesInfo, call)
}

func isPkgFunc(fn *types.Func, pkg string, names ...string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != pkg {
		return false
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return false
	}
	for _, n := range names {
		if fn.Name() == n {
			return true
		}
	}
	return false
}

// exprs recorre expresiones en orden de evaluación. Si lhs no es nil y la primera expresión es una
// derivación de contexto, el resultado se asigna a esa variable.
func (b *builder) exprs(lhs ast.Expr, es ...ast.Expr) []budget.Event {
	var out []budget.Event
	for i, e := range es {
		target := budget.Ref(0)
		if i == 0 && lhs != nil {
			target = b.ref(b.varOf(lhs))
		}
		out = append(out, b.expr(e, target)...)
	}
	return out
}

func (b *builder) expr(e ast.Expr, target budget.Ref) []budget.Event {
	if e == nil {
		return nil
	}
	var out []budget.Event
	var visit func(n ast.Node, target budget.Ref) bool
	visit = func(n ast.Node, target budget.Ref) bool {
		switch v := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			for _, a := range v.Args {
				if !b.isRootCall(a) {
					ast.Inspect(a, func(m ast.Node) bool { return visit(m, 0) })
				}
			}
			out = append(out, b.call(v, target)...)
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
				ast.Inspect(sel.X, func(m ast.Node) bool { return visit(m, 0) })
			}
			return false
		}
		return true
	}
	ast.Inspect(e, func(n ast.Node) bool { return visit(n, target) })
	return out
}

func (b *builder) isRootCall(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok && isPkgFunc(b.calleeOf(c), "context", "Background", "TODO")
}

func (b *builder) call(c *ast.CallExpr, target budget.Ref) []budget.Event {
	fn := b.calleeOf(c)
	pos := budget.Pos(c.Pos())
	switch {
	case isPkgFunc(fn, "context", "Background", "TODO"):
		return []budget.Event{budget.Root{Ref: target, Pos: pos}}
	case isPkgFunc(fn, "context", "WithTimeout", "WithTimeoutCause"):
		d, ok := b.constDuration(c.Args[1])
		if b.isRootCall(c.Args[0]) {
			return []budget.Event{budget.Root{Ref: target, Timeout: d, HasTimeout: ok, Pos: pos}}
		}
		return []budget.Event{budget.Derive{Ref: target, Parent: b.ref(b.varOf(c.Args[0])), Timeout: d, HasTimeout: ok, Pos: pos}}
	case isPkgFunc(fn, "context", "WithCancel", "WithCancelCause", "WithValue", "WithDeadline", "WithDeadlineCause"):
		// El hijo vence no después que el padre: heredar su presupuesto es una cota superior segura.
		if b.isRootCall(c.Args[0]) {
			return []budget.Event{budget.Root{Ref: target, Pos: pos}}
		}
		return []budget.Event{budget.Derive{Ref: target, Parent: b.ref(b.varOf(c.Args[0])), Pos: pos}}
	case isPkgFunc(fn, "time", "Sleep"):
		if d, ok := b.constDuration(c.Args[0]); ok {
			return []budget.Event{budget.Sleep{D: d, Pos: pos}}
		}
		return nil
	case fn != nil:
		var out []budget.Event
		for _, a := range c.Args {
			if t := b.l.pass.TypesInfo.TypeOf(a); t != nil && isContext(t) {
				b.l.funcs[fn.FullName()] = fn
				out = append(out, budget.Call{Callee: fn.FullName(), Name: display(fn), Arg: b.ref(b.varOf(a)), Pos: pos})
				if b.isRootCall(a) {
					out = append(out, budget.Root{Pos: budget.Pos(a.Pos())})
				}
			}
		}
		return out
	}
	return nil
}
