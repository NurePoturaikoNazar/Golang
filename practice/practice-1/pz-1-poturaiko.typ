#import "@local/nure:0.3.0": pz-lb, style.appendices, style.spacing

#show: pz-lb.with(
  title: "Концепція типів даних. Структура програми в GoLang",
  subject: "Мова програмування GоLаng",
  layout: "nure",
  type: "ПЗ",
  number: 1,
  edu-program: "ПЗПІ",
  university: "ХНУРЕ",
  mentors: (
    (
      name: "Олійник О. В.",
      degree: "ст. викл. кафедри ПІ",
      gender: "f",
    ),
  ),
  authors: (
    (
      name: "Потурайко Н. І.",
      edu-program: "ПЗПІ",
      group: "23-8",
      gender: "m",
      variant: 11,
    ),
  ),
)

#v(-spacing)
== Мета роботи
Навчитися застосовувати базові типи даних, змінні, лінійні вирази, умовні
конструкції, перемикачі, цикли, масиви та структури при розробці програм мовою
Go.

== Хід роботи
=== Завдання
+ Числа a і b виражають довжини катетів одного прямокутного трикутника, а числа
  a і d — іншого. Ці трикутники є подібними (без операторів розгалуження).
+ Визначити, чи є ціле число N парним двозначним числом.
+ Для цілого числа k від 1 до 99 надрукувати «Мені k років», враховуючи при
  цьому, що при деяких значеннях k слово «років» треба замінити на слово «рік»
  або «роки».
+ Дано натуральне число n. Поміняти порядок проходження цифр у цьому числі на
  зворотний або повідомити, що це неможливо в силу переповнення.
+ Знайти максимальне парне число п’ятого рядка матриці.
+ Створити програму обробки масиву структур.
  + Описати структуру з ім'ям TRAIN, що містить наступні поля:
    + NAZN – назва пункту призначення;
    + NUMR – номер поїзда;
    + TIME – час відправлення.

  + Написати програму, що виконує наступні дії:
    + введення з клавіатури даних в масив RASP, що складається з восьми
      елементів типу TRAIN; записи повинні бути впорядковані за алфавітом в
      назвах пунктів призначення;
    + вивести інформацію про поїзди, що відправляються після введеного з
      клавіатури часу;
    + якщо таких поїздів немає, вивести відповідне повідомлення.

=== Результати
Код програм знаходиться в @code[додатку].

```
Завдання 1:
Введіть катети a, b, d (перший: a, b; другий: a, d): 6 4 9
Результат (трикутники подібні): true

Завдання 2:
Введіть ціле число N: 48
Число 48 є парним двозначним.

Завдання 3:
Введіть вік k (1..99): 23
Мені 23 роки

Завдання 4:
Введіть натуральне число n: 1999999999999999999
Перевернути число 1999999999999999999 неможливо через переповнення int.

Завдання 5:
Матриця 5x5:
[3 12 -5 8 1]
[14 7 0 -2 9]
[5 -8 11 4 6]
[22 13 -4 7 19]
[7 -14 28 33 16]
Максимальне парне число п'ятого рядка: 28

Завдання 6:
Поїзд 1 з 8:
  Пункт призначення: Одеса
  Номер поїзда: 59
  Час відправлення (ГГ:ХХ): 18:40
Поїзд 2 з 8:
  Пункт призначення: Київ
  Номер поїзда: 63
  Час відправлення (ГГ:ХХ): 22:15
Поїзд 3 з 8:
  Пункт призначення: Львів
  Номер поїзда: 17
  Час відправлення (ГГ:ХХ): 14:30
Поїзд 4 з 8:
  Пункт призначення: Харків
  Номер поїзда: 722
  Час відправлення (ГГ:ХХ): 06:45
Поїзд 5 з 8:
  Пункт призначення: Дніпро
  Номер поїзда: 80
  Час відправлення (ГГ:ХХ): 19:10
Поїзд 6 з 8:
  Пункт призначення: Полтава
  Номер поїзда: 125
  Час відправлення (ГГ:ХХ): 09:20
Поїзд 7 з 8:
  Пункт призначення: Івано-Франківськ
  Номер поїзда: 43
  Час відправлення (ГГ:ХХ): 16:05
Поїзд 8 з 8:
  Пункт призначення: Запоріжжя
  Номер поїзда: 38
  Час відправлення (ГГ:ХХ): 21:50

Відсортований розклад (за назвою пункту призначення):
  Дніпро             | №80   | 19:10
  Запоріжжя          | №38   | 21:50
  Івано-Франківськ   | №43   | 16:05
  Київ               | №63   | 22:15
  Львів              | №17   | 14:30
  Одеса              | №59   | 18:40
  Полтава            | №125  | 09:20
  Харків             | №722  | 06:45

Введіть час для пошуку поїздів (ГГ:ХХ): 18:00
Поїзди, що відправляються після 18:00:
  Поїзд №80 -> Дніпро, відправлення о 19:10
  Поїзд №38 -> Запоріжжя, відправлення о 21:50
  Поїзд №63 -> Київ, відправлення о 22:15
  Поїзд №59 -> Одеса, відправлення о 18:40
```
#figure(
  image("1.png", width: 50%),
  caption: [Скриншот виконання програми],
) <fig-stats>

== Висновки
Під час даної роботи було закріплено на практиці навички використання простих
конструкцій мови GoLang: лінійних обчислень, умовних операторів, перемикачів,
циклів із контролем переповнення, масивів та структур.

#show: appendices
= Код програм <code>
```go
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
```