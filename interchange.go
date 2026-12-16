package gosym

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
)

const (
	// InterchangeFormat identifies GoSym's canonical DAG JSON document format.
	InterchangeFormat = "gosym-dag"
	// InterchangeVersion is the current schema version for DAG JSON interchange.
	InterchangeVersion = 1
	// MaxInterchangeBytes caps serialized DAG JSON accepted by UnmarshalDAG.
	MaxInterchangeBytes = 4 << 20 // 4 MiB
	// MaxInterchangeNodes caps the node table size accepted by UnmarshalDAG.
	MaxInterchangeNodes = 65536
)

type dagDocument struct {
	Format  string    `json:"format"`
	Version int       `json:"version"`
	Root    int       `json:"root"`
	Nodes   []dagNode `json:"nodes"`
}

type dagNode struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	Num  string `json:"num,omitempty"`
	Den  string `json:"den,omitempty"`
	Args []int  `json:"args,omitempty"`
}

// MarshalDAG encodes e into a versioned, deterministic DAG JSON document.
// Shared subexpressions are emitted once in canonical post-order, independent
// of context-local node IDs or construction order.
func (c *Context) MarshalDAG(e Expr) ([]byte, error) {
	return c.MarshalDAGContext(context.Background(), e, Budget{})
}

// MarshalDAGContext encodes e into deterministic DAG JSON while honoring ctx
// cancellation and per-operation resource budgets.
func (c *Context) MarshalDAGContext(ctx context.Context, e Expr, budget Budget) ([]byte, error) {
	c.check(e)
	bs, err := newBudgetState(ctx, c, "marshal dag", budget)
	if err != nil {
		return nil, err
	}
	index := map[Expr]int{}
	var nodes []dagNode
	var emit func(Expr, int) (int, error)
	emit = func(a Expr, depth int) (int, error) {
		if err := bs.checkDepth(depth); err != nil {
			return -1, err
		}
		if idx, ok := index[a]; ok {
			return idx, nil
		}
		if err := bs.visitNode(); err != nil {
			return -1, err
		}
		if err := bs.consumeWork(1); err != nil {
			return -1, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return -1, err
		}
		var args []int
		if len(a.n.args) > 0 {
			args = make([]int, len(a.n.args))
			for i, child := range a.n.args {
				ci, err := emit(child, depth+1)
				if err != nil {
					return -1, err
				}
				args[i] = ci
			}
		}
		var dn dagNode
		switch a.Kind() {
		case Number:
			if a.n.intVal != nil {
				dn = dagNode{
					Kind: "number",
					Num:  a.n.intVal.String(),
					Den:  "1",
				}
			} else {
				dn = dagNode{
					Kind: "number",
					Num:  a.n.rat.Num().String(),
					Den:  a.n.rat.Denom().String(),
				}
			}
		case Symbol:
			dn = dagNode{Kind: "symbol", Name: a.n.name}
		case Constant:
			dn = dagNode{Kind: "constant", Name: a.n.name}
		case Sum:
			dn = dagNode{Kind: "sum", Args: args}
		case Product:
			dn = dagNode{Kind: "product", Args: args}
		case Power:
			dn = dagNode{Kind: "power", Args: args}
		case Function:
			dn = dagNode{Kind: "function", Name: a.n.name, Args: args}
		case Binder:
			dn = dagNode{Kind: "binder", Name: a.n.name, Args: args}
		case NonCommProduct:
			dn = dagNode{Kind: "noncomm_product", Args: args}
		case Undefined:
			dn = dagNode{Kind: "undefined"}
		default:
			return -1, newError(ErrorMalformed, "marshal dag", "invalid expression kind")
		}
		idx := len(nodes)
		nodes = append(nodes, dn)
		index[a] = idx
		return idx, nil
	}
	root, err := emit(e, 1)
	if err != nil {
		return nil, err
	}
	doc := dagDocument{
		Format:  InterchangeFormat,
		Version: InterchangeVersion,
		Root:    root,
		Nodes:   nodes,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, errorf(ErrorMalformed, "marshal dag", "json encode failed: %v", err)
	}
	out := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	return append([]byte(nil), out...), nil
}

// Fingerprint returns a versioned, deterministic SHA-256 fingerprint of e's
// canonical DAG representation. Equal expressions in different contexts
// produce identical fingerprints.
func (c *Context) Fingerprint(e Expr) (string, error) {
	return c.FingerprintContext(context.Background(), e, Budget{})
}

