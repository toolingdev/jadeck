package api

import (
	"strconv"
	"strings"
	"testing"
)

// Renaming a preset carries its macros along; deleting one a macro uses
// needs ?force=1; names stay unique; reserved slots are refused.
func TestPresetEditsKeepMacros(t *testing.T) {
	e := setup(t)
	code, m, _ := e.do(t, "POST", "/api/macros", map[string]any{"name": "Piano time", "steps": []any{
		map[string]any{"type": "camera_preset", "preset": "piano"},
		map[string]any{"type": "delay", "ms": 10}}})
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	macroID := strconv.Itoa(int(m["id"].(float64)))
	_, _, arr := e.do(t, "GET", "/api/presets", nil)
	pianoID := ""
	for _, x := range arr {
		p := x.(map[string]any)
		if p["name"] == "Piano" {
			pianoID = strconv.Itoa(int(p["id"].(float64)))
		}
	}
	if pianoID == "" {
		t.Fatal("no Piano preset")
	}

	// Blank and duplicate names are refused.
	if code, _, _ := e.do(t, "PATCH", "/api/presets/"+pianoID, map[string]any{"name": "   "}); code != 422 {
		t.Fatalf("blank rename: %d", code)
	}
	if code, _, _ := e.do(t, "PATCH", "/api/presets/"+pianoID, map[string]any{"name": "band"}); code != 409 {
		t.Fatalf("duplicate rename: %d", code)
	}
	if code, _, _ := e.do(t, "POST", "/api/presets", map[string]any{"name": "MAIN"}); code != 409 {
		t.Fatalf("duplicate create: %d", code)
	}

	// Rename: the macro step follows.
	if code, r, _ := e.do(t, "PATCH", "/api/presets/"+pianoID, map[string]any{"name": "Piano wide"}); code != 200 || r["name"] != "Piano wide" {
		t.Fatalf("rename: %d %v", code, r)
	}
	_, got, _ := e.do(t, "GET", "/api/macros/"+macroID, nil)
	if p := got["steps"].([]any)[0].(map[string]any)["preset"]; p != "Piano wide" {
		t.Fatalf("macro step not renamed: %v", p)
	}
	if code, rep, _ := e.do(t, "POST", "/api/macros/"+macroID+"/run", nil); code != 200 || rep["ok"] != true {
		t.Fatalf("macro broke after rename: %d %v", code, rep)
	}

	// Delete: refused once with the macro named, done with force.
	code, r, _ := e.do(t, "DELETE", "/api/presets/"+pianoID, nil)
	if code != 409 || !strings.Contains(r["detail"].(string), "Piano time") {
		t.Fatalf("delete of a used preset: %d %v", code, r)
	}
	if code, _, _ := e.do(t, "DELETE", "/api/presets/"+pianoID+"?force=1", nil); code != 200 {
		t.Fatalf("forced delete: %d", code)
	}

	// Reserved slots.
	if code, r, _ := e.do(t, "POST", "/api/presets", map[string]any{"name": "Menu", "slot": 95}); code != 422 {
		t.Fatalf("slot 95: %d %v", code, r)
	}
}
