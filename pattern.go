package gosym

// PatternKind identifies a node in a structural Pattern AST.
type PatternKind uint8

const (
	PatExact PatternKind = iota + 1
	PatWild
	PatSeq
	PatSum
	PatProduct
	PatNonCommProduct
	PatPower
	PatFunction
	PatBinder
)

// Pattern describes a structural pattern with single-node and sequence
// wildcards for matching against expressions.
type Pattern struct {
	Kind   PatternKind
	Expr   Expr
	Name   string
	MinLen int
	Preds  []func(*Context, Expr) bool
	Args   []Pattern
}

// Exact matches an expression equal to e.
func Exact(e Expr) Pattern { return Pattern{Kind: PatExact, Expr: e} }

// Wild matches any single expression satisfying all optional predicates and
// binds it to name (if non-empty). Repeated occurrences of the same name must
// bind to equal expressions.
func Wild(name string, preds ...func(*Context, Expr) bool) Pattern {
	return Pattern{Kind: PatWild, Name: name, Preds: append([]func(*Context, Expr) bool(nil), preds...)}
}

// WildSeq matches a sequence of at least minLen operands inside Sum, Product,
// NonCommProduct, or Function patterns and binds them to name.
func WildSeq(name string, minLen int) Pattern {
	if minLen < 0 {
		minLen = 0
	}
	return Pattern{Kind: PatSeq, Name: name, MinLen: minLen}
}

func PatAdd(args ...Pattern) Pattern   { return Pattern{Kind: PatSum, Args: args} }
func PatMul(args ...Pattern) Pattern   { return Pattern{Kind: PatProduct, Args: args} }
func PatNCMul(args ...Pattern) Pattern { return Pattern{Kind: PatNonCommProduct, Args: args} }
func PatPow(base, exp Pattern) Pattern { return Pattern{Kind: PatPower, Args: []Pattern{base, exp}} }
func PatCall(name string, args ...Pattern) Pattern {
	return Pattern{Kind: PatFunction, Name: name, Args: args}
}
func PatBind(kindName string, param, body Pattern) Pattern {
	return Pattern{Kind: PatBinder, Name: kindName, Args: []Pattern{param, body}}
}

// Match holds wildcard bindings produced by a successful Context.Match call.
type Match struct {
	Bindings    map[string]Expr
	SeqBindings map[string][]Expr
}

func (m Match) clone() Match {
	out := Match{}
	if len(m.Bindings) > 0 {
		out.Bindings = make(map[string]Expr, len(m.Bindings))
		for k, v := range m.Bindings {
			out.Bindings[k] = v
		}
	}
	if len(m.SeqBindings) > 0 {
		out.SeqBindings = make(map[string][]Expr, len(m.SeqBindings))
		for k, v := range m.SeqBindings {
			out.SeqBindings[k] = append([]Expr(nil), v...)
		}
	}
	return out
}

// Match attempts to match e against pat, returning wildcard bindings on success.
func (c *Context) Match(e Expr, pat Pattern) (Match, bool) {
	c.check(e)
	return c.match(e, pat, Match{})
}

