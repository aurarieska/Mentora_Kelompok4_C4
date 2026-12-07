package helper

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("Rahasia123")
	if err != nil {
		t.Fatalf("hash password failed: %v", err)
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("read bcrypt cost failed: %v", err)
	}
	if cost != BcryptCost {
		t.Fatalf("cost = %d, want %d", cost, BcryptCost)
	}

	if !VerifyPassword(hash, "Rahasia123") {
		t.Fatal("expected valid password to match hash")
	}
	if VerifyPassword(hash, "Salah123") {
		t.Fatal("expected wrong password to fail verification")
	}
}

func TestVerifyDummyPassword(t *testing.T) {
	cost, err := bcrypt.Cost(dummyPasswordHash)
	if err != nil {
		t.Fatalf("dummy hash invalid: %v", err)
	}
	if cost != BcryptCost {
		t.Fatalf("dummy cost = %d, want %d", cost, BcryptCost)
	}
	VerifyDummyPassword("any-password")
}

func TestGenerateRefreshToken(t *testing.T) {
	p1, h1, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("generate token 1: %v", err)
	}
	p2, h2, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("generate token 2: %v", err)
	}

	if len(p1) != 64 || len(h1) != 64 {
		t.Fatalf("unexpected lengths plain=%d hash=%d", len(p1), len(h1))
	}
	if p1 == p2 || h1 == h2 {
		t.Fatal("expected unique random tokens")
	}
	if HashToken(p1) != h1 {
		t.Fatal("hash mismatch for plain token")
	}
}
