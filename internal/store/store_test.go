package store

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestStore(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, _ := s.List()
	if len(l) != 8 || l[0].Name != "Main" || l[7].Slot != 8 {
		t.Fatalf("seed: %+v", l)
	}
	p, err := s.Create("Pulpit", 0)
	if err != nil || p.Slot != 9 || p.Sort != 8 {
		t.Fatalf("create: %+v %v", p, err)
	}
	if _, err := s.Create("Dup", 9); err == nil {
		t.Fatal("duplicate slot accepted")
	}
	n := "Pulpit Wide"
	p, _ = s.Update(p.ID, &n, map[string]any{"iris": "F2.8"}, true)
	if p.Name != n || p.Exposure["iris"] != "F2.8" {
		t.Fatalf("update: %+v", p)
	}
	l, _ = s.Reorder([]int64{p.ID, l[0].ID})
	if l[0].ID != p.ID {
		t.Fatalf("reorder: %+v", l[0])
	}
	if ok, _ := s.Delete(p.ID); !ok {
		t.Fatal("delete")
	}
	if g, _ := s.Get(p.ID); g != nil {
		t.Fatal("still there")
	}
}

// The Python build's presets.db must open as-is (same schema).
func TestOpensPythonDB(t *testing.T) {
	src, err := os.ReadFile("../../server/data/presets.db")
	if err != nil {
		t.Skip("no Python presets.db in this checkout")
	}
	dst := filepath.Join(t.TempDir(), "presets.db")
	if err := os.WriteFile(dst, src, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, err := s.List()
	if err != nil || len(l) == 0 {
		t.Fatalf("list: %v %v", l, err)
	}
	t.Logf("python db: %d presets, first %q slot %d", len(l), l[0].Name, l[0].Slot)
}

func TestNamesUniqueAndReservedSlots(t *testing.T) {
	s, err := OpenSeeded(filepath.Join(t.TempDir(), "p.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := s.Create("Piano", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("piano", 0); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name: %v", err)
	}
	b, _ := s.Create("Band", 0)
	if _, err := s.Update(b.ID, ptr("PIANO"), nil, false); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("rename onto another preset: %v", err)
	}
	if p, err := s.Update(a.ID, ptr("piano"), nil, false); err != nil || p.Name != "piano" {
		t.Fatalf("a preset may change its own case: %v %v", p, err)
	}
	// Auto slots skip the camera's special presets 90-99.
	for i := 3; i <= 100; i++ {
		p, err := s.Create("p"+strconv.Itoa(i), 0)
		if err != nil {
			t.Fatal(err)
		}
		if Reserved(p.Slot) {
			t.Fatalf("preset %d got reserved slot %d", i, p.Slot)
		}
		if i == 90 && p.Slot != 100 {
			t.Fatalf("90th preset: slot %d, want 100", p.Slot)
		}
	}
	for i := 101; i <= 117; i++ {
		if _, err := s.Create("q"+strconv.Itoa(i), 0); err != nil {
			t.Fatalf("preset %d: %v", i, err)
		}
	}
	if _, err := s.Create("one too many", 0); !errors.Is(err, ErrSlotsFull) {
		t.Fatalf("118th preset: %v", err)
	}
}

func ptr(s string) *string { return &s }
