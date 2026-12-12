package services

import (
	p "estudent/internal/platform"
	"fmt"
	"net/http"
	"time"
)

func Schedule(a *p.App) {
	a.Health()
	a.Handle("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			p.Fail(404, "Сторінку не знайдено.")
		}
		u := a.User(r)
		group := p.Num(r.URL.Query().Get("group"))
		if u.Role == "student" {
			student := a.Student(r, u.ID, u.UniversityID)
			group = p.Num(student["group_id"])
		} else if group > 0 {
			a.Reference(r, "groups", group, u.UniversityID)
		}
		from := p.Date(r.URL.Query().Get("from"))
		to := p.Date(r.URL.Query().Get("to"))
		if from > to {
			p.Fail(400, "Некоректний діапазон дат.")
		}
		if u.Role == "teacher" {
			profile := a.Remote(r, a.IdentityURL, fmt.Sprintf("/internal/users/%d", u.ID))
			p.JSON(w, 200, a.Rows(r, "SELECT * FROM lessons WHERE university_id=? AND teacher_id=? AND day BETWEEN ? AND ? ORDER BY day,slot", u.UniversityID, p.Num(profile["teacher_id"]), from, to))
			return
		}
		p.JSON(w, 200, a.Rows(r, "SELECT * FROM lessons WHERE university_id=? AND group_id=? AND day BETWEEN ? AND ? ORDER BY day,slot", u.UniversityID, group, from, to))
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		m := p.Body(w, r)
		id := p.Num(r.PathValue("id"))
		if r.Method == "PUT" {
			a.One(r, "SELECT id FROM lessons WHERE id=? AND university_id=?", id, u.UniversityID)
		}
		group, subject, teacher := p.ID(m, "group_id"), p.ID(m, "subject_id"), p.ID(m, "teacher_id")
		a.Reference(r, "groups", group, u.UniversityID)
		a.Reference(r, "subjects", subject, u.UniversityID)
		a.Reference(r, "teachers", teacher, u.UniversityID)
		day := p.Date(p.Text(m, "day"))
		t, _ := time.Parse("2006-01-02", day)
		slot := p.Num(m["slot"])
		kind := p.Text(m, "kind")
		if m["slot"] == nil || slot < 0 || slot > 4 || t.Weekday() == time.Sunday || (kind != "Лекція" && kind != "Практика" && kind != "Лабораторна") {
			p.Fail(400, "Перевірте день, номер пари та тип заняття.")
		}
		room := p.Text(m, "room")
		conflicts := a.Rows(r, "SELECT id FROM lessons WHERE university_id=? AND day=? AND slot=? AND (group_id=? OR teacher_id=?) AND id!=?", u.UniversityID, day, slot, group, teacher, id)
		if len(conflicts) > 0 {
			p.Fail(409, "У цей час група або викладач уже зайняті.")
		}
		if r.Method == "PUT" {
			a.Exec(r, "UPDATE lessons SET group_id=?,subject_id=?,teacher_id=?,day=?,slot=?,room=?,kind=? WHERE id=?", group, subject, teacher, day, slot, room, kind, id)
		} else {
			id = a.Exec(r, "INSERT INTO lessons(university_id,group_id,subject_id,teacher_id,day,slot,room,kind) VALUES(?,?,?,?,?,?,?,?)", u.UniversityID, group, subject, teacher, day, slot, room, kind)
		}
		p.JSON(w, 200, a.One(r, "SELECT * FROM lessons WHERE id=?", id))
	}
	a.Handle("POST /", save)
	a.Handle("PUT /{id}", save)
	a.Handle("DELETE /{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		id := p.Num(r.PathValue("id"))
		a.One(r, "SELECT id FROM lessons WHERE id=? AND university_id=?", id, u.UniversityID)
		a.Exec(r, "DELETE FROM lessons WHERE id=?", id)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /internal/usage", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		column := map[string]string{"groups": "group_id", "subjects": "subject_id", "teachers": "teacher_id"}[r.URL.Query().Get("kind")]
		var count int
		if column != "" {
			p.Check(a.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM lessons WHERE "+column+"=? AND university_id=?", r.URL.Query().Get("id"), r.URL.Query().Get("university_id")).Scan(&count))
		}
		p.JSON(w, 200, p.Row{"count": count})
	})
}
