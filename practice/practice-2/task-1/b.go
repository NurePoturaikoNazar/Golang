package main

import (
	"fmt"
	"slices"
	"strings"
)

type Processor interface {
	fmt.Stringer
	Process()
}

type ZeroPositions struct {
	Data []int
}

func (z *ZeroPositions) Process() {
	if z == nil {
		panic("порожній покажчик ZeroPositions")
	}
	res := []int{}
	for i, x := range z.Data {
		if x == 0 {
			res = append(res, i+1)
		}
	}
	z.Data = res
}

func (z *ZeroPositions) String() string {
	if z == nil {
		return "[]"
	}
	return fmt.Sprint(z.Data)
}

type MatrixRowReverser struct {
	Data [][]int
}

func (r *MatrixRowReverser) Process() {
	if r == nil {
		panic("порожній покажчик MatrixRowReverser")
	}
	for i := 1; i < len(r.Data); i += 2 {
		slices.Reverse(r.Data[i])
	}
}

func (r *MatrixRowReverser) String() string {
	if r == nil {
		return ""
	}
	rows := make([]string, len(r.Data))
	for i, row := range r.Data {
		rows[i] = fmt.Sprint(row)
	}
	return strings.Join(rows, "\n")
}

func task1b(ps []Processor) {
	for _, p := range ps {
		if p == nil {
			panic("передано порожній інтерфейс Processor")
		}
		p.Process()
		fmt.Println(p)
	}
}
