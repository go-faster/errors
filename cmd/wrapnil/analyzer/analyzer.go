// Package analyzer reports Wrap and Wrapf calls of github.com/go-faster/errors whose
// wrapped error is not checked or is nil.
//
// Wrap returns a non-nil error even for a nil err, like fmt.Errorf with a nil %w. So
//
//	return errors.Wrap(f.Close(), "close")
//
// fails every time, and
//
//	if v == nil {
//		return errors.Wrap(err, "no value") // err is nil here
//	}
//
// makes an error without a cause, which reads like a wrap of a real one.
package analyzer

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"
)

// Analyzer of Wrap calls.
var Analyzer = &analysis.Analyzer{
	Name:     "wrapnil",
	Doc:      "report errors.Wrap of an unchecked or nil error (Wrap returns non-nil for nil)",
	URL:      "https://github.com/go-faster/errors/tree/main/cmd/wrapnil",
	Run:      run,
	Requires: []*analysis.Analyzer{buildssa.Analyzer},
}

const pkgPath = "github.com/go-faster/errors"

// Ignore is the comment that silences a report on its line or the line below, for an
// error that is checked in a way the analyzer does not follow.
const Ignore = "wrapnil:ignore"

func run(pass *analysis.Pass) (any, error) {
	ignored := map[string]map[int]bool{}
	for _, f := range pass.Files {
		for _, g := range f.Comments {
			for _, c := range g.List {
				if !strings.Contains(c.Text, Ignore) {
					continue
				}
				p := pass.Fset.Position(c.Slash)
				if ignored[p.Filename] == nil {
					ignored[p.Filename] = map[int]bool{}
				}
				ignored[p.Filename][p.Line] = true
				ignored[p.Filename][p.Line+1] = true
			}
		}
	}
	report := pass.Report
	pass.Report = func(d analysis.Diagnostic) {
		if p := pass.Fset.Position(d.Pos); !ignored[p.Filename][p.Line] {
			report(d)
		}
	}
	ssainput := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	for _, fn := range ssainput.SrcFuncs {
		runFunc(pass, fn)
	}
	return nil, nil
}

func callee(c *ssa.CallCommon) (pkg, name string) {
	fn := c.StaticCallee()
	if fn == nil || fn.Pkg == nil {
		return "", ""
	}
	return fn.Pkg.Pkg.Path(), fn.Name()
}

// nonNil reports calls that never return a nil error: constructors of errors, the error
// of a context (wrapped in the branch where it is done), servers that return only on
// failure, and functions of the package whose every return is a non-nil error.
func nonNil(c *ssa.CallCommon, depth int) bool {
	if c.IsInvoke() {
		return c.Method.Name() == "Err" && types.TypeString(c.Value.Type(), nil) == "context.Context"
	}
	switch pkg, name := callee(c); pkg {
	case pkgPath:
		switch name {
		case "New", "Errorf", "Wrap", "Wrapf", "Join", "Opaque":
			return true
		}
	case "errors":
		return name == "New" || name == "Join"
	case "fmt":
		return name == "Errorf"
	case "context":
		return name == "Cause"
	case "net/http":
		switch name {
		case "ListenAndServe", "ListenAndServeTLS", "Serve", "ServeTLS":
			return true
		}
	}
	return returnsNonNil(c.StaticCallee(), depth)
}

// returnsNonNil reports whether every return of fn has a non-nil error last.
func returnsNonNil(fn *ssa.Function, depth int) bool {
	if fn == nil || fn.Blocks == nil || depth > 2 {
		return false
	}
	returns := 0
	for _, b := range fn.Blocks {
		ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return)
		if !ok {
			continue
		}
		if len(ret.Results) == 0 {
			return false
		}
		v := ret.Results[len(ret.Results)-1]
		if !types.Identical(v.Type(), errorType) {
			return false
		}
		returns++
		if nilnessOf(nil, v) == isnonnil {
			continue
		}
		if call, ok := v.(*ssa.Call); ok && nonNil(call.Common(), depth+1) {
			continue
		}
		return false
	}
	return returns > 0
}

var errorType = types.Universe.Lookup("error").Type()

func checkWrap(stack []fact, instr ssa.CallInstruction, reportf func(string, token.Pos, string, ...any)) {
	pkg, name := callee(instr.Common())
	if pkg != pkgPath || (name != "Wrap" && name != "Wrapf") {
		return
	}
	arg := instr.Common().Args[0]
	switch nilnessOf(stack, arg) {
	case isnonnil:
		return
	case isnil:
		reportf("nil", instr.Pos(), "the error passed to %s is always nil here: %s returns an error without a cause; use errors.New or errors.Errorf", name, name)
		return
	}
	v := arg
	for {
		ci, ok := v.(*ssa.ChangeInterface)
		if !ok {
			break
		}
		v = ci.X
	}
	var call *ssa.Call
	switch v := v.(type) {
	case *ssa.Call:
		call = v
	case *ssa.Extract:
		call, _ = v.Tuple.(*ssa.Call)
	}
	if call == nil || nonNil(call.Common(), 0) {
		return
	}
	reportf("unchecked", instr.Pos(), "the error from %s is wrapped unchecked: %s returns a non-nil error even for nil; check err != nil first", callName(call.Common()), name)
}

func callName(c *ssa.CallCommon) string {
	if c.IsInvoke() {
		return c.Method.Name()
	}
	if fn := c.StaticCallee(); fn != nil {
		return fn.Name()
	}
	return "the call"
}

// isOrAs matches a block that ends with "if errors.Is(v, ...)" or "if errors.As(v, ...)"
// and returns v and the block where the call is true.
func isOrAs(b *ssa.BasicBlock) (ssa.Value, *ssa.BasicBlock) {
	If, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If)
	if !ok {
		return nil, nil
	}
	cond, tsucc := If.Cond, b.Succs[0]
	if unop, isNot := cond.(*ssa.UnOp); isNot && unop.Op == token.NOT {
		cond, tsucc = unop.X, b.Succs[1]
	}
	call, ok := cond.(*ssa.Call)
	if !ok {
		return nil, nil
	}
	pkg, name := callee(call.Common())
	if (pkg != "errors" && pkg != pkgPath) || (name != "Is" && name != "As") {
		return nil, nil
	}
	v := call.Common().Args[0]
	if !types.IsInterface(v.Type()) {
		return nil, nil
	}
	return v, tsucc
}
