#import "@local/nure:0.3.0": pz-lb, style.appendices, style.spacing

#show: pz-lb.with(
  title: "Структурування програми",
  subject: "Мова програмування GoLang",
  layout: "nure",
  type: "ПЗ",
  number: 2,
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
Закріпити на практиці навички структурування програм мовою GoLang: використання
функцій, методів, перевизначення методів через вбудовування структур,
інтерфейсів, покажчиків та обробки помилок і панік.

== Хід роботи
=== Завдання
Загальне завдання: введення, виведення вихідних даних та їх обробку здійснити
у вигляді функцій. Врахувати ситуації помилок і панік.

+ Написати програму обробки одно- та двовимірного масивів із використанням
  методів та функцій:
  + Одновимірний масив: створити новий масив з номерів елементів, значення яких
    дорівнюють 0.
  + Двовимірний масив: перевернути всі парні рядки матриці.
  + Написати перевизначені методи та демонстраційну програму для їх виклику.
  + Написати інтерфейс замість перевизначених методів та демонстраційну
    програму для його виклику.
+ Для масиву структур (поля: ПІБ, адреса, дата народження) створити похідну
  структуру, що наслідує її, та виконати завдання за варіантом:
  + Функція з параметрами, що замовчуються (явно, неявно, частково явно):
    обчислення та друк відстані від точки з координатами $(x_1, y_1)$ до точки
    з координатами $(x_2, y_2)$.
  + Функція зі змінним числом параметрів: мінімальний елемент у списку
    параметрів.
  + Перевизначити методи: видалення елемента із заданим ключем з динамічного
    масиву.
  + Передача функції як параметра іншої функції за допомогою вказівника з
    використанням інтерфейсу: розв’язати рівняння $0.1 x^2 - x ln x = 0$
    методом Ньютона на відрізку $[1; 2]$ (точне значення: $1,1183$).

=== Особливості реалізації
- Нумерація елементів одновимірного масиву та рядків матриці ведеться з одиниці,
  тому парними вважаються 2-й, 4-й рядки тощо.
- Оскільки мова Go не підтримує параметри за замовчуванням, функція
  `PrintDistance` приймає змінну кількість аргументів `...float64` (до 4
  координат; відсутні заповнюються нулями) і демонструє три способи виклику.
- Перевизначення методів реалізовано через вбудовування структур: у першому
  завданні структури `ZeroFinder` та `EvenRowReverser` перевизначають метод
  `Process()`, а у другому `RouteList` вбудовує `PersonList` і перевизначає
  `DeleteByKey(key string)`.
- Для методу Ньютона на відрізку $[1; 2]$ використано похідну
  $f'(x) = 0.2 x - ln x - 1$ та початкове наближення $x_0 = 2.0$, що гарантує
  збіжність за умовою Фур'є.
- Некоректний ввід даних, типізовані `nil`-вказівники (через пакет `reflect`),
  ділення на нуль у похідній, вихід за область визначення логарифма та порожні
  колекції обробляються через `error` або `panic` із перехопленням через
  `recover` у `main`.

=== Результати
Код програм знаходиться в @code[додатку].

