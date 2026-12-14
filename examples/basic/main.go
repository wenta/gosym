package main

import (
	"fmt"
	"gosym.dev/gosym"
	"log"
)

func main() {
	c := gosym.New()
	x := c.Symbol("x")
	e, err := c.Parse("sin(x^2)+x^3")
	if err != nil {
		log.Fatal(err)
	}
	d, err := c.Diff(e, x)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("f:", e, "\nf':", d)
	p, err := c.AsPolynomial(c.MustParse("(x+1)^5"), x)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("polynomial:", p.Expr(c, x))
	fmt.Println("interned nodes:", c.NodeCount())
}
