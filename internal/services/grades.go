package services

import (
	p "estudent/internal/platform"
	"net/http"
)

func Grades(a *p.App) {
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
		if r.Method == "PUT" {
			row := a.One(r, "SELECT * FROM grades WHERE id=? AND university_id=?", id, u.UniversityID)
			if u.Role == "teacher" && p.Num(row["author_id"]) != u.ID {
				p.Fail(403, "Можна змінювати лише власні оцінки.")
			}
		}
		student, subject := p.ID(m, "student_id"), p.ID(m, "subject_id")
		a.Student(r, student, u.UniversityID)
		a.Reference(r, "subjects", subject, u.UniversityID)
		value := p.Num(m["value"])
		if value < 2 || value > 5 {
			p.Fail(400, "Оцінка має бути від 2 до 5.")
		}
		day, work := p.Date(p.Text(m, "day")), p.Text(m, "work")
		if r.Method == "PUT" {
			a.Exec(r, "UPDATE grades SET student_id=?,subject_id=?,value=?,day=?,work=? WHERE id=?", student, subject, value, day, work, id)
		} else {
			id = a.Exec(r, "INSERT INTO grades(university_id,student_id,subject_id,value,day,work,author_id) VALUES(?,?,?,?,?,?,?)", u.UniversityID, student, subject, value, day, work, u.ID)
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
