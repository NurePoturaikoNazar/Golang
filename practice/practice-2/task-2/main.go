package main

import (
	"fmt"
	"os"
)

func main() {
	defer handlePanic()

	fmt.Println("== Завдання 2: функції та структури ==")
	if err := runRecordsDemo(); err != nil {
		fmt.Println("помилка:", err)
	}

	fmt.Println("\n== Завдання 2: метод Ньютона ==")
	if err := runEquationDemo(); err != nil {
		fmt.Println("помилка:", err)
	}

	fmt.Println("\n== Завдання 2: обробка паніки ==")
	fmt.Println("Доступ до першого запису порожнього списку:")
	empty := RouteList{}
	empty.FirstRecord()
}

func handlePanic() {
	if r := recover(); r != nil {
		fmt.Println("паніка:", r)
		os.Exit(1)
	}
}
