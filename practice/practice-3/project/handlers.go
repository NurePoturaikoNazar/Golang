package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type Option struct{ Value, Label string }
type Field struct {
	Name, Label, Type, Value, Step, Min string
	Required                            bool
	Options                             []Option
}
type ListRow struct {
	ID    string
	Cells []string
}
type ListPage struct {
	Active, Title, Path, Error string
	Headers                    []string
	Rows                       []ListRow
}
type FormPage struct {
	Active, Title, CancelPath, Error string
	Fields                           []Field
}

func registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", statsHandler)
	crud(mux, "/categories", categoriesList, categoriesForm, categoriesSave, "DELETE FROM categories WHERE id=?")
	crud(mux, "/clients", clientsList, clientsForm, clientsSave, "DELETE FROM clients WHERE id=?")
	crud(mux, "/employees", employeesList, employeesForm, employeesSave, "DELETE FROM employees WHERE id=?")
	crud(mux, "/items", itemsList, itemsForm, itemsSave, "DELETE FROM items WHERE id=?")
	crud(mux, "/tickets", ticketsList, ticketsForm, ticketsSave, "DELETE FROM tickets WHERE id=?")
	crud(mux, "/payments", paymentsList, paymentsForm, paymentsSave, "DELETE FROM payments WHERE id=?")
}

func crud(mux *http.ServeMux, base string, list func(http.ResponseWriter, *http.Request), form func(http.ResponseWriter, *http.Request, int, string), save func(http.ResponseWriter, *http.Request, int), deleteSQL string) {
	mux.HandleFunc("GET "+base, list)
	mux.HandleFunc("GET "+base+"/create", func(w http.ResponseWriter, r *http.Request) { form(w, r, 0, "") })
	mux.HandleFunc("POST "+base+"/create", func(w http.ResponseWriter, r *http.Request) { save(w, r, 0) })
	mux.HandleFunc("GET "+base+"/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		form(w, r, id, "")
	})
	mux.HandleFunc("POST "+base+"/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		save(w, r, id)
	})
	mux.HandleFunc("POST "+base+"/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, err := db.Exec(deleteSQL, id)
		target := base
		if err != nil {
			target += "?error=" + url.QueryEscape("Не вдалося видалити запис: "+describeErr(err))
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	})
}

func render(w http.ResponseWriter, status int, page string, data any) {
	var buf bytes.Buffer
	if err := templates[page].ExecuteTemplate(&buf, "layout", data); err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
func serverError(w http.ResponseWriter, err error) {
	log.Println(err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
func pathID(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	return id, err == nil && id > 0
}
func fStr(r *http.Request, name string) string { return strings.TrimSpace(r.FormValue(name)) }
func fInt(r *http.Request, name, label string) (int, error) {
	v, err := strconv.Atoi(fStr(r, name))
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s: потрібне додатне ціле число", label)
	}
	return v, nil
}
func fFloat(r *http.Request, name, label string) (float64, error) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(fStr(r, name), ",", "."), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, fmt.Errorf("%s: потрібне додатне число", label)
	}
	return v, nil
}

func describeErr(err error) string {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return err.Error()
	}
	switch se.Code() {
	case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
		return "на запис посилаються інші дані або обрано неіснуючий елемент"
	case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
		return "запис із таким унікальним значенням уже існує"
	case sqlite3.SQLITE_CONSTRAINT_NOTNULL:
		return "не заповнено обов’язкове поле"
	case sqlite3.SQLITE_CONSTRAINT_CHECK:
		return "значення не відповідає обмеженням (ставки, дати або допустимого списку)"
	default:
		return se.Error()
	}
}
func renderList(w http.ResponseWriter, r *http.Request, active, title, path string, headers []string, query string) {
	raw, err := queryStringRows(query)
	if err != nil {
		serverError(w, err)
		return
	}
	rows := make([]ListRow, len(raw))
	for i, c := range raw {
		rows[i] = ListRow{ID: c[0], Cells: c}
	}
	render(w, http.StatusOK, "list.html", ListPage{Active: active, Title: title, Path: path, Error: r.URL.Query().Get("error"), Headers: headers, Rows: rows})
}
func loadOptions(query string) ([]Option, error) {
	raw, err := queryStringRows(query)
	if err != nil {
		return nil, err
	}
	opts := make([]Option, len(raw))
	for i, r := range raw {
		opts[i] = Option{Value: r[0], Label: r[1]}
	}
	return opts, nil
}
func staticOptions(vals ...string) []Option {
	opts := make([]Option, len(vals))
	for i, v := range vals {
		opts[i] = Option{Value: v, Label: v}
	}
	return opts
}
func formTitle(base string, id int) string {
	if id > 0 {
		return "Редагування: " + base
	}
	return "Новий запис: " + base
}
func handleSaveErr(w http.ResponseWriter, r *http.Request, id int, err error, formFn func(http.ResponseWriter, *http.Request, int, string)) {
	formFn(w, r, id, describeErr(err))
}

