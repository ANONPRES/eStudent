package platform

import (
	"strings"
	"testing"
	"time"
)

func TestSignedSession(t *testing.T) {
	secret := strings.Repeat("secret", 8)
	token := Sign(secret, User{ID: 2, UniversityID: 1, Role: "student"})
	u, err := Verify(secret, token)
	if err != nil || u.ID != 2 {
		t.Fatal("valid token rejected")
	}
	if _, err = Verify(secret+"bad", token); err == nil {
		t.Fatal("wrong secret accepted")
	}
	if _, err = Verify(secret, token+"x"); err == nil {
		t.Fatal("tampered token accepted")
	}
	if u.Expires < time.Now().Unix() {
		t.Fatal("expired")
	}
}
