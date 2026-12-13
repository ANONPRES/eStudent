package services

import (
	"encoding/json"
	p "estudent/internal/platform"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAssistantContextAndPrivateDemoSessions(t *testing.T) {
	var payload p.Row
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			p.JSON(w, 200, p.Row{"models": []p.Row{{"name": "qwen3:4b"}}})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		p.JSON(w, 200, p.Row{"message": p.Row{"content": `{"answer":"Розберімо конспект.","intent":"flashcards","cards":[{"front":"SQL","back":"Мова запитів"}],"report":[{"name":"Вигаданий"}]}`}, "done": true, "prompt_eval_count": 120, "eval_count": 30})
	}))
	defer model.Close()
	t.Setenv("OLLAMA_URL", model.URL)
	c := startCluster(t)
	c.login(t, "student")
	note := c.request(t, "POST", "/api/assistant/notes", p.Row{"title": "Приватний SQL", "body": "SELECT повертає рядки"}, 200).(map[string]any)
	c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Зроби картки", "task": "flashcards", "note_id": note["id"]}, 200)
	raw, _ := json.Marshal(payload)
	if !strings.Contains(string(raw), "SELECT повертає рядки") || !strings.Contains(string(raw), "student") {
		t.Fatal("missing authorized context")
	}
	if strings.Contains(string(raw), "anna@demo.example") {
		t.Fatal("email unnecessary in context")
	}
	c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Поясни цю картку докладніше", "task": "auto"}, 200)
	messages := payload["messages"].([]any)
	last := messages[len(messages)-1].(map[string]any)
	if last["role"] != "user" || last["content"] != "Поясни цю картку докладніше" {
		t.Fatal("latest user message is not the final turn")
	}
	prior := messages[len(messages)-2].(map[string]any)["content"].(string)
	if strings.HasPrefix(prior, "{") || strings.Contains(prior, `"intent"`) {
		t.Fatal("history contains response protocol instead of readable context")
	}
	historyPayload, _ := json.Marshal(payload)
	if !strings.Contains(string(historyPayload), "Мова запитів") {
		t.Fatal("structured study-card context was lost")
	}
	status := c.request(t, "GET", "/api/assistant/status", nil, 200).(map[string]any)
	h := status["history"].([]any)
	if len(h) != 2 {
		t.Fatal("history missing")
	}
	if strings.Contains(h[0].(map[string]any)["structured"].(string), "Вигаданий") {
		t.Fatal("model cannot inject computed report")
	}
	c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Відомість", "task": "report"}, 403)
	c.login(t, "student") // same public persona, new browser session scope
	if notes := c.request(t, "GET", "/api/assistant/notes", nil, 200).([]any); len(notes) != 0 {
		t.Fatal("demo notes leaked")
	}
	c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Чужий конспект", "note_id": note["id"]}, 404)
	c.request(t, "DELETE", "/api/assistant/notes/"+jsonID(note["id"]), p.Row{}, 404)
}
func jsonID(v any) string { b, _ := json.Marshal(v); return string(b) }
func TestAssistantBaseGateAndRequests(t *testing.T) {
	c := startCluster(t)
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "owner", "name": "Леся Коваль", "email": "ordinary@demo.example", "password": "test123", "university": "Університет заявок"}, 200)
	plan := c.request(t, "GET", "/api/assistant/plan", nil, 200).(map[string]any)
	if plan["ai_enabled"] != false || plan["demo"] != false {
		t.Fatal("Base must not enable model, including reserved-looking emails")
	}
	c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Привіт"}, 402)
	c.request(t, "PUT", "/api/assistant/internal/plan", p.Row{"plan": "pro"}, 404)
	c.request(t, "PUT", "/api/assistant/routes", p.Row{"certificate": "Студентський відділ", "academic_record": "Навчальний відділ", "agreement": "Юридичний відділ", "other": "Деканат"}, 200)
	c.request(t, "POST", "/api/assistant/faq", p.Row{"question": "Як отримати довідку?", "answer": "Надішліть заявку через кабінет."}, 200)
	request := c.request(t, "POST", "/api/assistant/requests", p.Row{"category": "certificate", "purpose": "Для стипендії"}, 200).(map[string]any)
	if request["department"] != "Студентський відділ" {
		t.Fatal("routing ignored")
	}
	id := jsonID(request["id"])
	c.request(t, "GET", "/api/assistant/requests/"+id+"/document", nil, 409)
	c.request(t, "PUT", "/api/assistant/requests/"+id, p.Row{"status": "rejected", "reply": "", "department": "Деканат"}, 400)
	c.request(t, "PUT", "/api/assistant/requests/"+id, p.Row{"status": "approved", "reply": "Погоджено", "department": "Студентський відділ"}, 200)
	c.request(t, "GET", "/api/assistant/requests/"+id+"/document", nil, 200)
	c.request(t, "PUT", "/api/assistant/requests/"+id, p.Row{"status": "rejected", "reply": "Повторно", "department": "Деканат"}, 409)
	c.login(t, "student")
	c.request(t, "GET", "/api/assistant/requests/"+id+"/document", nil, 404)
	c.request(t, "PUT", "/api/assistant/routes", p.Row{}, 403)
	c.request(t, "POST", "/api/assistant/faq", p.Row{}, 403)
}
func TestDocumentRequestStudentToDean(t *testing.T) {
	c := startCluster(t)
	c.login(t, "student")
	request := c.request(t, "POST", "/api/assistant/requests", p.Row{"category": "academic_record", "purpose": "Для участі в обміні"}, 200).(map[string]any)
	id := jsonID(request["id"])
	c.request(t, "PUT", "/api/assistant/requests/"+id, p.Row{"status": "approved"}, 403)
	c.login(t, "dean")
	list := c.request(t, "GET", "/api/assistant/requests", nil, 200).([]any)
	if len(list) != 1 {
		t.Fatal("dean must see requests from student demo sessions")
	}
	c.request(t, "PUT", "/api/assistant/requests/"+id, p.Row{"status": "approved", "reply": "Підготовлено", "department": "Навчальний відділ"}, 200)
}
func TestReportUsesActualSubmissionsAndGrades(t *testing.T) {
	students := []p.Row{{"id": 1, "group_id": 2, "name": "Олена"}, {"id": 2, "group_id": 2, "name": "Петро"}}
	grades := []p.Row{{"student_id": 1, "value": 3}, {"student_id": 1, "value": 5}}
	homework := p.Row{"assignments": []any{map[string]any{"id": int64(4), "group_id": int64(2)}}, "submissions": []any{map[string]any{"assignment_id": int64(4), "student_id": int64(2)}}}
	report := buildReport(students, grades, homework, &AIFilter{GroupID: 2, MinGrade: 3, MaxGrade: 4, Missing: true})
	if len(report) != 1 || report[0]["name"] != "Олена" || report[0]["average"] != float64(4) || report[0]["missing_homework"] != 1 {
		t.Fatalf("incorrect report: %#v", report)
	}
}

func TestGreetingDoesNotExposeUnrelatedRequestDraft(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.JSON(w, 200, p.Row{"message": p.Row{"content": `{"answer":"Привіт! Чим можу допомогти?","intent":"answer","request_draft":{"category":"academic_record","purpose":"consultation"},"quiz":[{"question":"Зайве","options":["А","Б","В","Г"],"correct":0,"explanation":""}],"cards":[{"front":"Зайве","back":"Зайве"}]}`}, "done": true})
	}))
	defer model.Close()
	t.Setenv("OLLAMA_URL", model.URL)
	c := startCluster(t)
	c.login(t, "student")
	result := c.request(t, "POST", "/api/assistant/chat", p.Row{"message": "Привіт", "task": "auto"}, 200).(map[string]any)["result"].(map[string]any)
	for _, key := range []string{"request_draft", "cards", "quiz", "report"} {
		if _, exists := result[key]; exists {
			t.Fatalf("greeting contains unsolicited %s: %#v", key, result)
		}
	}
}
