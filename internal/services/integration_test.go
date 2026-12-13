package services

import (
	"bytes"
	"encoding/json"
	p "estudent/internal/platform"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cluster struct {
	base    string
	apps    map[string]*p.App
	servers map[string]*httptest.Server
	client  *http.Client
}

func startCluster(t *testing.T) *cluster {
	t.Helper()
	dir := t.TempDir()
	if err := Bootstrap(dir, "", true); err != nil {
		t.Fatal(err)
	}
	c := &cluster{apps: map[string]*p.App{}, servers: map[string]*httptest.Server{}}
	secret := strings.Repeat("test-secret-", 4)
	for name, schema := range Schemas {
		a, err := p.New(p.Config{Service: name, DBPath: filepath.Join(dir, name, name+".sqlite"), Secret: secret, Demo: true}, schema)
		if err != nil {
			t.Fatal(err)
		}
		c.apps[name] = a
		switch name {
		case "identity":
			Identity(a)
		case "directory":
			Directory(a)
		case "schedule":
			Schedule(a)
		case "grades":
			Grades(a)
		case "campus":
			Campus(a)
		case "assistant":
			Assistant(a)
		}
		c.servers[name] = httptest.NewServer(a.Mux)
	}
	for _, a := range c.apps {
		a.IdentityURL = c.servers["identity"].URL
		a.DirectoryURL = c.servers["directory"].URL
		a.ScheduleURL = c.servers["schedule"].URL
		a.GradesURL = c.servers["grades"].URL
		a.CampusURL = c.servers["campus"].URL
		a.AssistantURL = c.servers["assistant"].URL
	}
	cfg := p.Config{Secret: secret, IdentityURL: c.servers["identity"].URL, DirectoryURL: c.servers["directory"].URL, ScheduleURL: c.servers["schedule"].URL, GradesURL: c.servers["grades"].URL, CampusURL: c.servers["campus"].URL, AssistantURL: c.servers["assistant"].URL, WebDir: "../../web"}
	gateway := httptest.NewServer(Gateway(cfg))
	c.base = gateway.URL
	jar, _ := cookiejar.New(nil)
	c.client = &http.Client{Jar: jar, Timeout: 10 * time.Second}
	t.Cleanup(func() {
		gateway.Close()
		for name, s := range c.servers {
			s.Close()
			c.apps[name].DB.Close()
		}
	})
	return c
}
func (c *cluster) request(t *testing.T, method, path string, data p.Row, want int) any {
	t.Helper()
	var body io.Reader
	if data != nil {
		b, _ := json.Marshal(data)
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if method != "GET" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", c.base)
	}
	res, err := c.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, res.StatusCode, want, b)
	}
	var value any
	_ = json.Unmarshal(b, &value)
	return value
}
func (c *cluster) login(t *testing.T, role string) {
	c.request(t, "POST", "/api/auth/demo/"+role, p.Row{}, 200)
}
func TestRegistrationAndTenantIsolation(t *testing.T) {
	c := startCluster(t)
	c.request(t, "GET", "/api/auth/me", nil, 401)
	c.login(t, "student")
	c.request(t, "POST", "/api/directory/groups", p.Row{"name": "Немає прав", "course": 1}, 403)
	c.request(t, "DELETE", "/api/grades/1", p.Row{}, 403)
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "owner", "name": "Іван Коваль", "email": "ivan@example.com", "password": "test123", "university": "Новий університет"}, 200)
	c.request(t, "GET", "/api/schedule/?group=1&from=2026-01-01&to=2027-01-01", nil, 404)
	c.request(t, "PUT", "/api/directory/groups/1", p.Row{"name": "Чужа група", "course": 1}, 404)
	c.request(t, "DELETE", "/api/grades/1", p.Row{}, 404)
	c.request(t, "POST", "/api/grades/", p.Row{"student_id": 2, "subject_id": 1, "day": "2026-12-09", "value": 5, "work": "Чужа оцінка"}, 404)
	group := c.request(t, "POST", "/api/directory/groups", p.Row{"name": "ТЕСТ-101", "course": 1}, 200).(map[string]any)
	me := c.request(t, "GET", "/api/auth/me", nil, 200).(map[string]any)
	code := me["university"].(map[string]any)["code"].(string)
	c.request(t, "POST", "/api/auth/logout", p.Row{}, 200)
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "student", "name": "Олена Коваль", "email": "olena@example.com", "password": "test123", "code": code, "group_id": 1}, 404)
	c.request(t, "POST", "/api/auth/register", p.Row{"mode": "student", "name": "Олена Коваль", "email": "olena@example.com", "password": "test123", "code": code, "group_id": group["id"]}, 200)
	grades := c.request(t, "GET", "/api/grades/", nil, 200).([]any)
	if len(grades) != 0 {
		t.Fatal("new student can see someone else's grades")
	}
	c.request(t, "POST", "/api/auth/logout", p.Row{}, 200)
	c.request(t, "POST", "/api/auth/login", p.Row{"email": "olena@example.com", "password": "test123"}, 200)
}
func TestScheduleConflictsGradesAndGroupTransfer(t *testing.T) {
	c := startCluster(t)
	c.login(t, "owner")
	monday := time.Now().UTC().AddDate(0, 0, -(int(time.Now().UTC().Weekday())+6)%7)
	day := monday.Format("2006-01-02")
	sat := monday.AddDate(0, 0, 5).Format("2006-01-02")
	c.request(t, "POST", "/api/schedule/", p.Row{"group_id": 2, "subject_id": 1, "teacher_id": 1, "day": day, "slot": 0, "room": "200", "kind": "Лекція"}, 409)
	lesson := p.Row{"group_id": 1, "subject_id": 2, "teacher_id": 2, "day": sat, "slot": 4, "room": "999", "kind": "Практика"}
	saved := c.request(t, "POST", "/api/schedule/", lesson, 200).(map[string]any)
	id := p.Str(saved["id"])
	lesson["room"] = "888"
	c.request(t, "PUT", "/api/schedule/"+id, lesson, 200)
	c.request(t, "DELETE", "/api/directory/teachers/2", p.Row{}, 409)
	grade := p.Row{"student_id": 2, "subject_id": 1, "value": 5, "day": day, "work": "Підсумкова робота"}
	c.request(t, "POST", "/api/grades/", grade, 200)
	grade["value"] = 9
	c.request(t, "POST", "/api/grades/", grade, 400)
	c.login(t, "student")
	all := c.request(t, "GET", "/api/grades/", nil, 200).([]any)
	found := false
	for _, row := range all {
		g := row.(map[string]any)
		if p.Num(g["student_id"]) != 2 {
			t.Fatal("student grade leak")
		}
		if g["work"] == "Підсумкова робота" {
			found = true
		}
	}
	if !found {
		t.Fatal("new grade missing")
	}
	c.login(t, "owner")
	c.request(t, "PUT", "/api/auth/students/2", p.Row{"group_id": 2}, 200)
	c.login(t, "student")
	lessons := c.request(t, "GET", "/api/schedule/?group=1&from="+day+"&to="+sat, nil, 200).([]any)
	if len(lessons) > 0 {
		t.Fatal("student kept access to old group")
	}
	c.login(t, "owner")
	c.request(t, "DELETE", "/api/schedule/"+id, p.Row{}, 200)
}
func TestGatewaySecurityAndServiceFailure(t *testing.T) {
	c := startCluster(t)
	c.login(t, "owner")
	c.request(t, "GET", "/api/auth/internal/users/1", nil, 404)
	req, _ := http.NewRequest("POST", c.base+"/api/auth/logout", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://foreign.example")
	res, err := c.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("cross-origin mutation accepted")
	}
	req, _ = http.NewRequest("GET", c.servers["identity"].URL+"/internal/users/1", nil)
	res, err = c.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("internal API is public")
	}
	c.servers["directory"].Close()
	c.request(t, "GET", "/api/directory/", nil, 503)
	c.request(t, "GET", "/api/auth/me", nil, 200)
	c.request(t, "GET", "/healthz", nil, 503)
}
func TestBootstrapIdempotentAndLegacyPasswords(t *testing.T) {
	dir := t.TempDir()
	if err := Bootstrap(dir, "", true); err != nil {
		t.Fatal(err)
	}
	if err := Bootstrap(dir, "", true); err != nil {
		t.Fatal(err)
	}
	db, err := p.Open(filepath.Join(dir, "identity", "identity.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	var hash string
	if err = db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 6 {
		t.Fatalf("duplicate seeds: %d", count)
	}
	if err = db.QueryRow("SELECT password FROM users WHERE id=2").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !p.Password(hash, "demo123") || p.Password(hash, "wrong") {
		t.Fatal("scrypt verification failed")
	}
}
