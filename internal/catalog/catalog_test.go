package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveEffectStringV11(t *testing.T) {
	dbPath := filepath.Join("..", "..", "data", "cards_i18n.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Skip("data/cards_i18n.db not present")
	}
	cat, err := Open(dbPath, filepath.Join("..", "..", "data", "art"))
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	// EDOPro v11 aux.Stringid(code, idx) == (code << 20) | (idx & 0xfffff)
	// Dark-Eyes Illusionist Faceless Mage (34314989)
	opt1 := (uint64(34314989) << 20) | 1
	opt2 := (uint64(34314989) << 20) | 2
	if got := cat.ResolveEffectString(opt1); got == "" {
		t.Fatalf("expected non-empty string for Faceless Mage opt 1, got empty")
	} else {
		t.Logf("Faceless Mage opt1: %q", got)
	}
	if got := cat.ResolveEffectString(opt2); got == "" {
		t.Fatalf("expected non-empty string for Faceless Mage opt 2, got empty")
	} else {
		t.Logf("Faceless Mage opt2: %q", got)
	}

	// Perfect Toon World (7293697) banish-dodge prompt
	ptw := (uint64(7293697) << 20) | 1
	if got := cat.ResolveEffectString(ptw); got == "" {
		t.Fatalf("expected non-empty string for Perfect Toon World opt 1, got empty")
	} else {
		t.Logf("Perfect Toon World opt1: %q", got)
	}

	// Bare system string ID
	if got := cat.ResolveEffectString(1152); got == "" {
		t.Fatalf("expected system string for 1152")
	}
}
