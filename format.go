package gosym

import (
	"math/big"
	"strings"
)

// Pretty renders e in human-readable Unicode mathematical notation.
// Pretty output is intended for display, not as canonical parser input.
func (e Expr) Pretty() string {
	if e.n == nil {
		return "<invalid>"
	}
	return formatPretty(e)
}

func formatPretty(e Expr) string {
	n := e.n
	switch n.kind {
	case Number:
		if n.intVal != nil {
			return n.intVal.String()
		}
		return n.rat.RatString()
	case Symbol:
		return n.name
	case Constant:
		switch n.name {
		case ConstPi:
			return "π"
		case ConstE:
			return "e"
		case ConstI:
			return "i"
		case ConstInfinity:
			return "∞"
		case ConstNegInfinity:
			return "-∞"
		case ConstComplexInfinity:
			return "zoo"
		default:
			return n.name
		}
	case Undefined:
		return "undefined"
	case Sum:
		var b strings.Builder
		for i, a := range n.args {
			neg, pos := splitNegTerm(a)
			if i == 0 {
				if neg {
					b.WriteString("-")
					b.WriteString(formatPretty(pos))
				} else {
					b.WriteString(formatPretty(a))
				}
				continue
			}
			if neg {
				b.WriteString(" - ")
				b.WriteString(formatPretty(pos))
			} else {
				b.WriteString(" + ")
				b.WriteString(formatPretty(a))
			}
		}
		return b.String()
	case Product:
		var b strings.Builder
		start := 0
		if n.args[0].Kind() == Number && isNum(n.args[0], -1) && len(n.args) > 1 {
			b.WriteString("-")
			start = 1
		}
		for i := start; i < len(n.args); i++ {
			if i > start {
				b.WriteString("·")
			}
			part := formatPretty(n.args[i])
			if n.args[i].Kind() == Sum {
				part = "(" + part + ")"
			}
			b.WriteString(part)
		}
		return b.String()
	case NonCommProduct:
		parts := make([]string, len(n.args))
		for i, a := range n.args {
			parts[i] = formatPretty(a)
			if a.Kind() == Sum {
				parts[i] = "(" + parts[i] + ")"
			}
		}
		return strings.Join(parts, " ⊗ ")
	case Power:
		base, exp := n.args[0], n.args[1]
		if exp.Kind() == Number && !exp.IsInteger() && exp.n.rat.Cmp(big.NewRat(1, 2)) == 0 {
			bs := formatPretty(base)
			if base.Kind() == Symbol || (base.Kind() == Number && base.IsInteger() && base.n.intVal.Sign() >= 0) || base.Kind() == Constant {
				return "√" + bs
			}
			return "√(" + bs + ")"
		}
		bs := formatPretty(base)
		if !isAtomicPowerOperand(base) {
			bs = "(" + bs + ")"
		}
		if iv, ok := exp.Int64(); ok && iv >= 2 && iv <= 9 {
			return bs + unicodeSuperscript(iv)
		}
		es := formatPretty(exp)
		if !isAtomicPowerOperand(exp) {
			es = "(" + es + ")"
		}
		return bs + "^" + es
	case Function:
		if n.name == "Derivative" && (len(n.args) == 2 || len(n.args) == 3) {
			if len(n.args) == 2 {
				return "d/d" + formatPretty(n.args[1]) + "(" + formatPretty(n.args[0]) + ")"
			}
			return "d^" + formatPretty(n.args[2]) + "/d" + formatPretty(n.args[1]) + "^" + formatPretty(n.args[2]) + "(" + formatPretty(n.args[0]) + ")"
		}
		if n.name == "abs" && len(n.args) == 1 {
			return "|" + formatPretty(n.args[0]) + "|"
		}
		parts := make([]string, len(n.args))
		for i, a := range n.args {
			parts[i] = formatPretty(a)
		}
		return n.name + "(" + strings.Join(parts, ", ") + ")"
	case Binder:
		if n.name == "lambda" {
			return "λ" + formatPretty(n.args[0]) + ". " + formatPretty(n.args[1])
		}
		return n.name + "(" + formatPretty(n.args[0]) + ", " + formatPretty(n.args[1]) + ")"
	default:
		return e.String()
	}
}

func unicodeSuperscript(d int64) string {
	switch d {
	case 2:
		return "²"
	case 3:
		return "³"
	case 4:
		return "⁴"
	case 5:
		return "⁵"
	case 6:
		return "⁶"
	case 7:
		return "⁷"
	case 8:
		return "⁸"
	case 9:
		return "⁹"
	default:
		return ""
	}
}

func splitNegTerm(e Expr) (bool, Expr) {
	if e.Kind() == Number && e.n.numSign() < 0 {
		return true, e.n.owner.Neg(e)
	}
	if e.Kind() == Product && e.n.args[0].Kind() == Number && e.n.args[0].n.numSign() < 0 {
		return true, e.n.owner.Neg(e)
	}
	return false, e
}

// LaTeX renders e as a LaTeX math expression (without surrounding $ delimiters).
func (e Expr) LaTeX() string {
	if e.n == nil {
		return `\mathrm{invalid}`
	}
	return formatLaTeX(e)
}