func (c *Context) match(e Expr, pat Pattern, cur Match) (Match, bool) {
	switch pat.Kind {
	case PatExact:
		if e.Equal(pat.Expr) {
			return cur, true
		}
		return Match{}, false
	case PatWild:
		for _, pred := range pat.Preds {
			if pred != nil && !pred(c, e) {
				return Match{}, false
			}
		}
		if pat.Name != "" {
			if prev, ok := cur.Bindings[pat.Name]; ok {
				if !prev.Equal(e) {
					return Match{}, false
				}
				return cur, true
			}
			next := cur.clone()
			if next.Bindings == nil {
				next.Bindings = map[string]Expr{}
			}
			next.Bindings[pat.Name] = e
			return next, true
		}
		return cur, true
	case PatPower:
		if e.Kind() != Power || len(pat.Args) != 2 {
			return Match{}, false
		}
		m1, ok := c.match(e.n.args[0], pat.Args[0], cur)
		if !ok {
			return Match{}, false
		}
		return c.match(e.n.args[1], pat.Args[1], m1)
	case PatFunction:
		if e.Kind() != Function {
			return Match{}, false
		}
		if pat.Name != "" && e.Name() != pat.Name {
			return Match{}, false
		}
		return c.matchOrderedSeq(e.n.args, pat.Args, cur)
	case PatBinder:
		if e.Kind() != Binder || len(pat.Args) != 2 {
			return Match{}, false
		}
		if pat.Name != "" && e.Name() != pat.Name {
			return Match{}, false
		}
		m1, ok := c.match(e.n.args[0], pat.Args[0], cur)
		if !ok {
			return Match{}, false
		}
		return c.match(e.n.args[1], pat.Args[1], m1)
	case PatNonCommProduct:
		if e.Kind() != NonCommProduct {
			return Match{}, false
		}
		return c.matchOrderedSeq(e.n.args, pat.Args, cur)
	case PatSum:
		if e.Kind() != Sum {
			return Match{}, false
		}
		return c.matchCommSeq(e.n.args, pat.Args, cur)
	case PatProduct:
		if e.Kind() != Product {
			return Match{}, false
		}
		return c.matchCommSeq(e.n.args, pat.Args, cur)
	default:
		return Match{}, false
	}
}