// Категорії
func categoriesList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "categories", "Категорії майна", "/categories", []string{"ID", "Назва", "Ставка/день"}, "SELECT id,name,printf('%.2f%%',daily_rate) FROM categories ORDER BY name")
}
func categoriesForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	name, rate := fStr(r, "name"), fStr(r, "daily_rate")
	if id > 0 && errMsg == "" {
		var rv float64
		err := db.QueryRow("SELECT name,daily_rate FROM categories WHERE id=?", id).Scan(&name, &rv)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		rate = fmt.Sprintf("%.2f", rv)
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "categories", Title: formTitle("категорії", id), CancelPath: "/categories", Error: errMsg, Fields: []Field{{Name: "name", Label: "Назва категорії", Type: "text", Value: name, Required: true}, {Name: "daily_rate", Label: "Денна ставка (%)", Type: "number", Step: "0.01", Min: "0.01", Value: rate, Required: true}}})
}
func categoriesSave(w http.ResponseWriter, r *http.Request, id int) {
	name := fStr(r, "name")
	rate, err := fFloat(r, "daily_rate", "Денна ставка")
	if err == nil && name == "" {
		err = errors.New("назва не може бути порожньою")
	}
	if err == nil {
		if id == 0 {
			_, err = db.Exec("INSERT INTO categories(name,daily_rate) VALUES(?,?)", name, rate)
		} else {
			var res sql.Result
			res, err = db.Exec("UPDATE categories SET name=?,daily_rate=? WHERE id=?", name, rate, id)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					http.NotFound(w, r)
					return
				}
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, categoriesForm)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

// Клієнти
func clientsList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "clients", "Клієнти", "/clients", []string{"ID", "ПІБ", "Паспорт", "Дата народження", "Телефон"}, "SELECT id,full_name,passport,birth_date,phone FROM clients ORDER BY full_name")
}
func clientsForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	fullName, passport, birth, phone := fStr(r, "full_name"), fStr(r, "passport"), fStr(r, "birth_date"), fStr(r, "phone")
	if id > 0 && errMsg == "" {
		err := db.QueryRow("SELECT full_name,passport,birth_date,phone FROM clients WHERE id=?", id).Scan(&fullName, &passport, &birth, &phone)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "clients", Title: formTitle("клієнти", id), CancelPath: "/clients", Error: errMsg, Fields: []Field{{Name: "full_name", Label: "ПІБ", Type: "text", Value: fullName, Required: true}, {Name: "passport", Label: "Паспорт / ID-картка", Type: "text", Value: passport, Required: true}, {Name: "birth_date", Label: "Дата народження", Type: "date", Value: birth, Required: true}, {Name: "phone", Label: "Телефон", Type: "text", Value: phone, Required: true}}})
}
func clientsSave(w http.ResponseWriter, r *http.Request, id int) {
	fullName, passport, birth, phone := fStr(r, "full_name"), fStr(r, "passport"), fStr(r, "birth_date"), fStr(r, "phone")
	var err error
	if fullName == "" || passport == "" || birth == "" || phone == "" {
		err = errors.New("усі поля обов’язкові")
	} else if id == 0 {
		_, err = db.Exec("INSERT INTO clients(full_name,passport,birth_date,phone) VALUES(?,?,?,?)", fullName, passport, birth, phone)
	} else {
		var res sql.Result
		res, err = db.Exec("UPDATE clients SET full_name=?,passport=?,birth_date=?,phone=? WHERE id=?", fullName, passport, birth, phone, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				http.NotFound(w, r)
				return
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, clientsForm)
		return
	}
	http.Redirect(w, r, "/clients", http.StatusSeeOther)
}

