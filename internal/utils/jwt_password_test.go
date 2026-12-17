package utils

import (
	"testing"

	"lms-arya-backend/internal/models"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !CheckPassword(hash, "secret123") {
		t.Fatal("expected CheckPassword to return true for matching password")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("expected CheckPassword to return false for wrong password")
	}
}

func TestGenerateAndParseToken(t *testing.T) {
	secret := "test-jwt-secret"
	token, err := GenerateToken(42, "admin@lms.sch.id", models.RoleAdmin, secret, 24)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := ParseToken(token, secret)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}
	if claims.UserID != 42 || claims.Email != "admin@lms.sch.id" || claims.Role != models.RoleAdmin {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := ParseToken(token, "wrong-secret"); err == nil {
		t.Fatal("expected ParseToken to fail with wrong secret")
	}
}
