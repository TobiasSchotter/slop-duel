package decks_test

import (
	"path/filepath"
	"testing"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
)

func TestCuratedDecksAllValid(t *testing.T) {
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	all := decks.CuratedDecks()
	if len(all) < 12 {
		t.Fatalf("expected at least 12 curated decks, got %d", len(all))
	}

	for _, d := range all {
		if len(d.Main) < 40 || len(d.Main) > 60 {
			t.Errorf("deck %s has invalid main deck size %d", d.ID, len(d.Main))
		}
		if len(d.Extra) > 15 {
			t.Errorf("deck %s has invalid extra deck size %d", d.ID, len(d.Extra))
		}
		for _, code := range append(append([]uint32(nil), d.Main...), d.Extra...) {
			if _, ok := cat.Get(code); !ok {
				t.Errorf("deck %s references missing card ID %d", d.ID, code)
			}
		}

		// Round-trip .ydk
		ydk := decks.FormatYDK(d)
		m, ex, sd := decks.ParseYDK(ydk)
		if len(m) != len(d.Main) || len(ex) != len(d.Extra) || len(sd) != len(d.Side) {
			t.Errorf("deck %s ydk roundtrip mismatch", d.ID)
		}
	}

	// Store CRUD check
	store, err := decks.OpenStore(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	saved, err := store.SaveCustom("", "Test Custom", "Desc", all[0].Main, all[0].Extra, nil)
	if err != nil {
		t.Fatalf("save custom: %v", err)
	}
	got, ok := store.Get(saved.ID)
	if !ok || len(got.Main) != len(all[0].Main) {
		t.Fatalf("get custom failed: ok=%v", ok)
	}
	if !store.DeleteCustom(saved.ID) {
		t.Fatalf("delete custom returned false")
	}
}