// Оцінювачі
func employeesList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "employees", "Оцінювачі", "/employees", []string{"ID", "ПІБ", "Посада"}, "SELECT id,full_name,position FROM employees ORDER BY full_name")
}
func employeesForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	fullName, pos := fStr(r, "full_name"), fStr(r, "position")
	if id > 0 && errMsg == "" {
		err := db.QueryRow("SELECT full_name,position FROM employees WHERE id=?", id).Scan(&fullName, &pos)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "employees", Title: formTitle("оцінювачі", id), CancelPath: "/employees", Error: errMsg, Fields: []Field{{Name: "full_name", Label: "ПІБ", Type: "text", Value: fullName, Required: true}, {Name: "position", Label: "Посада", Type: "text", Value: pos, Required: true}}})
}
func employeesSave(w http.ResponseWriter, r *http.Request, id int) {
	fullName, pos := fStr(r, "full_name"), fStr(r, "position")
	var err error
	if fullName == "" || pos == "" {
		err = errors.New("усі поля обов’язкові")
	} else if id == 0 {
		_, err = db.Exec("INSERT INTO employees(full_name,position) VALUES(?,?)", fullName, pos)
	} else {
		var res sql.Result
		res, err = db.Exec("UPDATE employees SET full_name=?,position=? WHERE id=?", fullName, pos, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				http.NotFound(w, r)
				return
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, employeesForm)
		return
	}
	http.Redirect(w, r, "/employees", http.StatusSeeOther)
}

// Майно
func itemsList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "items", "Заставне майно", "/items", []string{"ID", "Назва", "Категорія", "Оцінка, грн", "Стан"}, "SELECT i.id,i.name,c.name,printf('%.2f',i.appraised_value),i.condition FROM items i JOIN categories c ON c.id=i.category_id ORDER BY i.id DESC")
}
func itemsForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	name, catID, val, cond := fStr(r, "name"), fStr(r, "category_id"), fStr(r, "appraised_value"), fStr(r, "condition")
	if id > 0 && errMsg == "" {
		var ci int
		var vf float64
		err := db.QueryRow("SELECT name,category_id,appraised_value,condition FROM items WHERE id=?", id).Scan(&name, &ci, &vf, &cond)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		catID = strconv.Itoa(ci)
		val = fmt.Sprintf("%.2f", vf)
	}
	cats, err := loadOptions("SELECT id,name||' ('||printf('%.2f%%',daily_rate)||')' FROM categories ORDER BY name")
	if err != nil {
		serverError(w, err)
		return
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "items", Title: formTitle("заставна річ", id), CancelPath: "/items", Error: errMsg, Fields: []Field{{Name: "name", Label: "Назва речі", Type: "text", Value: name, Required: true}, {Name: "category_id", Label: "Категорія", Type: "select", Value: catID, Options: cats, Required: true}, {Name: "appraised_value", Label: "Оціночна вартість (грн)", Type: "number", Step: "0.01", Min: "0.01", Value: val, Required: true}, {Name: "condition", Label: "Стан", Type: "select", Value: cond, Options: staticOptions("Відмінний", "Добрий", "Задовільний"), Required: true}}})
}
func itemsSave(w http.ResponseWriter, r *http.Request, id int) {
	name, cond := fStr(r, "name"), fStr(r, "condition")
	catID, e1 := fInt(r, "category_id", "Категорія")
	val, e2 := fFloat(r, "appraised_value", "Оціночна вартість")
	err := errors.Join(e1, e2)
	if err == nil && name == "" {
		err = errors.New("назва речі не може бути порожньою")
	}
	if err == nil {
		if id == 0 {
			_, err = db.Exec("INSERT INTO items(name,category_id,appraised_value,condition) VALUES(?,?,?,?)", name, catID, val, cond)
		} else {
			var res sql.Result
			res, err = db.Exec("UPDATE items SET name=?,category_id=?,appraised_value=?,condition=? WHERE id=?", name, catID, val, cond, id)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					http.NotFound(w, r)
					return
				}
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, itemsForm)
		return
	}
	http.Redirect(w, r, "/items", http.StatusSeeOther)
}