func formatLaTeX(e Expr) string {
	n := e.n
	switch n.kind {
	case Number:
		if n.intVal != nil {
			return n.intVal.String()
		}
		num := n.rat.Num()
		den := n.rat.Denom()
		if num.Sign() < 0 {
			return `-\frac{` + new(big.Int).Abs(num).String() + `}{` + den.String() + `}`
		}
		return `\frac{` + num.String() + `}{` + den.String() + `}`
	case Symbol:
		return formatLaTeXName(n.name, true)
	case Constant:
		switch n.name {
		case ConstPi:
			return `\pi`
		case ConstE:
			return `e`
		case ConstI:
			return `i`
		case ConstInfinity:
			return `\infty`
		case ConstNegInfinity:
			return `-\infty`
		case ConstComplexInfinity:
			return `\tilde{\infty}`
		default:
			return formatLaTeXName(n.name, true)
		}
	case Undefined:
		return `\mathrm{undefined}`
	case Sum:
		var b strings.Builder
		for i, a := range n.args {
			neg, pos := splitNegTerm(a)
			if i == 0 {
				if neg {
					b.WriteString("-")
					b.WriteString(formatLaTeX(pos))
				} else {
					b.WriteString(formatLaTeX(a))
				}
				continue
			}
			if neg {
				b.WriteString(" - ")
				b.WriteString(formatLaTeX(pos))
			} else {
				b.WriteString(" + ")
				b.WriteString(formatLaTeX(a))
			}
		}
		return b.String()
	case Product:
		num, den := splitFraction(n.owner, e)
		if !isNum(den, 1) {
			if neg, pos := splitNegTerm(num); neg {
				return `-\frac{` + formatLaTeX(pos) + `}{` + formatLaTeX(den) + `}`
			}
			return `\frac{` + formatLaTeX(num) + `}{` + formatLaTeX(den) + `}`
		}
		var b strings.Builder
		start := 0
		if n.args[0].Kind() == Number && isNum(n.args[0], -1) && len(n.args) > 1 {
			b.WriteString("-")
			start = 1
		}
		for i := start; i < len(n.args); i++ {
			if i > start {
				b.WriteString(` \cdot `)
			}
			part := formatLaTeX(n.args[i])
			if n.args[i].Kind() == Sum {
				part = `\left(` + part + `\right)`
			}
			b.WriteString(part)
		}
		return b.String()
	case NonCommProduct:
		parts := make([]string, len(n.args))
		for i, a := range n.args {
			parts[i] = formatLaTeX(a)
			if a.Kind() == Sum {
				parts[i] = `\left(` + parts[i] + `\right)`
			}
		}
		return strings.Join(parts, ` \otimes `)
	case Power:
		base, exp := n.args[0], n.args[1]
		if exp.Kind() == Number && !exp.IsInteger() && exp.n.rat.Cmp(big.NewRat(1, 2)) == 0 {
			return `\sqrt{` + formatLaTeX(base) + `}`
		}
		if exp.IsInteger() && exp.n.intVal.Sign() < 0 {
			posExp := new(big.Int).Neg(exp.n.intVal)
			den := n.owner.Pow(base, n.owner.BigInt(posExp))
			return `\frac{1}{` + formatLaTeX(den) + `}`
		}
		bs := formatLaTeX(base)
		if !isAtomicPowerOperand(base) {
			bs = `\left(` + bs + `\right)`
		}
		return bs + `^{` + formatLaTeX(exp) + `}`
	case Function:
		if n.name == "Derivative" && (len(n.args) == 2 || len(n.args) == 3) {
			if len(n.args) == 2 {
				return `\frac{d}{d` + formatLaTeX(n.args[1]) + `}\left(` + formatLaTeX(n.args[0]) + `\right)`
			}
			ord := formatLaTeX(n.args[2])
			return `\frac{d^{` + ord + `}}{d` + formatLaTeX(n.args[1]) + `^{` + ord + `}}\left(` + formatLaTeX(n.args[0]) + `\right)`
		}
		if len(n.args) == 1 {
			u := formatLaTeX(n.args[0])
			switch n.name {
			case "abs":
				return `\left|` + u + `\right|`
			case "exp":
				return `e^{` + u + `}`
			case "log":
				return `\ln\left(` + u + `\right)`
			case "sin", "cos", "tan", "sinh", "cosh", "tanh":
				return `\` + n.name + `\left(` + u + `\right)`
			case "asin":
				return `\arcsin\left(` + u + `\right)`
			case "acos":
				return `\arccos\left(` + u + `\right)`
			case "atan":
				return `\arctan\left(` + u + `\right)`
			}
		}
		parts := make([]string, len(n.args))
		for i, a := range n.args {
			parts[i] = formatLaTeX(a)
		}
		return `\operatorname{` + escapeLaTeXName(n.name) + `}\left(` + strings.Join(parts, `, `) + `\right)`
	case Binder:
		if n.name == "lambda" {
			return `\lambda ` + formatLaTeX(n.args[0]) + `.\, ` + formatLaTeX(n.args[1])
		}
		return `\operatorname{` + escapeLaTeXName(n.name) + `}\left(` + formatLaTeX(n.args[0]) + `, ` + formatLaTeX(n.args[1]) + `\right)`
	default:
		return e.String()
	}
}

func escapeLaTeXName(name string) string {
	return strings.ReplaceAll(name, "_", `\_`)
}

func formatLaTeXName(name string, preserveSimple bool) string {
	if preserveSimple && !strings.ContainsRune(name, '_') {
		return name
	}
	return `\mathrm{` + escapeLaTeXName(name) + `}`
}
