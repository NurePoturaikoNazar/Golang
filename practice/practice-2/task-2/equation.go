package main

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

type Equation interface {
	F(x float64) float64
	DF(x float64) float64
}

type LogQuadratic struct{}

// F обчислює 0.1*x^2 - x*ln(x).
func (*LogQuadratic) F(x float64) float64 {
	return 0.1*x*x - x*math.Log(x)
}

// DF обчислює похідну 0.2*x - ln(x) - 1.
func (*LogQuadratic) DF(x float64) float64 {
	return 0.2*x - math.Log(x) - 1.0
}

func Newton(eq Equation, x0, eps float64, maxIter int) (float64, error) {
	if eq == nil {
		return 0, errors.New("рівняння не задано")
	}
	if v := reflect.ValueOf(eq); v.Kind() == reflect.Ptr && v.IsNil() {
		return 0, errors.New("передано нульовий покажчик на рівняння")
	}
	if math.IsNaN(x0) || math.IsInf(x0, 0) {
		return 0, errors.New("некоректне початкове наближення")
	}
	if eps <= 0 || math.IsNaN(eps) || math.IsInf(eps, 0) {
		return 0, errors.New("точність має бути додатним скінченним числом")
	}
	if maxIter <= 0 {
		return 0, errors.New("кількість ітерацій має бути додатною")
	}

	x := x0
	for range maxIter {
		fx := eq.F(x)
		dfx := eq.DF(x)
		if math.IsNaN(fx) || math.IsInf(fx, 0) ||
			math.IsNaN(dfx) || math.IsInf(dfx, 0) {
			return 0, errors.New("функція не визначена в точці")
		}
		if math.Abs(dfx) < 1e-12 {
			return 0, errors.New("похідна близька до нуля")
		}

		next := x - fx/dfx
		if math.IsNaN(next) || math.IsInf(next, 0) {
			return 0, errors.New("числове переповнення")
		}
		if math.Abs(next-x) < eps {
			return next, nil
		}
		x = next
	}
	return x, errors.New("метод не збігся")
}

func runEquationDemo() error {
	eq := &LogQuadratic{}
	root, err := Newton(eq, 2.0, 1e-6, 100)
	if err != nil {
		return err
	}
	fmt.Printf("x = %.4f, F(x) = %.6f\n", root, eq.F(root))

	if _, err := Newton(nil, 2.0, 1e-6, 100); err != nil {
		fmt.Println("Newton(nil):", err)
	}
	var typedNil *LogQuadratic
	if _, err := Newton(typedNil, 2.0, 1e-6, 100); err != nil {
		fmt.Println("Newton(typed nil):", err)
	}
	if _, err := Newton(eq, -1.0, 1e-6, 100); err != nil {
		fmt.Println("Newton(x0=-1):", err)
	}
	if _, err := Newton(eq, 2.0, 1e-6, 2); err != nil {
		fmt.Println("Newton(maxIter=2):", err)
	}
	return nil
}