// Квитки
func ticketsList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "tickets", "Заставні квитки", "/tickets", []string{"ID", "№ квитка", "Клієнт", "Річ", "Оцінювач", "Позика, грн", "Видано", "Термін", "Статус"}, "SELECT t.id,t.ticket_no,c.full_name,i.name,e.full_name,printf('%.2f',t.loan_amount),t.issue_date,t.due_date,t.status FROM tickets t JOIN clients c ON c.id=t.client_id JOIN items i ON i.id=t.item_id JOIN employees e ON e.id=t.employee_id ORDER BY t.id DESC")
}
func ticketsForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	no, cID, iID, eID := fStr(r, "ticket_no"), fStr(r, "client_id"), fStr(r, "item_id"), fStr(r, "employee_id")
	loan, iss, due, st := fStr(r, "loan_amount"), fStr(r, "issue_date"), fStr(r, "due_date"), fStr(r, "status")
	if id > 0 && errMsg == "" {
		var ci, ii, ei int
		var lf float64
		err := db.QueryRow("SELECT ticket_no,client_id,item_id,employee_id,loan_amount,issue_date,due_date,status FROM tickets WHERE id=?", id).Scan(&no, &ci, &ii, &ei, &lf, &iss, &due, &st)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		cID, iID, eID = strconv.Itoa(ci), strconv.Itoa(ii), strconv.Itoa(ei)
		loan = fmt.Sprintf("%.2f", lf)
	}
	clients, e1 := loadOptions("SELECT id,full_name FROM clients ORDER BY full_name")
	items, e2 := loadOptions("SELECT id,name||' (оцінка: '||printf('%.0f',appraised_value)||' грн)' FROM items ORDER BY id DESC")
	emps, e3 := loadOptions("SELECT id,full_name||' — '||position FROM employees ORDER BY full_name")
	if err := errors.Join(e1, e2, e3); err != nil {
		serverError(w, err)
		return
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "tickets", Title: formTitle("заставний квиток", id), CancelPath: "/tickets", Error: errMsg, Fields: []Field{{Name: "ticket_no", Label: "Номер квитка", Type: "text", Value: no, Required: true}, {Name: "client_id", Label: "Клієнт", Type: "select", Value: cID, Options: clients, Required: true}, {Name: "item_id", Label: "Заставна річ", Type: "select", Value: iID, Options: items, Required: true}, {Name: "employee_id", Label: "Оцінювач", Type: "select", Value: eID, Options: emps, Required: true}, {Name: "loan_amount", Label: "Сума позики (грн)", Type: "number", Step: "0.01", Min: "0.01", Value: loan, Required: true}, {Name: "issue_date", Label: "Дата видачі", Type: "date", Value: iss, Required: true}, {Name: "due_date", Label: "Термін повернення", Type: "date", Value: due, Required: true}, {Name: "status", Label: "Статус", Type: "select", Value: st, Options: staticOptions("Активний", "Викуплено", "Прострочено", "Реалізовано"), Required: true}}})
}
func ticketsSave(w http.ResponseWriter, r *http.Request, id int) {
	no, iss, due, st := fStr(r, "ticket_no"), fStr(r, "issue_date"), fStr(r, "due_date"), fStr(r, "status")
	cID, e1 := fInt(r, "client_id", "Клієнт")
	iID, e2 := fInt(r, "item_id", "Заставна річ")
	eID, e3 := fInt(r, "employee_id", "Оцінювач")
	loan, e4 := fFloat(r, "loan_amount", "Сума позики")
	err := errors.Join(e1, e2, e3, e4)
	if err == nil && no == "" {
		err = errors.New("номер квитка обов’язковий")
	}
	if err == nil {
		var appraised float64
		if qErr := db.QueryRow("SELECT appraised_value FROM items WHERE id=?", iID).Scan(&appraised); qErr == nil && loan > appraised {
			err = fmt.Errorf("сума позики (%.2f) не може перевищувати оціночну вартість речі (%.2f)", loan, appraised)
		}
	}
	if err == nil {
		if id == 0 {
			_, err = db.Exec("INSERT INTO tickets(ticket_no,client_id,item_id,employee_id,loan_amount,issue_date,due_date,status) VALUES(?,?,?,?,?,?,?,?)", no, cID, iID, eID, loan, iss, due, st)
		} else {
			var res sql.Result
			res, err = db.Exec("UPDATE tickets SET ticket_no=?,client_id=?,item_id=?,employee_id=?,loan_amount=?,issue_date=?,due_date=?,status=? WHERE id=?", no, cID, iID, eID, loan, iss, due, st, id)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					http.NotFound(w, r)
					return
				}
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, ticketsForm)
		return
	}
	http.Redirect(w, r, "/tickets", http.StatusSeeOther)
}

