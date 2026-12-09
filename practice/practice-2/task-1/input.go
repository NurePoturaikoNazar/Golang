package main

import "fmt"

func scanInt(prompt string) int {
	if prompt != "" {
		fmt.Print(prompt)
	}
	var val int
	if _, err := fmt.Scan(&val); err != nil {
		panic(fmt.Sprintf("помилка введення: %v", err))
	}
	return val
}

func readInput() (v []int, m [][]int) {
	n := scanInt("Розмір масиву: ")
	if n <= 0 {
		panic("розмір масиву має бути додатним")
	}

	v = make([]int, n)
	fmt.Printf("Елементи (%d): ", n)
	for i := range v {
		v[i] = scanInt("")
	}

	rows := scanInt("Кількість рядків: ")
	cols := scanInt("Кількість стовпців: ")
	if rows <= 0 || cols <= 0 {
		panic("розміри матриці мають бути додатними")
	}

	m = make([][]int, rows)
	for i := range m {
		m[i] = make([]int, cols)
		fmt.Printf("Рядок %d: ", i+1)
		for j := range m[i] {
			m[i][j] = scanInt("")
		}
	}
	return v, m
}