func seqEqual(a, b []Expr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func bindSeq(cur Match, name string, vals []Expr) (Match, bool) {
	if name == "" {
		return cur, true
	}
	if prev, ok := cur.SeqBindings[name]; ok {
		if !seqEqual(prev, vals) {
			return Match{}, false
		}
		return cur, true
	}
	next := cur.clone()
	if next.SeqBindings == nil {
		next.SeqBindings = map[string][]Expr{}
	}
	next.SeqBindings[name] = append([]Expr(nil), vals...)
	return next, true
}

// matchOrderedSeq matches ordered arguments against patterns that may include
// PatSeq sequence wildcards.
func (c *Context) matchOrderedSeq(args []Expr, pats []Pattern, cur Match) (Match, bool) {
	var dfs func(ai, pi int, m Match) (Match, bool)
	dfs = func(ai, pi int, m Match) (Match, bool) {
		if pi == len(pats) {
			return m, ai == len(args)
		}
		p := pats[pi]
		if p.Kind == PatSeq {
			for take := p.MinLen; ai+take <= len(args); take++ {
				m2, ok := bindSeq(m, p.Name, args[ai:ai+take])
				if !ok {
					continue
				}
				if res, ok := dfs(ai+take, pi+1, m2); ok {
					return res, true
				}
			}
			return Match{}, false
		}
		if ai >= len(args) {
			return Match{}, false
		}
		m2, ok := c.match(args[ai], p, m)
		if !ok {
			return Match{}, false
		}
		return dfs(ai+1, pi+1, m2)
	}
	return dfs(0, 0, cur)
}

// matchCommSeq matches commutative operands (Sum or Product) against fixed
// patterns plus at most one PatSeq wildcard capturing remaining operands.
func (c *Context) matchCommSeq(args []Expr, pats []Pattern, cur Match) (Match, bool) {
	var fixed []Pattern
	var seqPat *Pattern
	for i := range pats {
		if pats[i].Kind == PatSeq {
			if seqPat != nil {
				// Multiple sequence wildcards in commutative matching are
				// handled by splitting remaining elements sequentially.
				return c.matchCommMultiSeq(args, pats, cur)
			}
			p := pats[i]
			seqPat = &p
		} else {
			fixed = append(fixed, pats[i])
		}
	}
	if seqPat == nil && len(fixed) != len(args) {
		return Match{}, false
	}
	if seqPat != nil && len(args) < len(fixed)+seqPat.MinLen {
		return Match{}, false
	}
	used := make([]bool, len(args))
	var dfs func(fi int, m Match) (Match, bool)
	dfs = func(fi int, m Match) (Match, bool) {
		if fi == len(fixed) {
			if seqPat == nil {
				return m, true
			}
			var rest []Expr
			for i, a := range args {
				if !used[i] {
					rest = append(rest, a)
				}
			}
			if len(rest) < seqPat.MinLen {
				return Match{}, false
			}
			return bindSeq(m, seqPat.Name, rest)
		}
		for i, a := range args {
			if used[i] {
				continue
			}
			m2, ok := c.match(a, fixed[fi], m)
			if !ok {
				continue
			}
			used[i] = true
			if res, ok := dfs(fi+1, m2); ok {
				return res, true
			}
			used[i] = false
		}
		return Match{}, false
	}
	return dfs(0, cur)
}

func (c *Context) matchCommMultiSeq(args []Expr, pats []Pattern, cur Match) (Match, bool) {
	var fixed []Pattern
	var seqs []Pattern
	for _, p := range pats {
		if p.Kind == PatSeq {
			seqs = append(seqs, p)
		} else {
			fixed = append(fixed, p)
		}
	}
	used := make([]bool, len(args))
	var dfs func(fi int, m Match) (Match, bool)
	dfs = func(fi int, m Match) (Match, bool) {
		if fi == len(fixed) {
			var rest []Expr
			for i, a := range args {
				if !used[i] {
					rest = append(rest, a)
				}
			}
			return c.matchOrderedSeq(rest, seqs, m)
		}
		for i, a := range args {
			if used[i] {
				continue
			}
			m2, ok := c.match(a, fixed[fi], m)
			if !ok {
				continue
			}
			used[i] = true
			if res, ok := dfs(fi+1, m2); ok {
				return res, true
			}
			used[i] = false
		}
		return Match{}, false
	}
	return dfs(0, cur)
}

// Replace performs bottom-up structural replacement of every subexpression
// matching pat using build.
func (c *Context) Replace(e Expr, pat Pattern, build func(*Context, Match) Expr) Expr {
	c.check(e)
	var visit func(Expr) Expr
	visit = func(a Expr) Expr {
		cur := a
		if len(a.n.args) > 0 {
			args := a.Args()
			for i, ch := range args {
				if a.Kind() == Binder && i == 0 {
					continue
				}
				args[i] = visit(ch)
			}
			cur = c.rebuild(a, args)
		}
		if m, ok := c.Match(cur, pat); ok {
			r := build(c, m)
			c.check(r)
			return r
		}
		return cur
	}
	return visit(e)
}

// SubstituteAll performs simultaneous structural replacement of arbitrary
// subexpressions (not only symbols). When all replacement keys are symbols,
// it delegates to capture-avoiding Substitute.
func (c *Context) SubstituteAll(e Expr, replacements map[Expr]Expr) Expr {
	c.check(e)
	allSymbols := true
	for k, v := range replacements {
		c.check(k, v)
		if k.Kind() != Symbol {
			allSymbols = false
		}
	}
	if allSymbols {
		return c.Substitute(e, replacements)
	}
	memo := map[Expr]Expr{}
	var visit func(Expr) Expr
	visit = func(a Expr) Expr {
		if r, ok := replacements[a]; ok {
			return r
		}
		if r, ok := memo[a]; ok {
			return r
		}
		if len(a.n.args) == 0 {
			return a
		}
		args := a.Args()
		for i, ch := range args {
			if a.Kind() == Binder && i == 0 {
				continue
			}
			args[i] = visit(ch)
		}
		r := c.rebuild(a, args)
		memo[a] = r
		return r
	}
	return visit(e)
}

// Substitution is a single ordered replacement step Target -> Replacement.
type Substitution struct {
	Target      Expr
	Replacement Expr
}

// SubstituteOrdered applies replacement steps sequentially in order, feeding
// the result of step i into step i+1.
func (c *Context) SubstituteOrdered(e Expr, steps []Substitution) Expr {
	c.check(e)
	cur := e
	for _, st := range steps {
		c.check(st.Target, st.Replacement)
		cur = c.SubstituteAll(cur, map[Expr]Expr{st.Target: st.Replacement})
	}
	return cur
}
