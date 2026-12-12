package services

import (
	p "estudent/internal/platform"
	"testing"
)

func TestHomeworkSubmissionReviewAndIsolation(t *testing.T) {
	c := startCluster(t)
	c.login(t, "teacher")
	a := c.request(t, "POST", "/api/campus/homework", p.Row{"group_id": 1, "subject_id": 2, "title": "Завдання для тесту", "body": "Напишіть SELECT", "due": "2026-12-20"}, 200).(map[string]any)
	id := p.Str(a["id"])
	c.login(t, "student")
	c.request(t, "POST", "/api/campus/homework", p.Row{}, 403)
	c.request(t, "POST", "/api/campus/homework/"+id+"/submission", p.Row{"body": "", "link": "javascript:alert(1)"}, 400)
	sub := c.request(t, "POST", "/api/campus/homework/"+id+"/submission", p.Row{"body": "SELECT * FROM students;", "link": "https://example.com/solution"}, 200).(map[string]any)
	c.request(t, "PUT", "/api/campus/submissions/"+p.Str(sub["id"])+"/review", p.Row{"feedback": "Ні"}, 403)
	c.login(t, "teacher")
	c.request(t, "PUT", "/api/campus/submissions/"+p.Str(sub["id"])+"/review", p.Row{"feedback": "Рішення зараховано"}, 200)
	c.login(t, "student")
	result := c.request(t, "GET", "/api/campus/homework", nil, 200).(map[string]any)
	found := false
	for _, value := range result["submissions"].([]any) {
		row := value.(map[string]any)
		if p.Num(row["student_id"]) != 2 {
			t.Fatal("foreign submission leaked")
		}
		if p.Str(row["feedback"]) == "Рішення зараховано" {
			found = true
		}
	}
	if !found {
		t.Fatal("review missing")
	}
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "owner", "name": "Інший деканат", "email": "different@example.com", "password": "test123", "university": "Інший університет"}, 200)
	c.request(t, "DELETE", "/api/campus/homework/"+id, p.Row{}, 404)
	c.request(t, "POST", "/api/campus/homework/"+id+"/submission", p.Row{"body": "Чуже"}, 403)
	c.login(t, "dean")
	c.request(t, "POST", "/api/auth/teacher-accounts", p.Row{"teacher_id": 1, "email": "teacher2@example.com", "password": "test123"}, 200)
	c.request(t, "POST", "/api/auth/login", p.Row{"email": "teacher2@example.com", "password": "test123"}, 200)
	c.request(t, "DELETE", "/api/campus/homework/"+id, p.Row{}, 403)
}
func TestChatPrivateThreadsAndRoles(t *testing.T) {
	c := startCluster(t)
	c.login(t, "student")
	c.request(t, "POST", "/api/campus/messages", p.Row{"recipient_id": 3, "body": "Не дозволено"}, 403)
	c.request(t, "POST", "/api/campus/messages", p.Row{"recipient_id": 6, "body": "Питання викладачу"}, 200)
	c.login(t, "teacher")
	messages := c.request(t, "GET", "/api/campus/messages?peer=2", nil, 200).([]any)
	if len(messages) != 2 {
		t.Fatalf("expected welcome and student message, got %d", len(messages))
	}
	c.request(t, "POST", "/api/campus/messages", p.Row{"recipient_id": 2, "body": "Відповідь викладача"}, 200)
	c.request(t, "POST", "/api/auth/login", p.Row{"email": "anna@demo.example", "password": "demo123"}, 200)
	messages = c.request(t, "GET", "/api/campus/messages?peer=6", nil, 200).([]any)
	if len(messages) != 0 {
		t.Fatal("another student's conversation leaked")
	}
	c.request(t, "GET", "/api/campus/messages?peer=2", nil, 403)
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "owner", "name": "Інший деканат", "email": "other-chat@example.com", "password": "test123", "university": "Інший університет"}, 200)
	c.request(t, "GET", "/api/campus/messages?peer=6", nil, 404)
}
func TestDeanAnnouncementsAttendanceAndAlert(t *testing.T) {
	c := startCluster(t)
	c.login(t, "teacher")
	c.request(t, "POST", "/api/campus/announcements", p.Row{"title": "Не можна", "body": "Текст"}, 403)
	c.request(t, "PUT", "/api/campus/attendance", p.Row{}, 403)
	c.request(t, "PUT", "/api/campus/alert", p.Row{"active": true}, 403)
	c.login(t, "dean")
	notice := c.request(t, "POST", "/api/campus/announcements", p.Row{"title": "Збори групи", "body": "О 15:00"}, 200).(map[string]any)
	c.request(t, "PUT", "/api/campus/alert", p.Row{"active": true}, 200)
	payload := p.Row{"group_id": 1, "day": "2026-12-12", "entries": []p.Row{{"student_id": 2, "status": "present"}, {"student_id": 3, "status": "absent"}}}
	c.request(t, "PUT", "/api/campus/attendance", payload, 200)
	c.request(t, "PUT", "/api/campus/attendance", p.Row{"group_id": 1, "day": "2026-12-12", "entries": []p.Row{{"student_id": 4, "status": "present"}}}, 400)
	list := c.request(t, "GET", "/api/campus/attendance?group=1&day=2026-12-12", nil, 200).([]any)
	if len(list) != 2 {
		t.Fatal("attendance not persisted")
	}
	c.login(t, "student")
	summary := c.request(t, "GET", "/api/campus/summary", nil, 200).(map[string]any)
	if summary["alert_active"] != true || summary["alert_demo"] != true {
		t.Fatal("demo alert missing")
	}
	c.request(t, "PUT", "/api/campus/announcements/"+p.Str(notice["id"])+"/read", p.Row{}, 200)
	c.request(t, "GET", "/api/campus/attendance?group=1&day=2026-12-12", nil, 403)
	c.login(t, "dean")
	c.request(t, "PUT", "/api/campus/alert", p.Row{"active": false}, 200)
}
func TestTeacherGradesAndSubscriptionDraft(t *testing.T) {
	c := startCluster(t)
	c.login(t, "teacher")
	grade := c.request(t, "POST", "/api/grades/", p.Row{"student_id": 2, "subject_id": 2, "value": 5, "day": "2026-12-12", "work": "Захист ДЗ"}, 200).(map[string]any)
	c.request(t, "PUT", "/api/campus/subscription", p.Row{"plan": "plus"}, 403)
	c.login(t, "dean")
	c.request(t, "POST", "/api/auth/teacher-accounts", p.Row{"teacher_id": 1, "email": "second@example.com", "password": "test123"}, 200)
	c.request(t, "POST", "/api/auth/login", p.Row{"email": "second@example.com", "password": "test123"}, 200)
	c.request(t, "DELETE", "/api/grades/"+p.Str(grade["id"]), p.Row{}, 403)
	c.login(t, "dean")
	c.request(t, "PUT", "/api/campus/subscription", p.Row{"plan": "plus", "premium_features": p.Row{"chat": true, "homework": true}}, 200)
	c.login(t, "student")
	sub := c.request(t, "GET", "/api/campus/subscription", nil, 200).(map[string]any)
	if sub["plan"] != "plus" || sub["enforced"] != false || sub["payments_enabled"] != false {
		t.Fatal("subscription must stay non-enforcing draft")
	}
	c.request(t, "GET", "/api/campus/homework", nil, 200)
}
