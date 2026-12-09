package main

import (
	"database/sql"
	"net/http"
)

type Report struct {
	Title   string
	Headers []string
	Rows    [][]string
}
type StatsPage struct {
	Active  string
	Reports []Report
}

var reports = []struct {
	Title   string
	Headers []string
	Query   string
}{
	{"Загальні показники ломбарду", []string{"Показник", "Значення"}, `
		SELECT 'Клієнтів', COUNT(*) FROM clients UNION ALL
		SELECT 'Заставних речей', COUNT(*) FROM items UNION ALL
		SELECT 'Заставних квитків усього', COUNT(*) FROM tickets UNION ALL
		SELECT 'Активних застав', COUNT(*) FROM tickets WHERE status = 'Активний' UNION ALL
		SELECT 'Прострочених застав', COUNT(*) FROM tickets WHERE status = 'Прострочено' UNION ALL
		SELECT 'Видано позик, грн', printf('%.2f', COALESCE(SUM(loan_amount), 0)) FROM tickets UNION ALL
		SELECT 'Надходжень (виплат), грн', printf('%.2f', COALESCE(SUM(amount), 0)) FROM payments UNION ALL
		SELECT 'Середній розмір позики, грн', printf('%.2f', COALESCE(AVG(loan_amount), 0)) FROM tickets`},
	{"Найпопулярніша та найрідша категорія застав", []string{"", "Категорія", "Застав"}, `
		WITH c AS (SELECT cat.name, COUNT(t.id) cnt FROM categories cat LEFT JOIN items i ON i.category_id=cat.id LEFT JOIN tickets t ON t.item_id=i.id GROUP BY cat.id)
		SELECT 'Найчастіше', COALESCE(group_concat(name, ', '), '—'), COALESCE(cnt,0) FROM c WHERE cnt=(SELECT MAX(cnt) FROM c)
		UNION ALL
		SELECT 'Найрідше', COALESCE(group_concat(name, ', '), '—'), COALESCE(cnt,0) FROM c WHERE cnt=(SELECT MIN(cnt) FROM c)`},
	{"Статистика за категоріями майна", []string{"Категорія", "Ставка/день", "Речей", "Застав", "Оцінка, грн", "Позик, грн"}, `
		SELECT cat.name, printf('%.2f%%', cat.daily_rate),
		(SELECT COUNT(*) FROM items i2 WHERE i2.category_id=cat.id), COUNT(t.id),
		printf('%.2f', COALESCE((SELECT SUM(i2.appraised_value) FROM items i2 WHERE i2.category_id=cat.id),0)),
		printf('%.2f', COALESCE(SUM(t.loan_amount),0))
		FROM categories cat LEFT JOIN items i ON i.category_id=cat.id LEFT JOIN tickets t ON t.item_id=i.id
		GROUP BY cat.id ORDER BY COUNT(t.id) DESC, cat.name`},
	{"Ефективність оцінювачів", []string{"Оцінювач", "Посада", "Квитків", "Клієнтів", "Видано, грн", "Середня позика, грн"}, `
		SELECT e.full_name,e.position,COUNT(t.id),COUNT(DISTINCT t.client_id),printf('%.2f',COALESCE(SUM(t.loan_amount),0)),printf('%.2f',COALESCE(AVG(t.loan_amount),0))
		FROM employees e LEFT JOIN tickets t ON t.employee_id=e.id GROUP BY e.id
		ORDER BY COUNT(t.id) DESC,COALESCE(SUM(t.loan_amount),0) DESC`},
	{"Клієнти ломбарду (позики та виплати)", []string{"Клієнт", "Квитків", "Сума позик, грн", "Сплачено, грн"}, `
		SELECT c.full_name,COUNT(t.id),printf('%.2f',COALESCE(SUM(t.loan_amount),0)),
		printf('%.2f',COALESCE((SELECT SUM(p.amount) FROM payments p JOIN tickets t2 ON t2.id=p.ticket_id WHERE t2.client_id=c.id),0))
		FROM clients c LEFT JOIN tickets t ON t.client_id=c.id GROUP BY c.id
		ORDER BY COALESCE(SUM(t.loan_amount),0) DESC,c.full_name`},
	{"Заборгованість за активними та простроченими квитками", []string{"Квиток", "Клієнт", "Річ", "Позика, грн", "Ставка", "Днів", "Відсотки, грн", "Сплачено, грн", "До викупу, грн", "Статус"}, `
		SELECT ticket_no,client_name,item_name,printf('%.2f',loan_amount),printf('%.2f%%',daily_rate),days,printf('%.2f',interest),printf('%.2f',paid),printf('%.2f',MAX(loan_amount+interest-paid,0)),status
		FROM (SELECT t.ticket_no,c.full_name client_name,i.name item_name,t.loan_amount,cat.daily_rate,
		MAX(CAST(julianday('now')-julianday(t.issue_date) AS INTEGER),1) days,
		MAX(CAST(julianday('now')-julianday(t.issue_date) AS INTEGER),1)*t.loan_amount*(cat.daily_rate/100.0) interest,
		COALESCE((SELECT SUM(p.amount) FROM payments p WHERE p.ticket_id=t.id),0) paid,t.status
		FROM tickets t JOIN clients c ON c.id=t.client_id JOIN items i ON i.id=t.item_id JOIN categories cat ON cat.id=i.category_id
		WHERE t.status IN ('Активний','Прострочено')) ORDER BY status DESC,days DESC`},
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	data := StatsPage{Active: "stats"}
	for _, rep := range reports {
		rows, err := queryStringRows(rep.Query)
		if err != nil {
			serverError(w, err)
			return
		}
		data.Reports = append(data.Reports, Report{Title: rep.Title, Headers: rep.Headers, Rows: rows})
	}
	render(w, http.StatusOK, "stats.html", data)
}

func queryStringRows(query string) ([][]string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result [][]string
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			row[i] = v.String
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
