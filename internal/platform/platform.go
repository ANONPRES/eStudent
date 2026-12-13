package platform

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
	_ "modernc.org/sqlite"
)

type Row map[string]any
type User struct {
	ID           int64  `json:"id"`
	UniversityID int64  `json:"university_id"`
	GroupID      int64  `json:"group_id"`
	Role         string `json:"role"`
	DemoSession  string `json:"demo_session,omitempty"`
	Expires      int64  `json:"exp"`
}
type Config struct {
	Service, Addr, DBPath, Secret, IdentityURL, DirectoryURL, ScheduleURL, GradesURL, CampusURL, AssistantURL, WebDir string
	Demo                                                                                                              bool
}
type App struct {
	Config
	DB     *sql.DB
	Client *http.Client
	Mux    *http.ServeMux
}
type Fault struct {
	Status  int
	Message string
}

func Fail(status int, message string) { panic(Fault{status, message}) }
func Check(err error) {
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			Fail(404, "Запис не знайдено.")
		}
		log.Printf("operation failed: %v", err)
		Fail(500, "Не вдалося виконати дію. Спробуйте ще раз.")
	}
}
func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;")
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func New(cfg Config, schema string) (*App, error) {
	if len(cfg.Secret) < 32 {
		return nil, fmt.Errorf("AUTH_SECRET must contain at least 32 characters")
	}
	db, err := Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &App{cfg, db, &http.Client{Timeout: 4 * time.Second}, http.NewServeMux()}, nil
}
func Query(ctx context.Context, db *sql.DB, q string, args ...any) ([]Row, error) {
	rs, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rs.Next() {
		vals := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range vals {
			ptr[i] = &vals[i]
		}
		if err = rs.Scan(ptr...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, k := range cols {
			if b, ok := vals[i].([]byte); ok {
				r[k] = string(b)
			} else {
				r[k] = vals[i]
			}
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
func (a *App) Rows(r *http.Request, q string, args ...any) []Row {
	v, err := Query(r.Context(), a.DB, q, args...)
	Check(err)
	return v
}
func (a *App) One(r *http.Request, q string, args ...any) Row {
	rows := a.Rows(r, q, args...)
	if len(rows) == 0 {
		Fail(404, "Запис не знайдено.")
	}
	return rows[0]
}
func (a *App) Exec(r *http.Request, q string, args ...any) int64 {
	res, err := a.DB.ExecContext(r.Context(), q, args...)
	if err != nil {
		if strings.Contains(err.Error(), "constraint") {
			Fail(409, "Такий запис уже існує або має пов’язані дані.")
		}
		Check(err)
	}
	id, _ := res.LastInsertId()
	return id
}
func Num(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		x, _ := strconv.ParseInt(n, 10, 64)
		return x
	}
	return 0
}
func Str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func Text(m Row, k string) string {
	v := strings.TrimSpace(Str(m[k]))
	if v == "" || utf8.RuneCountInString(v) > 200 {
		Fail(400, "Заповніть обов’язкові поля (до 200 символів).")
	}
	return v
}
func ID(m Row, k string) int64 {
	v := Num(m[k])
	if v <= 0 {
		Fail(400, "Виберіть коректний запис.")
	}
	return v
}
func Body(w http.ResponseWriter, r *http.Request) Row {
	var v Row
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	if err := dec.Decode(&v); err != nil || v == nil {
		Fail(400, "Некоректний запит.")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		Fail(400, "Некоректний запит.")
	}
	return v
}
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func Random() string {
	b := make([]byte, 24)
	_, err := rand.Read(b)
	Check(err)
	return hex.EncodeToString(b)
}
func Hash(password string) string {
	salt := Random()[:16]
	key, err := scrypt.Key([]byte(password), []byte(salt), 32768, 8, 1, 64)
	Check(err)
	return "scrypt:32768:8:1$" + salt + "$" + hex.EncodeToString(key)
}
func Password(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 {
		return false
	}
	params := strings.Split(parts[0], ":")
	if len(params) != 4 || params[0] != "scrypt" {
		return false
	}
	n, _ := strconv.Atoi(params[1])
	r, _ := strconv.Atoi(params[2])
	p, _ := strconv.Atoi(params[3])
	if n != 32768 || r != 8 || p != 1 {
		return false
	}
	want, err := hex.DecodeString(parts[2])
	if err != nil || len(want) != 64 {
		return false
	}
	got, err := scrypt.Key([]byte(password), []byte(parts[1]), n, r, p, 64)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}
func Sign(secret string, u User) string {
	u.Expires = time.Now().Add(7 * 24 * time.Hour).Unix()
	payload, _ := json.Marshal(u)
	part := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(part))
	return part + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func Verify(secret, token string) (User, error) {
	var u User
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return u, errors.New("invalid session")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return u, err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	if !hmac.Equal(mac.Sum(nil), sig) {
		return u, errors.New("invalid signature")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return u, err
	}
	if err = json.Unmarshal(b, &u); err != nil {
		return u, err
	}
	if u.Expires < time.Now().Unix() || u.ID <= 0 || u.UniversityID <= 0 || (u.Role != "owner" && u.Role != "dean" && u.Role != "teacher" && u.Role != "student") {
		return u, errors.New("expired or invalid session")
	}
	return u, nil
}
func (a *App) User(r *http.Request) User {
	cookie, err := r.Cookie("estudent_session")
	if err != nil {
		Fail(401, "Увійдіть до облікового запису.")
	}
	u, err := Verify(a.Secret, cookie.Value)
	if err != nil {
		Fail(401, "Сесія завершилася. Увійдіть ще раз.")
	}
	return u
}
func (a *App) Owner(r *http.Request) User {
	u := a.User(r)
	if u.Role != "owner" && u.Role != "dean" {
		Fail(403, "Дія доступна лише деканату.")
	}
	return u
}
func (a *App) Internal(r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.Secret)) != 1 {
		Fail(403, "Доступ заборонено.")
	}
}
func (a *App) Remote(r *http.Request, base, path string) Row {
	req, err := http.NewRequestWithContext(r.Context(), "GET", base+path, nil)
	Check(err)
	req.Header.Set("Authorization", "Bearer "+a.Secret)
	res, err := a.Client.Do(req)
	if err != nil {
		Fail(503, "Пов’язаний сервіс тимчасово недоступний.")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		Fail(404, "Пов’язаний запис не знайдено.")
	}
	if res.StatusCode != 200 {
		Fail(503, "Не вдалося перевірити пов’язані дані.")
	}
	var v Row
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v) != nil {
		Fail(503, "Некоректна відповідь сервісу.")
	}
	return v
}
func (a *App) Reference(r *http.Request, kind string, id int64, uni int64) Row {
	row := a.Remote(r, a.DirectoryURL, fmt.Sprintf("/internal/%s/%d", kind, id))
	if Num(row["university_id"]) != uni {
		Fail(404, "Запис не знайдено.")
	}
	return row
}
func (a *App) Student(r *http.Request, id, uni int64) Row {
	row := a.Remote(r, a.IdentityURL, fmt.Sprintf("/internal/users/%d", id))
	if Num(row["university_id"]) != uni || Str(row["role"]) != "student" {
		Fail(404, "Студента не знайдено.")
	}
	return row
}
func (a *App) Handle(pattern string, fn http.HandlerFunc) {
	a.Mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if f, ok := v.(Fault); ok {
					JSON(w, f.Status, Row{"error": f.Message})
				} else {
					log.Printf("panic: %v", v)
					JSON(w, 500, Row{"error": "Не вдалося виконати запит."})
				}
			}
		}()
		fn(w, r)
	})
}
func (a *App) Health() {
	a.Handle("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		Check(a.DB.PingContext(r.Context()))
		JSON(w, 200, Row{"status": "ok", "service": a.Service})
	})
}
func Cookie(w http.ResponseWriter, r *http.Request, token string) {
	max := 7 * 24 * 3600
	if token == "" {
		max = -1
	}
	http.SetCookie(w, &http.Cookie{Name: "estudent_session", Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode, MaxAge: max})
}
func RowUser(row Row) User {
	return User{ID: Num(row["id"]), UniversityID: Num(row["university_id"]), GroupID: Num(row["group_id"]), Role: Str(row["role"])}
}
func Public(row Row) Row { delete(row, "password"); return row }
func Date(value string) string {
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		Fail(400, "Укажіть коректну дату.")
	}
	return t.Format("2006-01-02")
}

// JSON requests are forwarded server-to-server; no database is shared by the running services.
func (a *App) Call(ctx context.Context, url string, payload Row) (*http.Response, error) {
	b, _ := json.Marshal(payload)
	r, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	return a.Client.Do(r)
}

func (a *App) Staff(r *http.Request) User {
	u := a.User(r)
	if u.Role != "teacher" && u.Role != "dean" && u.Role != "owner" {
		Fail(403, "Дія доступна лише викладачу або деканату.")
	}
	return u
}
func LongText(m Row, k string, required bool) string {
	v := strings.TrimSpace(Str(m[k]))
	if (required && v == "") || utf8.RuneCountInString(v) > 10000 {
		Fail(400, "Текст має містити від 1 до 10000 символів.")
	}
	return v
}
