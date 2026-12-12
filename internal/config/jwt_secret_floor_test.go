// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadJWTSecret_RejectsWeakSecret pins the F-J1 fix: an operator-set
// JWT_SECRET below the 16-byte (128-bit) floor is rejected (returns empty, which
// makes the gateway generate a strong random secret instead) rather than being
// used verbatim for HS256 signing.
func TestLoadJWTSecret_RejectsWeakSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "secret") // 6 bytes — far below the floor
	got := loadJWTSecret(nil, t.TempDir())
	if got == "secret" {
		t.Fatal("weak JWT_SECRET was used verbatim; want it rejected so a strong random secret is generated")
	}
}

// TestLoadJWTSecret_AcceptsStrongSecret pins that a sufficiently long
// operator-set secret is honoured (an operator who deliberately sets a 16+ byte
// secret keeps control of it).
func TestLoadJWTSecret_AcceptsStrongSecret(t *testing.T) {
	strong := "this-is-a-strong-secret-key!!" // 29 bytes — above the 16-byte floor
	t.Setenv("JWT_SECRET", strong)
	got := loadJWTSecret(nil, t.TempDir())
	if got != strong {
		t.Fatalf("strong JWT_SECRET not honoured: got %d bytes, want the %d-byte secret verbatim", len(got), len(strong))
	}
}

// TestLoadJWTSecret_RegeneratesWeakPersistedSecret pins the migration path for
// a weak jwt-secret copied with an existing data directory. The replacement is
// persisted; only old session cookies are invalidated, while the dashboard
// password in SQLite remains available for a fresh login.
func TestLoadJWTSecret_RegeneratesWeakPersistedSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	dir := t.TempDir()
	secretFile := filepath.Join(dir, "jwt-secret")
	if err := os.WriteFile(secretFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := loadJWTSecret(nil, dir)
	if len(got) < minJWTSecretBytes {
		t.Fatalf("regenerated secret length = %d, want at least %d", len(got), minJWTSecretBytes)
	}
	persisted, err := os.ReadFile(secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(persisted) != got {
		t.Fatal("regenerated secret was not persisted")
	}
}

// TestLoadJWTSecret_PreservesStrongPersistedSecret ensures an existing strong
// secret is returned byte-for-byte, preserving current dashboard sessions.
func TestLoadJWTSecret_PreservesStrongPersistedSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	dir := t.TempDir()
	strong := "0123456789abcdef0123456789abcdef\n"
	if err := os.WriteFile(filepath.Join(dir, "jwt-secret"), []byte(strong), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadJWTSecret(nil, dir); got != strong {
		t.Fatalf("strong persisted secret changed: got %q, want exact bytes %q", got, strong)
	}
}
