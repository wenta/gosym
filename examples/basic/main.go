package main

import (
	"fmt"
	"log"

	"gosym.dev/gosym"
)

func main() {
	c := gosym.New()
	x, err := c.SymbolWith("x", gosym.Is(gosym.PropPositive))
	if err != nil {
		log.Fatal(err)
	}
	e, err := c.Parse("sin(x^2) + x^3")
	if err != nil {
		log.Fatal(err)
	}
	d, err := c.Diff(e, x)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("f:      ", e.Pretty())
	fmt.Println("LaTeX:  ", e.LaTeX())
	fmt.Println("f':     ", d.Pretty())

	integ, err := c.Integrate(c.MustParse("3*x^2 + cos(2*x)"), x)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("∫:      ", integ.Expr.Pretty())

	p, err := c.AsPolynomial(c.MustParse("(x+1)^5"), x)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("poly:   ", p.Expr(c, x))
	fp, _ := c.Fingerprint(e)
	fmt.Println("fp:     ", fp)
	fmt.Println("nodes:  ", c.NodeCount())
}