```
== Введення даних (task1) ==
Розмір масиву: 6
Елементи (6): 5 0 -3 0 9 0
Кількість рядків: 4
Кількість стовпців: 3
Рядок 1: 1 2 3
Рядок 2: 4 5 6
Рядок 3: 7 8 9
Рядок 4: 10 11 12

== Завдання 1а: перевизначені методи ==
Базовий метод Vector.Process: [5 0 -3 0 9 0]
Перевизначений ZeroFinder.Process (номери нулів): [2 4 6]
Базовий метод через вбудоване поле: [5 0 -3 0 9 0]
Базовий метод Matrix.Process:
[1 2 3]
[4 5 6]
[7 8 9]
[10 11 12]
Перевизначений EvenRowReverser.Process:
[1 2 3]
[6 5 4]
[7 8 9]
[12 11 10]

== Завдання 1б: інтерфейс ==
[2 4 6]
[1 2 3]
[6 5 4]
[7 8 9]
[12 11 10]

== Завдання 2: функції та структури ==
[R-01] Потурайко Н. І. (Харків, 12.04.2005) | (1.00; 2.00) -> (4.00; 6.00)
[R-02] Коваль І. П. (Київ, 15.03.2005) | (0.00; 0.00) -> (3.00; 4.00)
[R-03] Мельник О. В. (Львів, 20.07.2004) | (-2.00; 1.00) -> (2.00; 4.00)

Параметри задано явно:
Відстань між (1.00; 2.00) та (4.00; 6.00) = 5.0000
Параметри задано неявно:
Відстань між (0.00; 0.00) та (0.00; 0.00) = 0.0000
Частина параметрів задана явно:
Відстань між (3.00; 4.00) та (0.00; 0.00) = 5.0000
Відстань між (1.00; 2.00) та (4.00; 0.00) = 3.6056

MinParam(1, 3, -2, 4) = -2.0
MinParam(): список параметрів порожній

Після видалення з RouteList за ключем "R-02":
[R-01] Потурайко Н. І. (Харків, 12.04.2005) | (1.00; 2.00) -> (4.00; 6.00)
[R-03] Мельник О. В. (Львів, 20.07.2004) | (-2.00; 1.00) -> (2.00; 4.00)
DeleteByKey("R-99"): запис з ключем "R-99" не знайдено

Після базового PersonList.DeleteByKey("Коваль І. П."):
Потурайко Н. І. (Харків, 12.04.2005)
Мельник О. В. (Львів, 20.07.2004)

== Завдання 2: метод Ньютона ==
x = 1.1183, F(x) = 0.000000
Newton(nil): рівняння не задано
Newton(typed nil): передано нульовий покажчик на рівняння
Newton(x0=-1): функція не визначена в точці
Newton(maxIter=2): метод не збігся

== Завдання 2: обробка паніки ==
Доступ до першого запису порожнього списку:
паніка: порожній список маршрутів
```

Скриншоти виконання наведено на @fig-task1 та @fig-task2.

 #figure(
  image("pictures/1.png", width: 35%),
   caption: [Скриншот виконання завдання 1],
 ) <fig-task1>

 #figure(
   image("pictures/2.png", width: 35%),
   caption: [Скриншот виконання завдання 2],
 ) <fig-task2>

== Висновки
Під час виконання практичної роботи було закріплено навички структурування
програм мовою GoLang: реалізовано функції введення, виведення та обробки даних,
перевизначення методів через вбудовування структур, поліморфізм на базі
інтерфейсів, функції зі змінним числом параметрів та імітацію параметрів за
замовчуванням, розв’язано нелінійне рівняння методом Ньютона через покажчик на
інтерфейс і забезпечено обробку помилок та панік.

#show: appendices
= Код програм <code>

== task1/main.go
```go
// Завдання 1: обробка одно- та двовимірного масивів.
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
```

== task1/input.go
```go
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
```

== task1/a.go
```go
// Завдання 1а: перевизначені методи через вбудовування.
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
```

== task1/b.go
```go
// Завдання 1б: інтерфейс замість перевизначених методів.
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
```

== task2/main.go
```go
// Завдання 2: функції, наслідування структур та метод Ньютона.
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
```