// FingerprintContext computes a versioned DAG fingerprint while honoring ctx
// cancellation and per-operation resource budgets.
func (c *Context) FingerprintContext(ctx context.Context, e Expr, budget Budget) (string, error) {
	data, err := c.MarshalDAGContext(ctx, e, budget)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "gosym-dag-v1:" + hex.EncodeToString(sum[:]), nil
}

// UnmarshalDAG validates a versioned DAG JSON document and imports its root
// expression into c with full canonicalization and interning.
func (c *Context) UnmarshalDAG(data []byte) (Expr, error) {
	return c.UnmarshalDAGContext(context.Background(), data, Budget{})
}

// UnmarshalDAGContext validates and imports a DAG JSON document while honoring
// ctx cancellation and per-operation resource budgets.
func (c *Context) UnmarshalDAGContext(ctx context.Context, data []byte, budget Budget) (Expr, error) {
	bs, err := newBudgetState(ctx, c, "unmarshal dag", budget)
	if err != nil {
		return Expr{}, err
	}
	if len(data) == 0 {
		return Expr{}, newError(ErrorMalformed, "unmarshal dag", "empty input")
	}
	if len(data) > MaxInterchangeBytes {
		return Expr{}, errorf(ErrorBudgetExceeded, "unmarshal dag", "input exceeds %d bytes", MaxInterchangeBytes)
	}
	var doc dagDocument
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "invalid json: %v", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return Expr{}, newError(ErrorMalformed, "unmarshal dag", "unexpected trailing data")
	}
	if doc.Format != InterchangeFormat {
		return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "unsupported format %q", doc.Format)
	}
	if doc.Version != InterchangeVersion {
		return Expr{}, errorf(ErrorUnsupported, "unmarshal dag", "unsupported version %d", doc.Version)
	}
	if len(doc.Nodes) == 0 {
		return Expr{}, newError(ErrorMalformed, "unmarshal dag", "node list must not be empty")
	}
	if len(doc.Nodes) > MaxInterchangeNodes {
		return Expr{}, errorf(ErrorBudgetExceeded, "unmarshal dag", "node count exceeds %d", MaxInterchangeNodes)
	}
	if doc.Root < 0 || doc.Root >= len(doc.Nodes) {
		return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "root index %d out of range", doc.Root)
	}

	// Validate every node's schema before building so malformed unreachable nodes
	// are not silently ignored.
	for i, n := range doc.Nodes {
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if err := validateDAGNode(n, len(doc.Nodes), i); err != nil {
			return Expr{}, err
		}
	}

	// 3-color DFS from root detects cycles and builds canonical expressions.
	const (
		unvisited uint8 = 0
		visiting  uint8 = 1
		visited   uint8 = 2
	)
	state := make([]uint8, len(doc.Nodes))
	built := make([]Expr, len(doc.Nodes))
	var build func(int, int) (Expr, error)
	build = func(idx, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		switch state[idx] {
		case visited:
			return built[idx], nil
		case visiting:
			return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "cycle detected at node %d", idx)
		}
		state[idx] = visiting
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		n := doc.Nodes[idx]
		var args []Expr
		if len(n.Args) > 0 {
			args = make([]Expr, len(n.Args))
			for i, childIdx := range n.Args {
				ce, err := build(childIdx, depth+1)
				if err != nil {
					return Expr{}, err
				}
				args[i] = ce
			}
		}
		var e Expr
		switch n.Kind {
		case "number":
			num, ok := new(big.Int).SetString(n.Num, 10)
			if !ok {
				return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "invalid numerator at node %d", idx)
			}
			den, ok := new(big.Int).SetString(n.Den, 10)
			if !ok || den.Sign() <= 0 {
				return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "invalid denominator at node %d", idx)
			}
			r := new(big.Rat).SetFrac(num, den)
			if err := bs.checkRatBits(r); err != nil {
				return Expr{}, err
			}
			e = c.Rat(r)
		case "symbol":
			e = c.Symbol(n.Name)
		case "constant":
			switch n.Name {
			case ConstPi:
				e = c.Pi()
			case ConstE:
				e = c.E()
			case ConstI:
				e = c.I()
			case ConstInfinity:
				e = c.Infinity()
			case ConstNegInfinity:
				e = c.NegInfinity()
			case ConstComplexInfinity:
				e = c.ComplexInfinity()
			default:
				return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "unknown constant %q at node %d", n.Name, idx)
			}
		case "undefined":
			e = c.Undefined()
		case "sum":
			e = c.Add(args...)
		case "product":
			e = c.Mul(args...)
		case "power":
			e = c.Pow(args[0], args[1])
		case "function":
			e = c.Call(n.Name, args...)
		case "binder":
			if args[0].Kind() != Symbol {
				return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "binder param at node %d must be a symbol", idx)
			}
			e = c.Bind(n.Name, args[0], args[1])
		case "noncomm_product":
			e = c.NonCommMul(args...)
		default:
			return Expr{}, errorf(ErrorMalformed, "unmarshal dag", "unknown node kind %q at node %d", n.Kind, idx)
		}
		if err := bs.checkExprBits(e); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		state[idx] = visited
		built[idx] = e
		return e, nil
	}
	return build(doc.Root, 1)
}

