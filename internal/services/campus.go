package services

import (
	"encoding/json"
	p "estudent/internal/platform"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func Campus(a *p.App) {
	a.Health()
	current := func(r *http.Request, u p.User) p.Row {
		row := a.Remote(r, a.IdentityURL, fmt.Sprintf("/internal/users/%d", u.ID))
		if p.Num(row["university_id"]) != u.UniversityID {
			p.Fail(403, "Доступ заборонено.")
		}
		return row
	}
	assignment := func(r *http.Request, u p.User, id int64) p.Row {
		row := a.One(r, "SELECT * FROM assignments WHERE id=? AND university_id=?", id, u.UniversityID)
		if u.Role == "student" {
			if p.Num(current(r, u)["group_id"]) != p.Num(row["group_id"]) {
				p.Fail(404, "Завдання не знайдено.")
			}
		} else if u.Role == "teacher" && p.Num(row["teacher_id"]) != u.ID {
			p.Fail(403, "Доступні лише власні завдання.")
		}
		return row
	}
	a.Handle("GET /internal/usage", func(w http.ResponseWriter, r *http.Request) {
		a.Internal(r)
		column := map[string]string{"groups": "group_id", "subjects": "subject_id"}[r.URL.Query().Get("kind")]
		var count int
		if column != "" {
			p.Check(a.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM assignments WHERE "+column+"=? AND university_id=?", r.URL.Query().Get("id"), r.URL.Query().Get("university_id")).Scan(&count))
		}
		p.JSON(w, 200, p.Row{"count": count})
	})

	a.Handle("GET /homework", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		q := "SELECT * FROM assignments WHERE university_id=?"
		args := []any{u.UniversityID}
		if u.Role == "student" {
			q += " AND group_id=?"
			args = append(args, current(r, u)["group_id"])
		} else if u.Role == "teacher" {
			q += " AND teacher_id=?"
			args = append(args, u.ID)
		}
		q += " ORDER BY due,id DESC"
		list := a.Rows(r, q, args...)
		subs := []p.Row{}
		if u.Role == "student" {
			subs = a.Rows(r, "SELECT * FROM submissions WHERE university_id=? AND student_id=?", u.UniversityID, u.ID)
		} else {
			for _, item := range list {
				subs = append(subs, a.Rows(r, "SELECT * FROM submissions WHERE assignment_id=? AND university_id=?", item["id"], u.UniversityID)...)
			}
		}
		p.JSON(w, 200, p.Row{"assignments": list, "submissions": subs})
	})
	a.Handle("POST /homework", func(w http.ResponseWriter, r *http.Request) {
		u := a.Staff(r)
		m := p.Body(w, r)
		group, subject := p.ID(m, "group_id"), p.ID(m, "subject_id")
		a.Reference(r, "groups", group, u.UniversityID)
		a.Reference(r, "subjects", subject, u.UniversityID)
		id := a.Exec(r, "INSERT INTO assignments(university_id,teacher_id,group_id,subject_id,title,body,due,created_at) VALUES(?,?,?,?,?,?,?,?)", u.UniversityID, u.ID, group, subject, p.Text(m, "title"), p.LongText(m, "body", true), p.Date(p.Text(m, "due")), time.Now().UTC().Format(time.RFC3339))
		p.JSON(w, 200, a.One(r, "SELECT * FROM assignments WHERE id=?", id))
	})
	a.Handle("DELETE /homework/{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Staff(r)
		row := assignment(r, u, p.Num(r.PathValue("id")))
		a.Exec(r, "DELETE FROM assignments WHERE id=?", row["id"])
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("POST /homework/{id}/submission", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		if u.Role != "student" {
			p.Fail(403, "Рішення надсилає студент.")
		}
		row := assignment(r, u, p.Num(r.PathValue("id")))
		m := p.Body(w, r)
		body, link := p.LongText(m, "body", false), strings.TrimSpace(p.Str(m["link"]))
		if body == "" && link == "" {
			p.Fail(400, "Додайте текст рішення або посилання.")
		}
		if len(link) > 2000 {
			p.Fail(400, "Посилання надто довге.")
		}
		if link != "" {
			parsed, err := url.Parse(link)
			if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
				p.Fail(400, "Посилання має починатися з https:// або http://.")
			}
		}
		a.Exec(r, "INSERT INTO submissions(university_id,assignment_id,student_id,body,link,updated_at) VALUES(?,?,?,?,?,?) ON CONFLICT(assignment_id,student_id) DO UPDATE SET body=excluded.body,link=excluded.link,updated_at=excluded.updated_at,status='submitted',feedback=''", u.UniversityID, row["id"], u.ID, body, link, time.Now().UTC().Format(time.RFC3339))
		p.JSON(w, 200, a.One(r, "SELECT * FROM submissions WHERE assignment_id=? AND student_id=?", row["id"], u.ID))
	})
	a.Handle("PUT /submissions/{id}/review", func(w http.ResponseWriter, r *http.Request) {
		u := a.Staff(r)
		row := a.One(r, "SELECT * FROM submissions WHERE id=? AND university_id=?", r.PathValue("id"), u.UniversityID)
		assignment(r, u, p.Num(row["assignment_id"]))
		m := p.Body(w, r)
		a.Exec(r, "UPDATE submissions SET feedback=?,status='reviewed' WHERE id=?", p.LongText(m, "feedback", true), row["id"])
		p.JSON(w, 200, p.Row{"ok": true})
	})
	peer := func(r *http.Request, u p.User, id int64) p.Row {
		other := a.Remote(r, a.IdentityURL, fmt.Sprintf("/internal/users/%d", id))
		if p.Num(other["university_id"]) != u.UniversityID || id == u.ID {
			p.Fail(404, "Співрозмовника не знайдено.")
		}
		role := p.Str(other["role"])
		if (u.Role == "student" && role != "teacher" && role != "dean" && role != "owner") || (u.Role == "teacher" && role != "student" && role != "dean" && role != "owner") {
			p.Fail(403, "Чат доступний зі співробітниками університету.")
		}
		return other
	}
	a.Handle("GET /messages", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		id := p.Num(r.URL.Query().Get("peer"))
		peer(r, u, id)
		p.JSON(w, 200, a.Rows(r, "SELECT * FROM (SELECT * FROM messages WHERE university_id=? AND ((sender_id=? AND recipient_id=?) OR (sender_id=? AND recipient_id=?)) ORDER BY id DESC LIMIT 500) ORDER BY id", u.UniversityID, u.ID, id, id, u.ID))
	})
	a.Handle("POST /messages", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		m := p.Body(w, r)
		recipient := p.ID(m, "recipient_id")
		peer(r, u, recipient)
		id := a.Exec(r, "INSERT INTO messages(university_id,sender_id,recipient_id,body,created_at) VALUES(?,?,?,?,?)", u.UniversityID, u.ID, recipient, p.LongText(m, "body", true), time.Now().UTC().Format(time.RFC3339))
		p.JSON(w, 200, a.One(r, "SELECT * FROM messages WHERE id=?", id))
	})
	a.Handle("POST /messages/read", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		m := p.Body(w, r)
		id := p.ID(m, "peer")
		peer(r, u, id)
		a.Exec(r, "UPDATE messages SET read_at=? WHERE university_id=? AND sender_id=? AND recipient_id=? AND read_at IS NULL", time.Now().UTC().Format(time.RFC3339), u.UniversityID, id, u.ID)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /announcements", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		p.JSON(w, 200, a.Rows(r, "SELECT a.*,CASE WHEN ar.user_id IS NULL THEN 0 ELSE 1 END AS is_read FROM announcements a LEFT JOIN announcement_reads ar ON ar.announcement_id=a.id AND ar.user_id=? WHERE a.university_id=? ORDER BY a.id DESC", u.ID, u.UniversityID))
	})
	a.Handle("POST /announcements", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		m := p.Body(w, r)
		id := a.Exec(r, "INSERT INTO announcements(university_id,author_id,title,body,created_at) VALUES(?,?,?,?,?)", u.UniversityID, u.ID, p.Text(m, "title"), p.LongText(m, "body", true), time.Now().UTC().Format(time.RFC3339))
		p.JSON(w, 200, a.One(r, "SELECT * FROM announcements WHERE id=?", id))
	})
	a.Handle("PUT /announcements/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		row := a.One(r, "SELECT id FROM announcements WHERE id=? AND university_id=?", r.PathValue("id"), u.UniversityID)
		a.Exec(r, "INSERT OR IGNORE INTO announcement_reads(announcement_id,user_id) VALUES(?,?)", row["id"], u.ID)
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("DELETE /announcements/{id}", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		row := a.One(r, "SELECT id FROM announcements WHERE id=? AND university_id=?", r.PathValue("id"), u.UniversityID)
		a.Exec(r, "DELETE FROM announcements WHERE id=?", row["id"])
		p.JSON(w, 200, p.Row{"ok": true})
	})
	a.Handle("GET /attendance", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		group := p.Num(r.URL.Query().Get("group"))
		a.Reference(r, "groups", group, u.UniversityID)
		day := p.Date(r.URL.Query().Get("day"))
		p.JSON(w, 200, a.Rows(r, "SELECT * FROM attendance WHERE university_id=? AND group_id=? AND day=?", u.UniversityID, group, day))
	})
	a.Handle("PUT /attendance", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		m := p.Body(w, r)
		group := p.ID(m, "group_id")
		a.Reference(r, "groups", group, u.UniversityID)
		day := p.Date(p.Text(m, "day"))
		entries, ok := m["entries"].([]any)
		if !ok || len(entries) > 500 {
			p.Fail(400, "Некоректний список студентів.")
		}
		values := []p.Row{}
		seen := map[int64]bool{}
		for _, entry := range entries {
			raw, ok := entry.(map[string]any)
			if !ok {
				p.Fail(400, "Некоректна відмітка.")
			}
			item := p.Row(raw)
			id := p.ID(item, "student_id")
			student := a.Student(r, id, u.UniversityID)
			if p.Num(student["group_id"]) != group || seen[id] {
				p.Fail(400, "Перевірте належність студентів до групи.")
			}
			seen[id] = true
			status := p.Text(item, "status")
			if status != "present" && status != "absent" && status != "excused" {
				p.Fail(400, "Некоректний статус відвідування.")
			}
			values = append(values, item)
		}
		tx, err := a.DB.BeginTx(r.Context(), nil)
		p.Check(err)
		defer tx.Rollback()
		for _, v := range values {
			_, err = tx.ExecContext(r.Context(), "INSERT INTO attendance(university_id,group_id,student_id,day,status,marked_by) VALUES(?,?,?,?,?,?) ON CONFLICT(university_id,student_id,day) DO UPDATE SET group_id=excluded.group_id,status=excluded.status,marked_by=excluded.marked_by", u.UniversityID, group, v["student_id"], day, v["status"], u.ID)
			p.Check(err)
		}
		p.Check(tx.Commit())
		p.JSON(w, 200, p.Row{"ok": true, "count": len(values)})
	})
	settings := func(r *http.Request, u p.User) p.Row {
		a.Exec(r, "INSERT OR IGNORE INTO campus_settings(university_id) VALUES(?)", u.UniversityID)
		return a.One(r, "SELECT * FROM campus_settings WHERE university_id=?", u.UniversityID)
	}
	a.Handle("GET /summary", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		row := settings(r, u)
		unread := a.One(r, "SELECT count(*) AS count FROM announcements WHERE university_id=? AND id NOT IN (SELECT announcement_id FROM announcement_reads WHERE user_id=?)", u.UniversityID, u.ID)
		msgs := a.One(r, "SELECT count(*) AS count FROM messages WHERE university_id=? AND recipient_id=? AND read_at IS NULL", u.UniversityID, u.ID)
		p.JSON(w, 200, p.Row{"alert_active": p.Num(row["alert_active"]) == 1, "alert_demo": true, "unread_announcements": unread["count"], "unread_messages": msgs["count"]})
	})
	a.Handle("PUT /alert", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		settings(r, u)
		m := p.Body(w, r)
		active, ok := m["active"].(bool)
		if !ok {
			p.Fail(400, "Укажіть стан демонстраційної тривоги.")
		}
		flag := 0
		if active {
			flag = 1
		}
		a.Exec(r, "UPDATE campus_settings SET alert_active=? WHERE university_id=?", flag, u.UniversityID)
		p.JSON(w, 200, p.Row{"active": active, "demo": true})
	})
	a.Handle("GET /subscription", func(w http.ResponseWriter, r *http.Request) {
		u := a.User(r)
		row := settings(r, u)
		var features map[string]bool
		p.Check(json.Unmarshal([]byte(p.Str(row["premium_features"])), &features))
		p.JSON(w, 200, p.Row{"plan": row["plan"], "premium_features": features, "enforced": false, "payments_enabled": false})
	})
	a.Handle("PUT /subscription", func(w http.ResponseWriter, r *http.Request) {
		u := a.Owner(r)
		settings(r, u)
		m := p.Body(w, r)
		plan := p.Text(m, "plan")
		if plan != "basic" && plan != "plus" {
			p.Fail(400, "Тариф не знайдено.")
		}
		features := map[string]bool{}
		if raw, ok := m["premium_features"].(map[string]any); ok {
			for k, v := range raw {
				if k != "homework" && k != "chat" && k != "reports" {
					p.Fail(400, "Невідома можливість тарифу.")
				}
				flag, ok := v.(bool)
				if !ok {
					p.Fail(400, "Некоректне налаштування тарифу.")
				}
				features[k] = flag
			}
		}
		encoded, _ := json.Marshal(features)
		a.Exec(r, "UPDATE campus_settings SET plan=?,premium_features=? WHERE university_id=?", plan, string(encoded), u.UniversityID)
		p.JSON(w, 200, p.Row{"ok": true, "enforced": false, "payments_enabled": false})
	})
}
