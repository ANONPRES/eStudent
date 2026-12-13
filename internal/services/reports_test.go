package services

import (
	"context"
	p "estudent/internal/platform"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestGradeScaleMigrationPreservesLegacy(t *testing.T) {
	db, err := p.Open(filepath.Join(t.TempDir(), "old.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE grades(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,student_id INTEGER NOT NULL,subject_id INTEGER NOT NULL,value INTEGER NOT NULL CHECK(value BETWEEN 2 AND 5),day TEXT NOT NULL,work TEXT NOT NULL,author_id INTEGER NOT NULL DEFAULT 0); CREATE INDEX grades_student ON grades(university_id,student_id,day); INSERT INTO grades VALUES(7,1,2,1,5,'2026-12-13','Робота',6);`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = migrateGradeScales(db); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := p.Query(context.Background(), db, "SELECT * FROM grades WHERE id=7")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || p.Num(rows[0]["value"]) != 5 || p.Num(rows[0]["scale"]) != 5 || p.Num(rows[0]["author_id"]) != 6 {
		t.Fatal(rows)
	}
	if _, err = db.Exec("INSERT INTO grades(university_id,student_id,subject_id,value,scale,day,work) VALUES(1,2,1,95,100,'2026-12-13','Бали')"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO grades(university_id,student_id,subject_id,value,scale,day,work) VALUES(1,2,1,95,5,'2026-12-13','Невірно')"); err == nil {
		t.Fatal("invalid legacy value accepted")
	}
	var integrity string
	db.QueryRow("PRAGMA integrity_check").Scan(&integrity)
	if integrity != "ok" {
		t.Fatal(integrity)
	}
}
func TestNaturalLanguageStudentReportUsesRealHundredPointGrades(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.JSON(w, 200, p.Row{"message": p.Row{"content": `{"answer":"Відомість","intent":"answer","filter":{"group_id":2,"subject_id":2,"min_grade":2,"max_grade":5,"scale":5,"missing":true}}`}, "done": true})
	}))
	defer model.Close()
	t.Setenv("OLLAMA_URL", model.URL)
	c := startCluster(t)
	c.login(t, "dean")
	for student, score := range map[int]int{2: 95, 3: 90, 4: 99} {
		c.request(t, "POST", "/api/grades/", p.Row{"student_id": student, "subject_id": 1, "scale": 100, "value": score, "day": "2026-12-13", "work": "Підсумкова"}, 200)
	}
	c.request(t, "POST", "/api/grades/", p.Row{"student_id": 2, "subject_id": 1, "scale": 100, "value": 101, "day": "2026-12-13", "work": "Помилка"}, 400)
	c.request(t, "POST", "/api/grades/", p.Row{"student_id": 2, "subject_id": 1, "scale": 100, "value": 90.5, "day": "2026-12-13", "work": "Помилка"}, 400)
	c.login(t, "student")
	c.request(t, "POST", "/api/campus/homework/1/submission", p.Row{"body": "SELECT 1;", "link": ""}, 200)
	c.login(t, "teacher")
	response := c.request(t, "POST", "/api/assistant/chat", p.Row{"task": "auto", "message": "Дай список студентів з оцінками вище 90"}, 200).(map[string]any)
	result := response["result"].(map[string]any)
	report := result["report"].([]any)
	if len(report) != 2 || result["report_scale"] != float64(100) || result["report_mode"] != "any" {
		t.Fatal(result)
	}
	for _, r := range report {
		row := r.(map[string]any)
		if row["student_id"] == float64(3) || row["score"].(float64) <= 90 {
			t.Fatal("strict above-90 filter ignored", report)
		}
	}
	c.login(t, "student")
	c.request(t, "POST", "/api/assistant/chat", p.Row{"task": "auto", "message": "Дай список студентів з оцінками вище 90"}, 403)
	c.request(t, "POST", "/api/grades/", p.Row{"student_id": 2, "subject_id": 1, "scale": 100, "value": 99, "day": "2026-12-13", "work": "Без прав"}, 403)
}
func TestReportOperatorsAndSeparateScales(t *testing.T) {
	students := []p.Row{{"id": 1, "name": "А", "group_id": 1}, {"id": 2, "name": "Б", "group_id": 1}, {"id": 3, "name": "В", "group_id": 1}}
	grades := []p.Row{{"student_id": 1, "value": 95, "scale": 100}, {"student_id": 1, "value": 50, "scale": 100}, {"student_id": 2, "value": 90, "scale": 100}, {"student_id": 3, "value": 5, "scale": 5}}
	cases := []struct {
		q    string
		want int
	}{{"Список студентів з оцінками вище 90", 1}, {"Список студентів з оцінками від 90", 2}, {"Список студентів з оцінками не вище 90", 2}, {"Список студентів з середнім балом вище 90", 0}, {"Список студентів з оцінками нижче 1 за 100-бальною шкалою", 0}}
	for _, tc := range cases {
		f := explicitReportFilter(tc.q, nil, p.Row{}, grades)
		rows := buildReport(students, grades, p.Row{}, f)
		if len(rows) != tc.want {
			t.Errorf("%s: got %d want %d; filter=%+v", tc.q, len(rows), tc.want, f)
		}
	}
}
