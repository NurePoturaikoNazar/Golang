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
