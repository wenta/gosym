package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"gosym.dev/gosym"
)

type cliResponse struct {
	OK          bool     `json:"ok"`
	Command     string   `json:"command,omitempty"`
	Result      string   `json:"result,omitempty"`
	Pretty      string   `json:"pretty,omitempty"`
	LaTeX       string   `json:"latex,omitempty"`
	Conditions  []string `json:"conditions,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	Error       string   `json:"error,omitempty"`
	ErrorKind   string   `json:"error_kind,omitempty"`
}

func run(args []string) error {
	return runIO(args, os.Stdin, os.Stdout)
}

func runIO(args []string, stdin io.Reader, stdout io.Writer) error {
	jsonMode := false
	if len(args) > 0 && args[0] == "--json" {
		jsonMode = true
		args = args[1:]
	}
	err := execCommand(args, jsonMode, stdin, stdout)
	if err != nil && jsonMode {
		resp := cliResponse{OK: false, Error: err.Error()}
		if len(args) > 0 {
			resp.Command = args[0]
		}
		var detail *gosym.Error
		if errors.As(err, &detail) {
			resp.ErrorKind = detail.Kind.String()
		}
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(resp)
	}
	return err
}

func writeResult(stdout io.Writer, jsonMode bool, cmd string, c *gosym.Context, r gosym.Expr, conds []gosym.Condition) error {
	if r.Kind() == gosym.Undefined {
		return fmt.Errorf("undefined result")
	}
	if !jsonMode {
		fmt.Fprintln(stdout, r)
		writeConditions(stdout, conds)
		return nil
	}
	fp, _ := c.Fingerprint(r)
	var condStrs []string
	for _, cond := range conds {
		condStrs = append(condStrs, cond.String())
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(cliResponse{
		OK:          true,
		Command:     cmd,
		Result:      r.String(),
		Pretty:      r.Pretty(),
		LaTeX:       r.LaTeX(),
		Conditions:  condStrs,
		Fingerprint: fp,
	})
}

func writeConditions(w io.Writer, conds []gosym.Condition) {
	if len(conds) == 0 {
		return
	}
	parts := make([]string, len(conds))
	for i, cond := range conds {
		parts[i] = cond.String()
	}
	fmt.Fprintln(w, "conditions:", strings.Join(parts, ", "))
}

func writeText(stdout io.Writer, jsonMode bool, cmd, text string) error {
	if !jsonMode {
		fmt.Fprintln(stdout, text)
		return nil
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(cliResponse{OK: true, Command: cmd, Result: text})
}

func execCommand(args []string, jsonMode bool, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		help := "GoSym " + gosym.Version + "\n  [--json] simplify EXPR\n  [--json] cancel EXPR\n  [--json] collect EXPR VAR\n  [--json] diff EXPR VAR\n  [--json] integrate EXPR VAR\n  [--json] grad EXPR VAR1,VAR2,...\n  [--json] expand EXPR [BUDGET]\n  [--json] substitute EXPR VAR VALUE\n  [--json] eval EXPR VAR=VALUE ...\n  [--json] poly EXPR VAR\n  [--json] gcd EXPR EXPR VAR\n  [--json] roots-q EXPR VAR\n  [--json] pretty EXPR\n  [--json] latex EXPR\n  repl\n  [--json] version"
		return writeText(stdout, jsonMode, "help", help)
	}
	if args[0] == "version" {
		return writeText(stdout, jsonMode, "version", gosym.Version)
	}
	if args[0] == "repl" {
		return runREPL(stdin, stdout)
	}
	if len(args) < 2 {
		return fmt.Errorf("expression required (see help)")
	}
	c := gosym.New()
	e, err := c.Parse(args[1])
	if err != nil {
		return err
	}
	varSymbol := func(s string) (gosym.Expr, error) {
		v, err := c.Parse(s)
		if err != nil {
			return v, err
		}
		if v.Kind() != gosym.Symbol || v.Name() != s {
			return v, fmt.Errorf("expected variable name")
		}
		return v, nil
	}
	var r gosym.Expr
	var conds []gosym.Condition
	switch args[0] {
	case "simplify":
		if len(args) != 2 {
			return fmt.Errorf("expected one expression")
		}
		res := c.Simplify(e, gosym.ModeStrict)
		r, conds = res.Expr, res.Conditions
	case "cancel":
		if len(args) != 2 {
			return fmt.Errorf("expected one expression")
		}
		res := c.Cancel(e, gosym.ModeStrict)
		r, conds = res.Expr, res.Conditions
	case "pretty":
		if len(args) != 2 {
			return fmt.Errorf("expected one expression")
		}
		return writeText(stdout, jsonMode, "pretty", e.Pretty())
	case "latex":
		if len(args) != 2 {
			return fmt.Errorf("expected one expression")
		}
		return writeText(stdout, jsonMode, "latex", e.LaTeX())
	case "collect":
		if len(args) != 3 {
			return fmt.Errorf("expected expression and variable")
		}
		x, er := varSymbol(args[2])
		if er != nil {
			return er
		}
		r = c.Collect(e, x)
	case "diff", "integrate", "poly", "roots-q":
		if len(args) != 3 {
			return fmt.Errorf("expected expression and variable")
		}
		x, er := varSymbol(args[2])
		if er != nil {
			return er
		}
		switch args[0] {
		case "diff":
			r, err = c.Diff(e, x)
		case "integrate":
			res, er := c.Integrate(e, x)
			if er != nil {
				return er
			}
			r, conds = res.Expr, res.Conditions
		default:
			p, er := c.AsPolynomial(e, x)
			if er != nil {
				return er
			}
			if args[0] == "poly" {
				r = p.Expr(c, x)
			} else {
				roots, er := p.RationalRootsLowDegree()
				if er != nil {
					return er
				}
				s := []string{}
				for _, v := range roots {
					s = append(s, v.RatString())
				}
				return writeText(stdout, jsonMode, "roots-q", "{"+strings.Join(s, ", ")+"}")
			}
		}
	case "grad":
		if len(args) != 3 {
			return fmt.Errorf("expected expression and comma-separated variables")
		}
		names := strings.Split(args[2], ",")
		vars := make([]gosym.Expr, len(names))
		for i, name := range names {
			v, er := varSymbol(strings.TrimSpace(name))
			if er != nil {
				return er
			}
			vars[i] = v
		}
		g, er := c.Gradient(e, vars)
		if er != nil {
			return er
		}
		parts := make([]string, len(g))
		for i, item := range g {
			parts[i] = item.String()
		}
		return writeText(stdout, jsonMode, "grad", "["+strings.Join(parts, ", ")+"]")
	case "expand":
		budget := 10000
		if len(args) > 3 {
			return fmt.Errorf("too many arguments")
		}
		if len(args) == 3 {
			budget, err = strconv.Atoi(args[2])
			if err != nil {
				return err
			}
		}
		r, err = c.Expand(e, budget)
	case "substitute":
		if len(args) != 4 {
			return fmt.Errorf("expected expression, variable, value")
		}
		x, er := varSymbol(args[2])
		if er != nil {
			return er
		}
		v, er := c.Parse(args[3])
		if er != nil {
			return er
		}
		r = c.Substitute(e, map[gosym.Expr]gosym.Expr{x: v})
	case "eval":
		values := map[string]float64{}
		for _, s := range args[2:] {
			k, v, ok := strings.Cut(s, "=")
			if !ok {
				return fmt.Errorf("expected VAR=VALUE")
			}
			n, er := strconv.ParseFloat(v, 64)
			if er != nil {
				return er
			}
			values[k] = n
		}
		n, er := c.EvalFloat(e, values)
		if er != nil {
			return er
		}
		return writeText(stdout, jsonMode, "eval", strconv.FormatFloat(n, 'g', -1, 64))
	case "gcd":
		if len(args) != 4 {
			return fmt.Errorf("expected two expressions and variable")
		}
		f, er := c.Parse(args[2])
		if er != nil {
			return er
		}
		x, er := varSymbol(args[3])
		if er != nil {
			return er
		}
		p, er := c.AsPolynomial(e, x)
		if er != nil {
			return er
		}
		q, er := c.AsPolynomial(f, x)
		if er != nil {
			return er
		}
		r = p.GCD(q).Expr(c, x)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		return err
	}
	return writeResult(stdout, jsonMode, args[0], c, r, conds)
}

func runREPL(r io.Reader, w io.Writer) error {
	c := gosym.New()
	sc := bufio.NewScanner(r)
	fmt.Fprintf(w, "GoSym %s REPL (:help for commands, :quit to exit)\n", gosym.Version)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if line == ":quit" || line == ":exit" {
			return nil
		}
		if line == ":help" {
			fmt.Fprintln(w, "Commands: EXPR | :pretty EXPR | :latex EXPR | :diff VAR EXPR | :integrate VAR EXPR | :simplify EXPR | :quit")
			continue
		}
		switch {
		case strings.HasPrefix(line, ":pretty "):
			e, err := c.Parse(strings.TrimSpace(strings.TrimPrefix(line, ":pretty ")))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			fmt.Fprintln(w, e.Pretty())
		case strings.HasPrefix(line, ":latex "):
			e, err := c.Parse(strings.TrimSpace(strings.TrimPrefix(line, ":latex ")))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			fmt.Fprintln(w, e.LaTeX())
		case strings.HasPrefix(line, ":simplify "):
			e, err := c.Parse(strings.TrimSpace(strings.TrimPrefix(line, ":simplify ")))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			res := c.Simplify(e, gosym.ModeStrict)
			fmt.Fprintln(w, res.Expr)
			writeConditions(w, res.Conditions)
		case strings.HasPrefix(line, ":diff "):
			rest := strings.TrimSpace(strings.TrimPrefix(line, ":diff "))
			vName, exprStr, ok := strings.Cut(rest, " ")
			if !ok {
				fmt.Fprintln(w, "error: usage :diff VAR EXPR")
				continue
			}
			e, err := c.Parse(strings.TrimSpace(exprStr))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			d, err := c.Diff(e, c.Symbol(vName))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			fmt.Fprintln(w, d)
		case strings.HasPrefix(line, ":integrate "):
			rest := strings.TrimSpace(strings.TrimPrefix(line, ":integrate "))
			vName, exprStr, ok := strings.Cut(rest, " ")
			if !ok {
				fmt.Fprintln(w, "error: usage :integrate VAR EXPR")
				continue
			}
			e, err := c.Parse(strings.TrimSpace(exprStr))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			res, err := c.Integrate(e, c.Symbol(vName))
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			fmt.Fprintln(w, res.Expr)
			writeConditions(w, res.Conditions)
		default:
			e, err := c.Parse(line)
			if err != nil {
				fmt.Fprintln(w, "error:", err)
				continue
			}
			fmt.Fprintln(w, e)
		}
	}
	return sc.Err()
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gosym:", err)
		os.Exit(1)
	}
}
