// Package gosym implements exact symbolic mathematics in pure Go with zero
// external dependencies.
//
// # Expression DAG and Context Ownership
//
// Expressions are represented as immutable, structurally interned handles
// ([Expr]) owned by a [Context]. Within a single Context, structurally equal
// canonical expressions share storage and compare equal via [Expr.Equal].
// Handles from different contexts must never be mixed directly (doing so panics
// with [ErrContextMismatch]); use [Context.Import] or the versioned DAG JSON
// interchange ([Context.MarshalDAG], [Context.UnmarshalDAG]) to transfer
// expressions across contexts.
//
// # Numbers, Constants, and Assumptions
//
// Exact integers ([*big.Int]) and reduced rationals ([*big.Rat]) are stored
// canonically without floating-point rounding. Symbolic constants include
// [Context.Pi], [Context.E], [Context.I], and extended values [Context.Infinity],
// [Context.NegInfinity], [Context.ComplexInfinity], and [Context.Undefined]
// ([Context.NaN]). Indeterminate forms such as 0*oo, oo-oo, oo^0, and 1^oo
// evaluate to Undefined rather than silently producing finite values.
//
// Context-local assumptions ([Context.Assume], [Context.SymbolWith]) and
// non-mutating nested scopes ([Context.NewScope], [Context.WithAssumptions])
// support Kleene tri-state queries ([Context.Ask]) over finite, integer,
// rational, real, complex, zero/nonzero, positive/negative, and even/odd
// properties with deductive closure and consistency checking.
//
// # Domain-Aware Rewriting and Calculus
//
// [Context.Simplify], [Context.Cancel], [Context.DiffConditional], and
// [Context.Integrate] return [ConditionalResult] values that attach explicit
// domain [Condition]s in [ModeStrict] whenever a rewrite removes a singularity
// (such as x/x -> 1) or relies on a branch condition not yet proven by
// assumptions.
//
// Calculus operations cover formal and conditional differentiation (including
// variable exponents and elementary inverse trig/hyperbolic functions), higher
// derivatives ([Context.DiffN]), unevaluated [Context.Derivative] nodes,
// [Context.Gradient], [Context.Jacobian], [Context.Hessian], elementary
// antidifferentiation ([Context.Integrate], principal antiderivative with
// constant of integration C = 0), and real/complex numeric evaluation
// ([Context.EvalFloat], [Context.EvalComplex]).
//
// # Resource Control and Printing
//
// Resource-sensitive calculus operations provide *Context variants accepting
// [context.Context] cancellation and a [Budget] (nodes, depth, rational bits,
// work units, deadline/timeout). Composite variants such as
// [Context.DiffNContext], [Context.GradientContext], [Context.JacobianContext],
// [Context.HessianContext], and [Context.EvaluateDerivativesContext] charge
// their complete nested operation to one shared budget. Expressions format
// canonically via [Expr.String], for human display via [Expr.Pretty], and for
// typesetting via [Expr.LaTeX]. LaTeX symbol and operator names containing
// underscores are escaped as literal identifiers.
package gosym
