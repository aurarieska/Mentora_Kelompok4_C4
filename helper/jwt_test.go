package helper

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testSecret = "super-secret-jwt-key-minimal-32-chars"
	testIssuer = "mentora"
)

func TestAccessTokenHS256(t *testing.T) {
	tok, err := GenerateAccessToken(42, "peserta", testSecret, testIssuer, 15)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	claims, err := ParseAccessToken(tok, testSecret, testIssuer)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims.UserID != 42 || claims.Role != "peserta" || claims.Subject != "42" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestParseAccessToken_RejectsNonHS256(t *testing.T) {
	noneTok := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{
		UserID: 1,
		Role:   "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
		},
	})
	noneStr, err := noneTok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign alg none: %v", err)
	}
	if _, err := ParseAccessToken(noneStr, testSecret, testIssuer); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("alg=none err = %v, want ErrTokenInvalid", err)
	}

	hs512Tok := jwt.NewWithClaims(jwt.SigningMethodHS512, Claims{
		UserID: 1,
		Role:   "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
		},
	})
	hs512Str, err := hs512Tok.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign hs512: %v", err)
	}
	if _, err := ParseAccessToken(hs512Str, testSecret, testIssuer); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("alg=HS512 err = %v, want ErrTokenInvalid", err)
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	rsTok := jwt.NewWithClaims(jwt.SigningMethodRS256, Claims{
		UserID: 1,
		Role:   "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
		},
	})
	rsStr, err := rsTok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign rs256: %v", err)
	}
	if _, err := ParseAccessToken(rsStr, testSecret, testIssuer); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("alg=RS256 err = %v, want ErrTokenInvalid", err)
	}
}

func TestParseAccessToken_Expired(t *testing.T) {
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: 7,
		Role:   "peserta",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "7",
			Issuer:    testIssuer,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-20 * time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-5 * time.Minute)),
		},
	})
	signed, err := tok.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}

	if _, err := ParseAccessToken(signed, testSecret, testIssuer); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("expired token err = %v, want ErrTokenExpired", err)
	}
}

func TestParseAccessToken_WrongSecretOrIssuer(t *testing.T) {
	signed, err := GenerateAccessToken(7, "peserta", testSecret, testIssuer, 15)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	if _, err := ParseAccessToken(signed, "another-secret-key-at-least-32-chars", testIssuer); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("wrong secret err = %v, want ErrTokenInvalid", err)
	}
	if _, err := ParseAccessToken(signed, testSecret, "wrong-issuer"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("wrong issuer err = %v, want ErrTokenInvalid", err)
	}
}
