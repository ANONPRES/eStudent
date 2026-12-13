package services

import (
	"context"
	"database/sql"
	p "estudent/internal/platform"
	"math"
	"net/http"
	"strconv"
)

func Grades(a *p.App) {
	p.Check(migrateGradeScales(a.DB))
	a.Health()
	a.Handle("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			p.Fail(404, "Сторінку не знайдено.")
		}
		u := a.User(r)
		q := "SELECT * FROM grades WHERE university_id=?"
		args := []any{u.UniversityID}
		if u.Role == "student" {
			q += " AND student_id=?"
			args = append(args, u.ID)
		}
		q += " ORDER BY day DESC,id DESC"
		p.JSON(w, 200, a.Rows(r, q, args...))
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		u := a.Staff(r)
		m := p.Body(w, r)
		id := p.Num(r.PathValue("id"))
		scale := int64(5)
		if r.Method == "PUT" {
			row := a.One(r, "SELECT * FROM grades WHERE id=? AND university_id=?", id, u.UniversityID)
			scale = p.Num(row["scale"])
			if u.Role == "teacher" && p.Num(row["author_id"]) != u.ID {
				p.Fail(403, "Можна змінювати лише власні оцінки.")
			}
		}
		student, subject := p.ID(m, "student_id"), p.ID(m, "subject_id")
		a.Student(r, student, u.UniversityID)
		a.Reference(r, "subjects", subject, u.UniversityID)
		if _, ok := m["scale"]; ok {
			scale = p.Num(m["scale"])
		}
		number, err := strconv.ParseFloat(p.Str(m["value"]), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
			p.Fail(400, "Укажіть цілу оцінку.")
		}
		value := int64(number)
		if (scale != 5 && scale != 100) || (scale == 5 && (value < 2 || value > 5)) || (scale == 100 && (value < 0 || value > 100)) {
			p.Fail(400, "Оцінка має бути 2–5 або 0–100 відповідно до вибраної шкали.")
		}

		day, work := p.Date(p.Text(m, "day")), p.Text(m, "work")
		if r.Method == "PUT" {
			a.Exec(r, "UPDATE grades SET student_id=?,subject_id=?,value=?,day=?,work=?,scale=? WHERE id=?", student, subject, value, day, work, scale, id)
		} else {
			id = a.Exec(r, "INSERT INTO grades(university_id,student_id,subject_id,value,day,work,author_id,scale) VALUES(?,?,?,?,?,?,?,?)", u.UniversityID, student, subject, value, day, work, u.ID, scale)
		}
		p.JSON(w, 200, a.One(r, "SELECT * FROM grades WHERE id=?", id))
	}
	a.Handle("POST /", save)
	a.Handle("PUT /{id}", save)
	a.Handle("DELETE /{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Staff(r)
		id := p.Num(r.PathValue("id"))
		row := a.One(r, "SELECT * FROM grades WHERE id=? AND university_id=?", id, u.UniversityID)
		if u.Role == "teacher" && p.Num(row["author_id"]) != u.ID {
			p.Fail(403, "Можна змінювати лише власні оцінки.")
		}
		a.Exec(r, "DELETE FROM grades WHERE id=?", id)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /internal/usage", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		var count int
		if r.URL.Query().Get("kind") == "subjects" {
			p.Check(a.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM grades WHERE subject_id=? AND university_id=?", r.URL.Query().Get("id"), r.URL.Query().Get("university_id")).Scan(&count))
		}
		p.JSON(w, 200, p.Row{"count": count})
	})
}

// Preserve every legacy value and ID; never manufacture 100-point scores from 2–5.
func migrateGradeScales(db *sql.DB) error {
	columns, err := p.Query(context.Background(), db, "PRAGMA table_info(grades)")
	if err != nil {
		return err
	}
	for _, column := range columns {
		if p.Str(column["name"]) == "scale" {
			return nil
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE grades_v2(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,student_id INTEGER NOT NULL,subject_id INTEGER NOT NULL,value INTEGER NOT NULL,day TEXT NOT NULL,work TEXT NOT NULL,author_id INTEGER NOT NULL DEFAULT 0,scale INTEGER NOT NULL DEFAULT 5 CHECK(scale IN (5,100)),CHECK((scale=5 AND value BETWEEN 2 AND 5) OR (scale=100 AND value BETWEEN 0 AND 100)));
 INSERT INTO grades_v2(id,university_id,student_id,subject_id,value,day,work,author_id,scale) SELECT id,university_id,student_id,subject_id,value,day,work,author_id,5 FROM grades;
 DROP TABLE grades;
 ALTER TABLE grades_v2 RENAME TO grades;
 CREATE INDEX grades_student ON grades(university_id,student_id,day);`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
