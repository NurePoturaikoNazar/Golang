package main

import (
	"fmt"
	"slices"
	"strings"
)

type Vector []int

func (v Vector) Process() Vector {
	if v == nil {
		return Vector{}
	}
	return slices.Clone(v)
}

type ZeroFinder struct{ Vector }

// Перевизначає Vector.Process: повертає номери нульових елементів (з 1).
func (z ZeroFinder) Process() Vector {
	src := z.Vector.Process()
	res := Vector{}
	for i, x := range src {
		if x == 0 {
			res = append(res, i+1)
		}
	}
	return res
}

type Matrix [][]int

func (m Matrix) String() string {
	rows := make([]string, len(m))
	for i, row := range m {
		rows[i] = fmt.Sprint(row)
	}
	return strings.Join(rows, "\n")
}

func (m Matrix) Process() Matrix {
	res := make(Matrix, len(m))
	for i := range m {
		res[i] = slices.Clone(m[i])
	}
	return res
}

type EvenRowReverser struct{ Matrix }

// Перевизначає Matrix.Process: перевертає всі парні рядки (2-й, 4-й, ...).
func (r EvenRowReverser) Process() Matrix {
	res := r.Matrix.Process()
	for i := 1; i < len(res); i += 2 {
		slices.Reverse(res[i])
	}
	return res
}

func task1a(v Vector, m Matrix) {
	zf := ZeroFinder{v}
	fmt.Println("Базовий метод Vector.Process:", v.Process())
	fmt.Println("Перевизначений ZeroFinder.Process (номери нулів):", zf.Process())
	fmt.Println("Базовий метод через вбудоване поле:", zf.Vector.Process())

	er := EvenRowReverser{m}
	fmt.Println("Базовий метод Matrix.Process:")
	fmt.Println(m.Process())
	fmt.Println("Перевизначений EvenRowReverser.Process:")
	fmt.Println(er.Process())
}
