package main

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

var in = bufio.NewScanner(os.Stdin)

func solveTask1() {
	var a, b, d float64
	fmt.Print("Введіть катети a, b, d (перший: a, b; другий: a, d): ")
	scanned := in.Scan()
	nRead, err := fmt.Sscan(in.Text(), &a, &b, &d)

	validInput := scanned && err == nil && nRead == 3
	finitePos := a > 0 && b > 0 && d > 0 && !math.IsInf(a, 0) && !math.IsInf(b, 0) && !math.IsInf(d, 0)

	sameOrder := math.Abs(b-d) <= 1e-9*math.Max(b, d)
	r1, r2 := a/d, b/a
	swappedOrder := !math.IsInf(r1, 0) && !math.IsInf(r2, 0) && math.Abs(r1-r2) <= 1e-9*math.Max(r1, r2)

	similar := validInput && finitePos && (sameOrder || swappedOrder)
	fmt.Printf("Результат (трикутники подібні): %t\n", similar)
}

func solveTask2() {
	fmt.Print("Введіть ціле число N: ")
	if !in.Scan() {
		fmt.Println("Помилка читання вводу.")
		return
	}

	n, err := strconv.Atoi(strings.TrimSpace(in.Text()))
	if err != nil {
		fmt.Println("Помилка: введено некоректне ціле число.")
		return
	}

	isTwoDigit := (n >= 10 && n <= 99) || (n <= -10 && n >= -99)
	if isTwoDigit && n%2 == 0 {
		fmt.Printf("Число %d є парним двозначним.\n", n)
	} else {
		fmt.Printf("Число %d не є парним двозначним.\n", n)
	}
}

func solveTask3() {
	fmt.Print("Введіть вік k (1..99): ")
	if !in.Scan() {
		fmt.Println("Помилка читання вводу.")
		return
	}

	k, err := strconv.Atoi(strings.TrimSpace(in.Text()))
	if err != nil || k < 1 || k > 99 {
		fmt.Println("Помилка: число k повинно бути цілим від 1 до 99.")
		return
	}

	var unit string
	switch {
	case k >= 11 && k <= 14:
		unit = "років"
	default:
		switch k % 10 {
		case 1:
			unit = "рік"
		case 2, 3, 4:
			unit = "роки"
		default:
			unit = "років"
		}
	}

	fmt.Printf("Мені %d %s\n", k, unit)
}

func solveTask4() {
	fmt.Print("Введіть натуральне число n: ")
	if !in.Scan() {
		fmt.Println("Помилка читання вводу.")
		return
	}

	n, err := strconv.Atoi(strings.TrimSpace(in.Text()))
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			fmt.Println("Число виходить за межі діапазону типу int.")
		} else {
			fmt.Println("Помилка: введено некоректне ціле число.")
		}
		return
	}
	if n <= 0 {
		fmt.Println("Помилка: число має бути натуральним (n > 0).")
		return
	}

	original := n
	reversed := 0
	overflow := false

	for n > 0 {
		digit := n % 10
		if reversed > (math.MaxInt-digit)/10 {
			overflow = true
			break
		}
		reversed = reversed*10 + digit
		n /= 10
	}

	if overflow {
		fmt.Printf("Перевернути число %d неможливо через переповнення int.\n", original)
	} else {
		fmt.Printf("Обернене число до %d: %d\n", original, reversed)
	}
}

func solveTask5() {
	matrix := [5][5]int{
		{3, 12, -5, 8, 1},
		{14, 7, 0, -2, 9},
		{5, -8, 11, 4, 6},
		{22, 13, -4, 7, 19},
		{7, -14, 28, 33, 16},
	}

	fmt.Println("Матриця 5x5:")
	for _, row := range matrix {
		fmt.Println(row)
	}

	rowIndex := 4
	if rowIndex >= len(matrix) {
		fmt.Println("Помилка: у матриці менше ніж 5 рядків.")
		return
	}

	foundEven := false
	maxEven := 0

	for _, val := range matrix[rowIndex] {
		if val%2 == 0 {
			if !foundEven || val > maxEven {
				maxEven = val
				foundEven = true
			}
		}
	}

	if foundEven {
		fmt.Println("Максимальне парне число п'ятого рядка:", maxEven)
	} else {
		fmt.Println("У п'ятому рядку матриці парних чисел немає.")
	}
}

