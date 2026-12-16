package gosym

import (
	"context"
	"errors"
	"math/big"
	"time"
)

// Budget bounds resources consumed by a single GoSym operation. Zero fields
// leave the corresponding limit unset beyond the kernel's built-in safety caps.
type Budget struct {
	MaxNodes int           // maximum DAG nodes visited or created during the operation
	MaxDepth int           // maximum recursion or expression depth
	MaxBits  int           // maximum numerator/denominator bit length encountered or produced
	MaxWork  int           // maximum work units (steps, term pairs, polynomial steps)
	Deadline time.Time     // optional absolute deadline
	Timeout  time.Duration // optional relative timeout from operation start
}

type budgetState struct {
	ctx        context.Context
	op         string
	owner      *Context
	startNodes int
	budget     Budget
	deadline   time.Time
	work       int
	visited    int
}

func newBudgetState(ctx context.Context, owner *Context, op string, b Budget) (*budgetState, error) {
	if b.MaxNodes < 0 || b.MaxDepth < 0 || b.MaxBits < 0 || b.MaxWork < 0 || b.Timeout < 0 {
		return nil, newError(ErrorMalformed, op, "budget limits must not be negative")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	dl := b.Deadline
	if b.Timeout > 0 {
		t := time.Now().Add(b.Timeout)
		if dl.IsZero() || t.Before(dl) {
			dl = t
		}
	}
	if ctxDL, ok := ctx.Deadline(); ok {
		if dl.IsZero() || ctxDL.Before(dl) {
			dl = ctxDL
		}
	}
	startNodes := 0
	if owner != nil {
		startNodes = owner.NodeCount()
	}
	s := &budgetState{
		ctx:        ctx,
		op:         op,
		owner:      owner,
		startNodes: startNodes,
		budget:     b,
		deadline:   dl,
	}
	if err := s.checkContext(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *budgetState) checkContext() error {
	if err := s.ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return &Error{Kind: ErrorBudgetExceeded, Op: s.op, Message: "deadline exceeded", Cause: err}
		}
		return &Error{Kind: ErrorCanceled, Op: s.op, Message: "operation canceled", Cause: err}
	}
	if !s.deadline.IsZero() && time.Now().After(s.deadline) {
		return &Error{Kind: ErrorBudgetExceeded, Op: s.op, Message: "deadline exceeded", Cause: context.DeadlineExceeded}
	}
	return nil
}

func (s *budgetState) checkDepth(depth int) error {
	if s.budget.MaxDepth > 0 && depth > s.budget.MaxDepth {
		return errorf(ErrorBudgetExceeded, s.op, "depth budget %d exceeded", s.budget.MaxDepth)
	}
	return nil
}

func (s *budgetState) consumeWork(units int) error {
	if err := s.checkContext(); err != nil {
		return err
	}
	if units <= 0 {
		return nil
	}
	if s.budget.MaxWork > 0 {
		if units > s.budget.MaxWork-s.work {
			return errorf(ErrorBudgetExceeded, s.op, "work budget %d exceeded", s.budget.MaxWork)
		}
	}
	s.work += units
	return nil
}

func (s *budgetState) checkNodes() error {
	if s.budget.MaxNodes > 0 && s.owner != nil {
		if s.owner.NodeCount()-s.startNodes > s.budget.MaxNodes {
			return errorf(ErrorBudgetExceeded, s.op, "node budget %d exceeded", s.budget.MaxNodes)
		}
	}
	return nil
}

func (s *budgetState) visitNode() error {
	if err := s.checkContext(); err != nil {
		return err
	}
	s.visited++
	if s.budget.MaxNodes > 0 && s.visited > s.budget.MaxNodes {
		return errorf(ErrorBudgetExceeded, s.op, "node budget %d exceeded", s.budget.MaxNodes)
	}
	return s.checkNodes()
}

func (s *budgetState) checkRatBits(r *big.Rat) error {
	if s.budget.MaxBits <= 0 || r == nil {
		return nil
	}
	if max(r.Num().BitLen(), r.Denom().BitLen()) > s.budget.MaxBits {
		return errorf(ErrorBudgetExceeded, s.op, "bit budget %d exceeded", s.budget.MaxBits)
	}
	return nil
}

func (s *budgetState) checkExprBits(e Expr) error {
	if s.budget.MaxBits <= 0 || e.Kind() != Number {
		return nil
	}
	if e.n.numBitLen() > s.budget.MaxBits {
		return errorf(ErrorBudgetExceeded, s.op, "bit budget %d exceeded", s.budget.MaxBits)
	}
	return nil
}

func (s *budgetState) checkPolyBits(p Polynomial) error {
	if s.budget.MaxBits <= 0 {
		return nil
	}
	for _, c := range p.coeff {
		if err := s.checkRatBits(c); err != nil {
			return err
		}
	}
	return nil
}
