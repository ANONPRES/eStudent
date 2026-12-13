package services

import (
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	p "estudent/internal/platform"
)

func Identity(a *p.App) {
	a.Health()
	a.Handle("GET /config", func(w http.ResponseWriter, r *http.Request) { p.JSON(w, 200, p.Row{"demo": a.Demo}) })
	login := func(w http.ResponseWriter, r *http.Request, row p.Row) {
		claims := p.RowUser(row)
		if a.Demo && p.Num(row["university_id"]) == 1 && (p.Str(row["email"]) == "student@demo.example" || p.Str(row["email"]) == "teacher@demo.example" || p.Str(row["email"]) == "dean@demo.example") {
			claims.DemoSession = p.Random()
		}
		p.Cookie(w, r, p.Sign(a.Secret, claims))
		p.JSON(w, 200, p.Public(row))
	}
	a.Handle("POST /login", func(w http.ResponseWriter, r *http.Request) {
		m := p.Body(w, r)
		email := strings.ToLower(p.Text(m, "email"))
		rows := a.Rows(r, "SELECT * FROM users WHERE email=?", email)
		if len(rows) == 0 || !p.Password(p.Str(rows[0]["password"]), p.Str(m["password"])) {
			p.Fail(401, "Неправильна пошта або пароль.")
		}
		login(w, r, rows[0])
	})
	a.Handle("POST /demo/{role}", func(w http.ResponseWriter, r *http.Request) {
		if !a.Demo {
			p.Fail(404, "Сторінку не знайдено.")
		}
		role := r.PathValue("role")
		if role == "owner" {
			role = "dean"
		}
		if role != "dean" && role != "teacher" && role != "student" {
			p.Fail(404, "Сторінку не знайдено.")
		}
		login(w, r, a.One(r, "SELECT * FROM users WHERE email=?", role+"@demo.example"))
	})
	a.Handle("POST /logout", func(w http.ResponseWriter, r *http.Request) { p.Cookie(w, r, ""); p.JSON(w, 200, p.Row{"ok": true}) })
	a.Handle("GET /me", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		row := p.Public(a.One(r, "SELECT * FROM users WHERE id=? AND university_id=?", u.ID, u.UniversityID))
		uni := a.One(r, "SELECT * FROM universities WHERE id=?", u.UniversityID)
		p.JSON(w, 200, p.Row{"user": row, "university": uni, "demo": a.Demo, "demo_session": u.DemoSession != ""})
	})
	a.Handle("GET /join-groups", func(w http.ResponseWriter, r *http.Request) {
		code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
		rows := a.Rows(r, "SELECT id FROM universities WHERE code=?", code)
		if len(rows) == 0 {
			p.JSON(w, 200, []p.Row{})
			return
		}
		groups := a.Remote(r, a.DirectoryURL, fmt.Sprintf("/internal/group-list?university_id=%d", p.Num(rows[0]["id"])))
		p.JSON(w, 200, groups["groups"])
	})
	a.Handle("POST /register", func(w http.ResponseWriter, r *http.Request) {
		m := p.Body(w, r)
		name := p.Text(m, "name")
		email := strings.ToLower(p.Text(m, "email"))
		password := p.Text(m, "password")
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(password) < 6 {
			p.Fail(400, "Укажіть пошту та пароль довжиною від 6 символів.")
		}
		role := p.Text(m, "mode")
		if role == "owner" {
			role = "dean"
		}
		if role != "dean" && role != "student" {
			p.Fail(400, "Виберіть роль.")
		}
		var uniID, groupID int64
		if role == "student" {
			uni := a.One(r, "SELECT * FROM universities WHERE code=?", strings.ToUpper(p.Text(m, "code")))
			uniID = p.Num(uni["id"])
			groupID = p.ID(m, "group_id")
			a.Reference(r, "groups", groupID, uniID)
		}
		// Password derivation and remote validation run before acquiring the database transaction.
		hash := p.Hash(password)
		tx, err := a.DB.BeginTx(r.Context(), nil)
		p.Check(err)
		defer tx.Rollback()
		if role == "dean" {
			res, err := tx.ExecContext(r.Context(), "INSERT INTO universities(name,code) VALUES(?,?)", p.Text(m, "university"), strings.ToUpper(p.Random()[:6]))
			p.Check(err)
			uniID, err = res.LastInsertId()
			p.Check(err)
		}
		var group any
		if groupID > 0 {
			group = groupID
		}
		res, err := tx.ExecContext(r.Context(), "INSERT INTO users(university_id,name,email,password,role,group_id) VALUES(?,?,?,?,?,?)", uniID, name, email, hash, role, group)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				p.Fail(409, "Цю пошту вже зареєстровано.")
			}
			p.Check(err)
		}
		id, err := res.LastInsertId()
		p.Check(err)
		p.Check(tx.Commit())
		login(w, r, a.One(r, "SELECT * FROM users WHERE id=?", id))
	})
	a.Handle("GET /students", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		if u.Role == "student" {
			p.JSON(w, 200, []p.Row{})
			return
		}
		p.JSON(w, 200, a.Rows(r, "SELECT id,university_id,name,email,role,group_id FROM users WHERE university_id=? AND role='student' ORDER BY name", u.UniversityID))
	})
	a.Handle("PUT /students/{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		id := p.Num(r.PathValue("id"))
		a.One(r, "SELECT id FROM users WHERE id=? AND university_id=? AND role='student'", id, u.UniversityID)
		m := p.Body(w, r)
		group := p.ID(m, "group_id")
		a.Reference(r, "groups", group, u.UniversityID)
		a.Exec(r, "UPDATE users SET group_id=? WHERE id=?", group, id)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("PUT /university", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		m := p.Body(w, r)
		a.Exec(r, "UPDATE universities SET name=? WHERE id=?", p.Text(m, "name"), u.UniversityID)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /contacts", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		q := "SELECT id,name,role FROM users WHERE university_id=? AND id!=?"
		args := []any{u.UniversityID, u.ID}
		if u.Role == "student" {
			q += " AND role IN ('teacher','dean','owner')"
		} else if u.Role == "teacher" {
			q += " AND role IN ('student','dean','owner')"
		}
		q += " ORDER BY name"
		p.JSON(w, 200, a.Rows(r, q, args...))
	})
	a.Handle("GET /teacher-accounts", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		p.JSON(w, 200, a.Rows(r, "SELECT id,name,email,teacher_id FROM users WHERE university_id=? AND role='teacher' ORDER BY name", u.UniversityID))
	})
	a.Handle("POST /teacher-accounts", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		m := p.Body(w, r)
		email := strings.ToLower(p.Text(m, "email"))
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			p.Fail(400, "Укажіть коректну пошту.")
		}
		password := p.Text(m, "password")
		if len(password) < 6 {
			p.Fail(400, "Пароль має містити щонайменше 6 символів.")
		}
		teacher := p.ID(m, "teacher_id")
		ref := a.Reference(r, "teachers", teacher, u.UniversityID)
		id := a.Exec(r, "INSERT INTO users(university_id,name,email,password,role,teacher_id) VALUES(?,?,?,?,'teacher',?)", u.UniversityID, ref["name"], email, p.Hash(password), teacher)
		p.JSON(w, 200, p.Public(a.One(r, "SELECT * FROM users WHERE id=?", id)))
	})
	a.Handle("GET /internal/roster", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		p.JSON(w, 200, p.Row{"students": a.Rows(r, "SELECT id,name,group_id FROM users WHERE university_id=? AND group_id=? AND role='student'", r.URL.Query().Get("university_id"), r.URL.Query().Get("group_id"))})
	})
	a.Handle("GET /internal/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		p.JSON(w, 200, p.Public(a.One(r, "SELECT * FROM users WHERE id=?", r.PathValue("id"))))
	})
	a.Handle("GET /internal/usage", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		var count int
		if r.URL.Query().Get("kind") == "groups" {
			p.Check(a.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM users WHERE group_id=? AND university_id=?", r.URL.Query().Get("id"), r.URL.Query().Get("university_id")).Scan(&count))
		}
		if r.URL.Query().Get("kind") == "teachers" {
			p.Check(a.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM users WHERE teacher_id=? AND university_id=?", r.URL.Query().Get("id"), r.URL.Query().Get("university_id")).Scan(&count))
		}
		p.JSON(w, 200, p.Row{"count": count})
	})
}