type TRAIN struct {
	NAZN string
	NUMR int
	TIME string
}

var ukrOrder = func() map[rune]int {
	const alphabet = "абвгґдеєжзиіїйклмнопрстуфхцчшщьюя"
	m := make(map[rune]int, len([]rune(alphabet)))
	for i, r := range []rune(alphabet) {
		m[r] = i
	}
	return m
}()

func compareUkrainian(a, b string) int {
	ra := []rune(strings.ToLower(a))
	rb := []rune(strings.ToLower(b))

	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] == rb[i] {
			continue
		}
		oa, okA := ukrOrder[ra[i]]
		ob, okB := ukrOrder[rb[i]]
		if okA && okB {
			if oa < ob {
				return -1
			}
			return 1
		}
		if ra[i] < rb[i] {
			return -1
		}
		return 1
	}

	if len(ra) < len(rb) {
		return -1
	}
	if len(ra) > len(rb) {
		return 1
	}
	return 0
}

func parseTimeToMinutes(t string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(t), ":")
	if len(parts) != 2 || len(parts[1]) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func solveTask6() {
	var RASP [8]TRAIN

	for i := range RASP {
		fmt.Printf("Поїзд %d з %d:\n", i+1, len(RASP))

		for {
			fmt.Print("  Пункт призначення: ")
			if !in.Scan() {
				fmt.Println("Помилка читання вводу.")
				return
			}
			nazn := strings.TrimSpace(in.Text())
			if nazn != "" {
				RASP[i].NAZN = nazn
				break
			}
			fmt.Println("  Помилка: назва не може бути порожньою.")
		}

		for {
			fmt.Print("  Номер поїзда: ")
			if !in.Scan() {
				fmt.Println("Помилка читання вводу.")
				return
			}
			num, err := strconv.Atoi(strings.TrimSpace(in.Text()))
			if err == nil && num > 0 {
				RASP[i].NUMR = num
				break
			}
			fmt.Println("  Помилка: введіть додатне ціле число.")
		}

		for {
			fmt.Print("  Час відправлення (ГГ:ХХ): ")
			if !in.Scan() {
				fmt.Println("Помилка читання вводу.")
				return
			}
			t := strings.TrimSpace(in.Text())
			if _, ok := parseTimeToMinutes(t); ok {
				RASP[i].TIME = t
				break
			}
			fmt.Println("  Помилка: введіть час у форматі ГГ:ХХ (00:00..23:59).")
		}
	}

	sort.Slice(RASP[:], func(i, j int) bool {
		cmp := compareUkrainian(RASP[i].NAZN, RASP[j].NAZN)
		if cmp == 0 {
			return RASP[i].NUMR < RASP[j].NUMR
		}
		return cmp < 0
	})

	fmt.Println("\nВідсортований розклад (за назвою пункту призначення):")
	for _, tr := range RASP {
		fmt.Printf("  %-18s | №%-4d | %s\n", tr.NAZN, tr.NUMR, tr.TIME)
	}

	fmt.Print("\nВведіть час для пошуку поїздів (ГГ:ХХ): ")
	if !in.Scan() {
		fmt.Println("Помилка читання вводу.")
		return
	}
	queryTime := strings.TrimSpace(in.Text())
	targetMin, ok := parseTimeToMinutes(queryTime)
	if !ok {
		fmt.Println("Помилка: некоректний формат часу.")
		return
	}

	fmt.Printf("Поїзди, що відправляються після %s:\n", queryTime)
	found := false
	for _, tr := range RASP {
		trMin, valid := parseTimeToMinutes(tr.TIME)
		if valid && trMin > targetMin {
			fmt.Printf("  Поїзд №%d -> %s, відправлення о %s\n", tr.NUMR, tr.NAZN, tr.TIME)
			found = true
		}
	}

	if !found {
		fmt.Println("Поїздів, що відправляються після вказаного часу, не знайдено.")
	}
}

func main() {
	fmt.Println("Завдання 1:")
	solveTask1()

	fmt.Println()
	fmt.Println("Завдання 2:")
	solveTask2()

	fmt.Println()
	fmt.Println("Завдання 3:")
	solveTask3()

	fmt.Println()
	fmt.Println("Завдання 4:")
	solveTask4()

	fmt.Println()
	fmt.Println("Завдання 5:")
	solveTask5()

	fmt.Println()
	fmt.Println("Завдання 6:")
	solveTask6()
}