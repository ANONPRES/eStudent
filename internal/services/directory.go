package services

import (
	p "estudent/internal/platform"
	"fmt"
	"net/http"
	"strings"
)

func Directory(a *p.App) {
	a.Health()
	tables := map[string]string{"groups": "course", "teachers": "department", "subjects": "description"}
	valid := func(kind string) string {
		extra, ok := tables[kind]
		if !ok {
			p.Fail(404, "Сторінку не знайдено.")
		}
		return extra
	}
	a.Handle("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			p.Fail(404, "Сторінку не знайдено.")
		}
		u := a.User(r)
		result := p.Row{}
		for table := range tables {
			result[table] = a.Rows(r, "SELECT * FROM "+table+" WHERE university_id=? ORDER BY name", u.UniversityID)
		}
		p.JSON(w, 200, result)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		kind := r.PathValue("kind")
		extra := valid(kind)
		m := p.Body(w, r)
		name := p.Text(m, "name")
		var value any
		if kind == "groups" {
			course := p.Num(m["course"])
			if course < 1 || course > 6 {
				p.Fail(400, "Курс має бути від 1 до 6.")
			}
			value = course
		} else {
			v := strings.TrimSpace(p.Str(m[extra]))
			if len([]rune(v)) > 200 {
				p.Fail(400, "Опис має містити до 200 символів.")
			}
			value = v
		}
		var id int64
		if r.Method == "PUT" {
			id = p.Num(r.PathValue("id"))
			a.One(r, "SELECT id FROM "+kind+" WHERE id=? AND university_id=?", id, u.UniversityID)
			a.Exec(r, "UPDATE "+kind+" SET name=?,"+extra+"=? WHERE id=?", name, value, id)
		} else {
			id = a.Exec(r, "INSERT INTO "+kind+"(university_id,name,"+extra+") VALUES(?,?,?)", u.UniversityID, name, value)
		}
		p.JSON(w, 200, a.One(r, "SELECT * FROM "+kind+" WHERE id=?", id))
	}
	a.Handle("POST /{kind}", save)
	a.Handle("PUT /{kind}/{id}", save)
	a.Handle("DELETE /{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		kind := r.PathValue("kind")
		valid(kind)
		id := p.Num(r.PathValue("id"))
		a.One(r, "SELECT id FROM "+kind+" WHERE id=? AND university_id=?", id, u.UniversityID)
		bases := []string{a.IdentityURL, a.ScheduleURL, a.GradesURL}
		if a.CampusURL != "" {
			bases = append(bases, a.CampusURL)
		}
		for _, base := range bases {
			usage := a.Remote(r, base, fmt.Sprintf("/internal/usage?kind=%s&id=%d&university_id=%d", kind, id, u.UniversityID))
			if p.Num(usage["count"]) > 0 {
				p.Fail(409, "Спочатку видаліть пов’язані заняття чи оцінки та переведіть студентів до іншої групи.")
			}
		}
		a.Exec(r, "DELETE FROM "+kind+" WHERE id=? AND university_id=?", id, u.UniversityID)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /internal/group-list", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		p.JSON(w, 200, p.Row{"groups": a.Rows(r, "SELECT id,name FROM groups WHERE university_id=? ORDER BY name", r.URL.Query().Get("university_id"))})
	})
	a.Handle("GET /internal/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		kind := r.PathValue("kind")
		valid(kind)
		p.JSON(w, 200, a.One(r, "SELECT * FROM "+kind+" WHERE id=?", r.PathValue("id")))
	})
}
