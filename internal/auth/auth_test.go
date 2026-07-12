package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestPassword(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "secret123") {
		t.Fatal("password must match")
	}
	if CheckPassword(hash, "wrong") || CheckPassword("invalid hash", "secret123") {
		t.Fatal("invalid password must not match")
	}
}

func TestJWT(t *testing.T) {
	token, err := SignToken("secret", 42, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := ParseToken("secret", token)
	if err != nil || userID != 42 {
		t.Fatalf("parse token: id=%d err=%v", userID, err)
	}
	if _, err := ParseToken("wrong", token); err == nil {
		t.Fatal("wrong secret must fail")
	}
	if _, err := ParseToken("secret", "not-a-token"); err == nil {
		t.Fatal("malformed token must fail")
	}
}

func TestJWTRejectsExpiredAndInvalidSubject(t *testing.T) {
	expired, err := SignToken("secret", 1, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken("secret", expired); err == nil {
		t.Fatal("expired token must fail")
	}

	zero, err := SignToken("secret", 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken("secret", zero); err == nil {
		t.Fatal("zero subject must fail")
	}

	claims := jwt.RegisteredClaims{Subject: "1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	wrongMethod, err := jwt.NewWithClaims(jwt.SigningMethodHS384, claims).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken("secret", wrongMethod); err == nil {
		t.Fatal("unexpected signing method must fail")
	}
}
