package services

import (
	"context"
	"database/sql"
	p "estudent/internal/platform"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var tables = map[string][]string{"identity": {"universities", "users"}, "directory": {"groups", "teachers", "subjects"}, "schedule": {"lessons"}, "grades": {"grades"}, "campus": {"assignments", "submissions", "messages", "announcements", "attendance", "campus_settings"}, "assistant": {"ai_faq", "ai_routes"}}

// Bootstrap is an offline, one-shot migration. Running services never open another service's database.
func Bootstrap(dir, source string, demo bool) error {
	data := map[string][]p.Row{}
	if source != "" {
		if _, err := os.Stat(source); err == nil {
			old, err := sql.Open("sqlite", "file:"+source+"?mode=ro")
			if err != nil {
				return err
			}
			defer old.Close()
			old.SetMaxOpenConns(1)
			if _, err = old.Exec("BEGIN"); err != nil {
				return err
			}
			defer old.Exec("ROLLBACK")
			for _, list := range tables {
				for _, table := range list {
					if table == "assignments" || table == "submissions" || table == "messages" || table == "announcements" || table == "attendance" || table == "campus_settings" || table == "ai_faq" || table == "ai_routes" {
						continue
					}
					rows, err := p.Query(context.Background(), old, "SELECT * FROM "+table)
					if err != nil {
						return fmt.Errorf("read legacy %s: %w", table, err)
					}
					data[table] = rows
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if len(data) == 0 && demo {
		data = demoData()
	}
	for service, schema := range Schemas {
		path := filepath.Join(dir, service, service+".sqlite")
		db, err := p.Open(path)
		if err != nil {
			return err
		}
		if _, err = db.Exec(schema + "CREATE TABLE IF NOT EXISTS bootstrap(id INTEGER PRIMARY KEY CHECK(id=1));"); err != nil {
			db.Close()
			return err
		}
		var count int
		if err = db.QueryRow("SELECT count(*) FROM bootstrap").Scan(&count); err != nil {
			db.Close()
			return err
		}
		if count > 0 {
			db.Close()
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			db.Close()
			return err
		}
		for _, table := range tables[service] {
			for _, row := range data[table] {
				cols := []string{}
				values := []any{}
				marks := []string{}
				for key, value := range row {
					cols = append(cols, key)
					values = append(values, value)
					marks = append(marks, "?")
				}
				_, err = tx.Exec("INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES("+strings.Join(marks, ",")+")", values...)
				if err != nil {
					tx.Rollback()
					db.Close()
					return fmt.Errorf("import %s: %w", table, err)
				}
			}
		}
		if _, err = tx.Exec("INSERT INTO bootstrap(id) VALUES(1)"); err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
		db.Close()
		if err != nil {
			return err
		}
		if os.Geteuid() == 0 {
			if err = filepath.Walk(filepath.Dir(path), func(name string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chown(name, 10001, 10001)
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func demoData() map[string][]p.Row {
	hash := p.Hash("demo123")
	data := map[string][]p.Row{
		"ai_faq":       {{"id": 1, "university_id": 1, "question": "Як отримати довідку про навчання?", "answer": "Відкрийте розділ «Заявки», оберіть довідку про навчання, укажіть призначення й надішліть заявку. Після погодження деканатом у картці заявки з’явиться електронний документ.", "enabled": 1}},
		"universities": {{"id": 1, "name": "Подільський технічний університет", "code": "STU2026"}},
		"users": {
			{"id": 1, "university_id": 1, "name": "Марія Коваленко", "email": "dean@demo.example", "password": hash, "role": "dean", "group_id": nil},
			{"id": 2, "university_id": 1, "name": "Олексій Шевченко", "email": "student@demo.example", "password": hash, "role": "student", "group_id": 1},
			{"id": 3, "university_id": 1, "name": "Анна Бондаренко", "email": "anna@demo.example", "password": hash, "role": "student", "group_id": 1},
			{"id": 4, "university_id": 1, "name": "Данило Мельник", "email": "danil@demo.example", "password": hash, "role": "student", "group_id": 2},
			{"id": 6, "university_id": 1, "name": "Дмитро Олегович Кравченко", "email": "teacher@demo.example", "password": hash, "role": "teacher", "teacher_id": 2, "group_id": nil},
			{"id": 5, "university_id": 1, "name": "Софія Ткаченко", "email": "sofia@demo.example", "password": hash, "role": "student", "group_id": 1}},
		"groups":   {{"id": 1, "university_id": 1, "name": "ІС-201", "course": 2}, {"id": 2, "university_id": 1, "name": "ІС-202", "course": 2}, {"id": 3, "university_id": 1, "name": "ПІ-101", "course": 1}},
		"teachers": {{"id": 1, "university_id": 1, "name": "Олена Андріївна Ковальчук", "department": "Кафедра вищої математики"}, {"id": 2, "university_id": 1, "name": "Дмитро Олегович Кравченко", "department": "Кафедра інформатики"}, {"id": 3, "university_id": 1, "name": "Ольга Вікторівна Бойко", "department": "Кафедра іноземних мов"}, {"id": 4, "university_id": 1, "name": "Сергій Ігорович Петренко", "department": "Кафедра фізики"}},
		"subjects": {{"id": 1, "university_id": 1, "name": "Математичний аналіз", "description": "Диференціальне та інтегральне числення"}, {"id": 2, "university_id": 1, "name": "Бази даних", "description": "Реляційна модель і SQL"}, {"id": 3, "university_id": 1, "name": "Англійська мова", "description": "Професійна комунікація"}, {"id": 4, "university_id": 1, "name": "Фізика", "description": "Механіка й термодинаміка"}, {"id": 5, "university_id": 1, "name": "Програмування", "description": "Алгоритми та структури даних"}},
		"lessons":  {}, "grades": {},
	}
	now := time.Now().UTC()
	monday := now.AddDate(0, 0, -(int(now.Weekday())+6)%7)
	for week := -1; week <= 1; week++ {
		for day := 0; day < 6; day++ {
			for slot := 0; slot < 3; slot++ {
				if (day == 4 && slot == 2) || (day == 5 && slot > 0) {
					continue
				}
				subject := (day+slot)%5 + 1
				if day == 5 {
					subject = 2
				}
				teacher := map[int]int{1: 1, 2: 2, 3: 3, 4: 4, 5: 2}[subject]
				data["lessons"] = append(data["lessons"], p.Row{"university_id": 1, "group_id": 1, "subject_id": subject, "teacher_id": teacher, "day": monday.AddDate(0, 0, week*7+day).Format("2006-01-02"), "slot": slot, "room": []string{"302", "214", "108", "401"}[teacher-1], "kind": []string{"Лекція", "Практика", "Лабораторна"}[slot]})
			}
		}
	}
	for _, student := range []int{2, 3, 5} {
		for i := 0; i < 12; i++ {
			data["grades"] = append(data["grades"], p.Row{"university_id": 1, "student_id": student, "subject_id": i%5 + 1, "value": []int{5, 4, 5, 3, 4, 5}[(i+student)%6], "day": now.AddDate(0, 0, -i*2).Format("2006-01-02"), "author_id": 6, "work": []string{"Практична робота", "Контрольна робота", "Відповідь на семінарі"}[i%3]})
		}
	}
	for _, score := range []struct{ student, value int }{{2, 95}, {3, 90}, {5, 87}} {
		data["grades"] = append(data["grades"], p.Row{"university_id": 1, "student_id": score.student, "subject_id": 2, "value": score.value, "scale": 100, "day": now.Format("2006-01-02"), "author_id": 6, "work": "Підсумкова контрольна"})
	}
	data["assignments"] = []p.Row{{"id": 1, "university_id": 1, "teacher_id": 6, "group_id": 1, "subject_id": 2, "title": "SQL: запити до бази даних", "body": "Створіть таблицю студентів і напишіть запити SELECT, JOIN та GROUP BY. Надішліть текст рішення або посилання на репозиторій.", "due": now.AddDate(0, 0, 3).Format("2006-01-02"), "created_at": now.Format(time.RFC3339)}}
	data["announcements"] = []p.Row{{"id": 1, "university_id": 1, "author_id": 1, "title": "Консультація щодо зимової сесії", "body": "Консультація відбудеться у п’ятницю о 14:00 в аудиторії 205. Звертайтеся до деканату, якщо потрібні уточнення.", "created_at": now.Format(time.RFC3339)}}
	return data
}