// Платежі
func paymentsList(w http.ResponseWriter, r *http.Request) {
	renderList(w, r, "payments", "Операції та виплати", "/payments", []string{"ID", "Квиток (клієнт)", "Тип операції", "Сума, грн", "Дата"}, "SELECT p.id,t.ticket_no||' ('||c.full_name||')',p.op_type,printf('%.2f',p.amount),p.paid_at FROM payments p JOIN tickets t ON t.id=p.ticket_id JOIN clients c ON c.id=t.client_id ORDER BY p.paid_at DESC,p.id DESC")
}
func paymentsForm(w http.ResponseWriter, r *http.Request, id int, errMsg string) {
	tID, op, amt, paid := fStr(r, "ticket_id"), fStr(r, "op_type"), fStr(r, "amount"), fStr(r, "paid_at")
	if id > 0 && errMsg == "" {
		var ti int
		var af float64
		err := db.QueryRow("SELECT ticket_id,op_type,amount,paid_at FROM payments WHERE id=?", id).Scan(&ti, &op, &af, &paid)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		tID = strconv.Itoa(ti)
		amt = fmt.Sprintf("%.2f", af)
	}
	tickets, err := loadOptions("SELECT t.id,t.ticket_no||' — '||c.full_name||' ('||t.status||')' FROM tickets t JOIN clients c ON c.id=t.client_id ORDER BY t.id DESC")
	if err != nil {
		serverError(w, err)
		return
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	render(w, status, "form.html", FormPage{Active: "payments", Title: formTitle("операція", id), CancelPath: "/payments", Error: errMsg, Fields: []Field{{Name: "ticket_id", Label: "Заставний квиток", Type: "select", Value: tID, Options: tickets, Required: true}, {Name: "op_type", Label: "Тип операції", Type: "select", Value: op, Options: staticOptions("Сплата відсотків", "Часткове погашення", "Повний викуп", "Реалізація"), Required: true}, {Name: "amount", Label: "Сума (грн)", Type: "number", Step: "0.01", Min: "0.01", Value: amt, Required: true}, {Name: "paid_at", Label: "Дата операції", Type: "date", Value: paid, Required: true}}})
}
func paymentsSave(w http.ResponseWriter, r *http.Request, id int) {
	op, paid := fStr(r, "op_type"), fStr(r, "paid_at")
	tID, e1 := fInt(r, "ticket_id", "Квиток")
	amt, e2 := fFloat(r, "amount", "Сума")
	err := errors.Join(e1, e2)
	if err == nil {
		if id == 0 {
			_, err = db.Exec("INSERT INTO payments(ticket_id,op_type,amount,paid_at) VALUES(?,?,?,?)", tID, op, amt, paid)
		} else {
			var res sql.Result
			res, err = db.Exec("UPDATE payments SET ticket_id=?,op_type=?,amount=?,paid_at=? WHERE id=?", tID, op, amt, paid, id)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					http.NotFound(w, r)
					return
				}
			}
		}
	}
	if err != nil {
		handleSaveErr(w, r, id, err, paymentsForm)
		return
	}
	http.Redirect(w, r, "/payments", http.StatusSeeOther)
}