func validateDAGNode(n dagNode, total, idx int) error {
	for _, a := range n.Args {
		if a < 0 || a >= total {
			return errorf(ErrorMalformed, "unmarshal dag", "node %d child index %d out of range", idx, a)
		}
	}
	switch n.Kind {
	case "number":
		if n.Name != "" || len(n.Args) != 0 || n.Num == "" || n.Den == "" {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid number fields at node %d", idx)
		}
	case "symbol":
		if !validSymbolName(n.Name) || n.Num != "" || n.Den != "" || len(n.Args) != 0 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid symbol fields at node %d", idx)
		}
	case "constant":
		if !validConstantName(n.Name) || n.Num != "" || n.Den != "" || len(n.Args) != 0 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid constant fields at node %d", idx)
		}
	case "undefined":
		if n.Name != "" || n.Num != "" || n.Den != "" || len(n.Args) != 0 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid undefined fields at node %d", idx)
		}
	case "sum", "product":
		if n.Name != "" || n.Num != "" || n.Den != "" || len(n.Args) == 0 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid %s fields at node %d", n.Kind, idx)
		}
	case "power":
		if n.Name != "" || n.Num != "" || n.Den != "" || len(n.Args) != 2 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid power fields at node %d", idx)
		}
	case "function":
		if !validName(n.Name) || n.Num != "" || n.Den != "" {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid function fields at node %d", idx)
		}
	case "binder":
		if !validName(n.Name) || n.Num != "" || n.Den != "" || len(n.Args) != 2 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid binder fields at node %d", idx)
		}
	case "noncomm_product":
		if n.Name != "" || n.Num != "" || n.Den != "" || len(n.Args) == 0 {
			return errorf(ErrorMalformed, "unmarshal dag", "invalid noncomm_product fields at node %d", idx)
		}
	default:
		return errorf(ErrorMalformed, "unmarshal dag", "unknown node kind %q at node %d", n.Kind, idx)
	}
	return nil
}

// Import copies an expression from another Context into c, preserving DAG
// sharing and canonical interning. If e already belongs to c, Import returns e.
func (c *Context) Import(e Expr) (Expr, error) {
	return c.ImportContext(context.Background(), e, Budget{})
}

// ImportContext copies an expression into c while honoring ctx cancellation
// and per-operation resource budgets.
func (c *Context) ImportContext(ctx context.Context, e Expr, budget Budget) (Expr, error) {
	if e.n == nil {
		return Expr{}, newError(ErrorMalformed, "import", "invalid expression")
	}
	bs, err := newBudgetState(ctx, c, "import", budget)
	if err != nil {
		return Expr{}, err
	}
	if e.n.owner == c {
		return e, nil
	}
	memo := map[Expr]Expr{}
	var copyNode func(Expr, int) (Expr, error)
	copyNode = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if r, ok := memo[a]; ok {
			return r, nil
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return Expr{}, err
		}
		var args []Expr
		if len(a.n.args) > 0 {
			args = make([]Expr, len(a.n.args))
			for i, child := range a.n.args {
				ce, err := copyNode(child, depth+1)
				if err != nil {
					return Expr{}, err
				}
				args[i] = ce
			}
		}
		var r Expr
		switch a.Kind() {
		case Number:
			if a.n.intVal != nil {
				r = c.BigInt(a.n.intVal)
			} else {
				r = c.Rat(a.n.rat)
			}
		case Symbol:
			r = c.Symbol(a.n.name)
		case Constant:
			r = c.intern(Constant, a.n.name, nil, nil, nil)
		case Undefined:
			r = c.Undefined()
		case Sum:
			r = c.Add(args...)
		case Product:
			r = c.Mul(args...)
		case Power:
			r = c.Pow(args[0], args[1])
		case Function:
			r = c.Call(a.n.name, args...)
		case Binder:
			r = c.Bind(a.n.name, args[0], args[1])
		case NonCommProduct:
			r = c.NonCommMul(args...)
		default:
			return Expr{}, newError(ErrorMalformed, "import", "invalid expression kind")
		}
		if err := bs.checkExprBits(r); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		memo[a] = r
		return r, nil
	}
	return copyNode(e, 1)
}
