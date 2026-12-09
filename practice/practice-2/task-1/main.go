package main

import (
	"fmt"
	"os"
	"slices"
)

func main() {
	defer handlePanic()

	fmt.Println("== Введення даних (task1) ==")
	v, m := readInput()

	fmt.Println("\n== Завдання 1а: перевизначені методи ==")
	task1a(v, m)

	fmt.Println("\n== Завдання 1б: інтерфейс ==")
	processors := []Processor{
		&ZeroPositions{Data: slices.Clone(v)},
		&MatrixRowReverser{Data: Matrix(m).Process()},
	}
	task1b(processors)
}

func handlePanic() {
	if r := recover(); r != nil {
		fmt.Println("паніка:", r)
		os.Exit(1)
	}
}
