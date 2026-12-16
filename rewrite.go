package gosym

import (
	"context"
	"sort"
)

const DefaultMaxRewriteSteps = 256

// Rule defines a prioritized, guarded rewrite rule matched against expressions.
type Rule struct {
	Name         string
	Priority     int
	Pattern      Pattern
	Precondition func(c *Context, s *Scope, m Match) bool
	Apply        func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool)
}

// TraceStep records a single applied rewrite rule during RewriteOptions.Trace.
type TraceStep struct {
	Rule       string
	Before     Expr
	After      Expr
	Conditions []Condition
}

// RewriteOptions configures fixed-point rule application.
type RewriteOptions struct {
	Mode     RewriteMode
	MaxSteps int // maximum rule applications (0 uses DefaultMaxRewriteSteps)
	Trace    bool
	Budget   Budget
}

// RewriteResult reports the outcome of fixed-point rewriting.
type RewriteResult struct {
	Expr          Expr
	Conditions    []Condition
	Steps         int
	Converged     bool
	CycleDetected bool
	Trace         []TraceStep
}

// RuleRegistry stores rewrite rules ordered deterministically by descending
// Priority, then ascending Name.
type RuleRegistry struct {
	rules []Rule
}

// NewRuleRegistry constructs a registry initialized with rules.
func NewRuleRegistry(rules ...Rule) *RuleRegistry {
	reg := &RuleRegistry{}
	reg.Register(rules...)
	return reg
}

// Register adds rules to the registry in deterministic priority order.
func (r *RuleRegistry) Register(rules ...Rule) {
	r.rules = append(r.rules, rules...)
	sort.SliceStable(r.rules, func(i, j int) bool {
		if r.rules[i].Priority != r.rules[j].Priority {
			return r.rules[i].Priority > r.rules[j].Priority
		}
		return r.rules[i].Name < r.rules[j].Name
	})
}

// Rules returns a defensive copy of the registered rules in priority order.
func (r *RuleRegistry) Rules() []Rule {
	return append([]Rule(nil), r.rules...)
}

// Apply rewrites e to a fixed point using c's context-local assumptions.
func (r *RuleRegistry) Apply(c *Context, e Expr, opts RewriteOptions) (RewriteResult, error) {
	return r.ApplyContext(context.Background(), c, nil, e, opts)
}

// ApplyContext rewrites e to a fixed point under optional Scope s while
// honoring ctx cancellation, Budget limits, MaxSteps, and exact cycle detection.
func (r *RuleRegistry) ApplyContext(ctx context.Context, c *Context, s *Scope, e Expr, opts RewriteOptions) (RewriteResult, error) {
	c.check(e)
	if opts.MaxSteps < 0 {
		return RewriteResult{}, newError(ErrorMalformed, "rewrite", "MaxSteps must not be negative")
	}
	maxSteps := opts.MaxSteps
	if maxSteps == 0 {
		maxSteps = DefaultMaxRewriteSteps
	}
	bs, err := newBudgetState(ctx, c, "rewrite", opts.Budget)
	if err != nil {
		return RewriteResult{}, err
	}

	cur := e
	seen := map[Expr]bool{cur: true}
	condSeen := map[Condition]bool{}
	var allConds []Condition
	var trace []TraceStep
	steps := 0

	addConds := func(cs []Condition) {
		for _, cond := range cs {
			if !condSeen[cond] {
				condSeen[cond] = true
				allConds = append(allConds, cond)
			}
		}
	}

	for {
		if err := bs.checkContext(); err != nil {
			return RewriteResult{}, err
		}
		next, ruleName, stepConds, changed, err := r.stepOnce(c, s, cur, opts.Mode, bs)
		if err != nil {
			return RewriteResult{}, err
		}
		if !changed {
			sortConditions(allConds)
			return RewriteResult{
				Expr:       cur,
				Conditions: allConds,
				Steps:      steps,
				Converged:  true,
				Trace:      trace,
			}, nil
		}
		steps++
		addConds(stepConds)
		if opts.Trace {
			trace = append(trace, TraceStep{
				Rule:       ruleName,
				Before:     cur,
				After:      next,
				Conditions: append([]Condition(nil), stepConds...),
			})
		}
		if seen[next] {
			sortConditions(allConds)
			return RewriteResult{
				Expr:          next,
				Conditions:    allConds,
				Steps:         steps,
				Converged:     false,
				CycleDetected: true,
				Trace:         trace,
			}, nil
		}
		seen[next] = true
		cur = next
		if steps >= maxSteps {
			sortConditions(allConds)
			return RewriteResult{
				Expr:       cur,
				Conditions: allConds,
				Steps:      steps,
				Converged:  false,
				Trace:      trace,
			}, nil
		}
	}
}

func (r *RuleRegistry) stepOnce(c *Context, s *Scope, e Expr, mode RewriteMode, bs *budgetState) (Expr, string, []Condition, bool, error) {
	var visit func(Expr, int) (Expr, string, []Condition, bool, error)
	visit = func(a Expr, depth int) (Expr, string, []Condition, bool, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, "", nil, false, err
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, "", nil, false, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, "", nil, false, err
		}

		// Bottom-up: rewrite children first (one rewrite per step for clear trace).
		if len(a.n.args) > 0 {
			for i, ch := range a.n.args {
				if a.Kind() == Binder && i == 0 {
					continue
				}
				nextCh, rn, conds, changed, err := visit(ch, depth+1)
				if err != nil {
					return Expr{}, "", nil, false, err
				}
				if changed {
					args := a.Args()
					args[i] = nextCh
					rebuilt := c.rebuild(a, args)
					if err := bs.checkExprBits(rebuilt); err != nil {
						return Expr{}, "", nil, false, err
					}
					if err := bs.checkNodes(); err != nil {
						return Expr{}, "", nil, false, err
					}
					return rebuilt, rn, conds, true, nil
				}
			}
		}

		// Try rules at this node in priority order.
		for _, rule := range r.rules {
			m, ok := c.Match(a, rule.Pattern)
			if !ok {
				continue
			}
			if rule.Precondition != nil && !rule.Precondition(c, s, m) {
				continue
			}
			if rule.Apply == nil {
				continue
			}
			next, conds, applied := rule.Apply(c, s, m, mode)
			if !applied || next.Equal(a) {
				continue
			}
			c.check(next)
			if err := bs.checkExprBits(next); err != nil {
				return Expr{}, "", nil, false, err
			}
			if err := bs.checkNodes(); err != nil {
				return Expr{}, "", nil, false, err
			}
			return next, rule.Name, conds, true, nil
		}
		return a, "", nil, false, nil
	}
	return visit(e, 1)
}

func sortConditions(conds []Condition) {
	sort.Slice(conds, func(i, j int) bool {
		if conds[i].Kind != conds[j].Kind {
			return conds[i].Kind < conds[j].Kind
		}
		return structuralLess(conds[i].Expr, conds[j].Expr)
	})
}