== task2/records.go
```go
// Завдання 2: структури, параметри за замовчуванням, варіативні функції.
package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type Person struct {
	FullName string
	Address  string
	Birth    string
}

func (p Person) String() string {
	return fmt.Sprintf("%s (%s, %s)", p.FullName, p.Address, p.Birth)
}

type RouteRecord struct {
	Person
	Key    string
	X1, Y1 float64
	X2, Y2 float64
}

// Перевизначає Person.String.
func (r RouteRecord) String() string {
	return fmt.Sprintf("[%s] %s | (%.2f; %.2f) -> (%.2f; %.2f)",
		r.Key, r.Person.String(), r.X1, r.Y1, r.X2, r.Y2)
}

type PersonList []Person

func (l *PersonList) DeleteByKey(key string) error {
	if key == "" {
		return errors.New("ключ не може бути порожнім")
	}
	if l == nil || len(*l) == 0 {
		return errors.New("порожній список осіб")
	}
	for i, p := range *l {
		if p.FullName == key {
			*l = slices.Delete(*l, i, i+1)
			return nil
		}
	}
	return fmt.Errorf("особу %q не знайдено", key)
}

type RouteList struct {
	PersonList
	Records []RouteRecord
}

// Перевизначає PersonList.DeleteByKey: видаляє запис за полем Key.
func (r *RouteList) DeleteByKey(key string) error {
	if key == "" {
		return errors.New("ключ не може бути порожнім")
	}
	if r == nil || len(r.Records) == 0 {
		return errors.New("порожній список маршрутів")
	}
	for i, rec := range r.Records {
		if rec.Key == key {
			r.Records = slices.Delete(r.Records, i, i+1)
			return nil
		}
	}
	return fmt.Errorf("запис з ключем %q не знайдено", key)
}

func (r *RouteList) FirstRecord() RouteRecord {
	if r == nil || len(r.Records) == 0 {
		panic("порожній список маршрутів")
	}
	return r.Records[0]
}

// PrintDistance(x1=0, y1=0, x2=0, y2=0) — імітація параметрів за замовчуванням.
func PrintDistance(args ...float64) (float64, error) {
	if len(args) > 4 {
		return 0, fmt.Errorf("очікується до 4 координат, передано %d", len(args))
	}
	coords := [4]float64{0, 0, 0, 0}
	copy(coords[:], args)

	for _, c := range coords {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return 0, errors.New("координати мають бути скінченними числами")
		}
	}

	dist := math.Hypot(coords[2]-coords[0], coords[3]-coords[1])
	if math.IsNaN(dist) || math.IsInf(dist, 0) {
		return 0, errors.New("переповнення при обчисленні відстані")
	}

	fmt.Printf("Відстань між (%.2f; %.2f) та (%.2f; %.2f) = %.4f\n",
		coords[0], coords[1], coords[2], coords[3], dist)
	return dist, nil
}

// MinParam повертає мінімальний елемент зі списку параметрів.
func MinParam(nums ...float64) (float64, error) {
	if len(nums) == 0 {
		return 0, errors.New("список параметрів порожній")
	}
	minVal := nums[0]
	for _, v := range nums {
		if math.IsNaN(v) {
			return 0, errors.New("список містить NaN")
		}
		if v < minVal {
			minVal = v
		}
	}
	return minVal, nil
}

func runRecordsDemo() error {
	routes := RouteList{
		PersonList: PersonList{
			{"Потурайко Н. І.", "Харків", "12.04.2005"},
			{"Коваль І. П.", "Київ", "15.03.2005"},
			{"Мельник О. В.", "Львів", "20.07.2004"},
		},
		Records: []RouteRecord{
			{Person{"Потурайко Н. І.", "Харків", "12.04.2005"}, "R-01", 1, 2, 4, 6},
			{Person{"Коваль І. П.", "Київ", "15.03.2005"}, "R-02", 0, 0, 3, 4},
			{Person{"Мельник О. В.", "Львів", "20.07.2004"}, "R-03", -2, 1, 2, 4},
		},
	}

	for _, rec := range routes.Records {
		fmt.Println(rec)
	}

	fmt.Println("\nПараметри задано явно:")
	r0 := routes.FirstRecord()
	if _, err := PrintDistance(r0.X1, r0.Y1, r0.X2, r0.Y2); err != nil {
		return err
	}

	fmt.Println("Параметри задано неявно:")
	if _, err := PrintDistance(); err != nil {
		return err
	}

	fmt.Println("Частина параметрів задана явно:")
	if _, err := PrintDistance(3, 4); err != nil {
		return err
	}
	if _, err := PrintDistance(1, 2, 4); err != nil {
		return err
	}

	r1, r2 := routes.Records[1], routes.Records[2]
	minVal, err := MinParam(r0.X1, r1.X2, r2.X1, r2.Y2)
	if err != nil {
		return err
	}
	fmt.Printf("\nMinParam(1, 3, -2, 4) = %.1f\n", minVal)
	if _, err := MinParam(); err != nil {
		fmt.Println("MinParam():", err)
	}

	if err := routes.DeleteByKey("R-02"); err != nil {
		return err
	}
	fmt.Println("\nПісля видалення з RouteList за ключем \"R-02\":")
	for _, rec := range routes.Records {
		fmt.Println(rec)
	}
	if err := routes.DeleteByKey("R-99"); err != nil {
		fmt.Println("DeleteByKey(\"R-99\"):", err)
	}

	if err := routes.PersonList.DeleteByKey("Коваль І. П."); err != nil {
		return err
	}
	fmt.Println("\nПісля базового PersonList.DeleteByKey(\"Коваль І. П.\"):")
	for _, p := range routes.PersonList {
		fmt.Println(p)
	}
	return nil
}
```

== task2/equation.go
```go
// Завдання 2: розв'язання рівняння методом Ньютона через інтерфейс.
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
```