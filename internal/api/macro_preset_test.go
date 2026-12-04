package api

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// A macro's camera_preset step recalls exactly like the preset button:
// the preset's own recall speed, then the picture saved with it.
func TestMacroPresetRecallsLikeButton(t *testing.T) {
	e := setup(t)
	e.do(t, "POST", "/api/camera/image", map[string]any{"brightness": 5})
	if code, r, _ := e.do(t, "POST", "/api/presets/1/store", map[string]any{"picture": true, "recallSpeed": 20}); code != 200 {
		t.Fatalf("store: %d %v", code, r)
	}
	e.do(t, "POST", "/api/camera/image", map[string]any{"brightness": 12})
	code, m, _ := e.do(t, "POST", "/api/macros", map[string]any{"name": "Go main", "steps": []any{
		map[string]any{"type": "camera_preset", "preset": "Main"}}})
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	e.mock.Reset(nil, nil, nil)
	id := strconv.Itoa(int(m["id"].(float64)))
	if code, rep, _ := e.do(t, "POST", "/api/macros/"+id+"/run", nil); code != 200 || rep["ok"] != true {
		t.Fatalf("run: %d %v", code, rep)
	}
	if log := e.mock.State().Log; len(log) == 0 || log[0] != "8101060114ff" {
		t.Fatalf("macro ignored the preset's own speed: %v", log)
	}
	if _, img, _ := e.do(t, "GET", "/api/camera/image", nil); img["brightness"] != float64(5) {
		t.Fatalf("macro did not put back the preset's picture: %v", img)
	}
}

// A camera_preset step can name another camera; it is stored by id so
// renaming the camera keeps the macro working.
func TestMacroPresetOtherCamera(t *testing.T) {
	e := setup(t)
	host, vp, hp, m2 := secondMock(t)
	code, _, list := e.do(t, "POST", "/api/cameras", map[string]any{"name": "Balcony", "host": host, "viscaPort": vp, "httpPort": hp})
	if code != 201 {
		t.Fatalf("add: %d", code)
	}
	camID := list[1].(map[string]any)["id"].(string)
	u := e.srv.Cams.Get(camID)
	for i := 0; i < 250 && (u == nil || !u.Svc.Connected()); i++ {
		time.Sleep(20 * time.Millisecond)
		u = e.srv.Cams.Get(camID)
	}
	if u == nil || !u.Svc.Connected() {
		t.Fatal("second camera never connected")
	}
	if _, err := u.Presets.Create("Choir", 0); err != nil {
		t.Fatal(err)
	}
	pan := 555
	m2.Reset(&pan, nil, nil)
	if err := u.Svc.StorePreset(1); err != nil {
		t.Fatal(err)
	}
	zero := 0
	m2.Reset(&zero, nil, nil)
	mainPan := 100
	e.mock.Reset(&mainPan, nil, nil)

	// The main camera has no "Choir": a step without a camera is refused.
	code, r, _ := e.do(t, "POST", "/api/macros", map[string]any{"name": "Bad", "steps": []any{
		map[string]any{"type": "camera_preset", "preset": "Choir"}}})
	if code != 400 || !strings.Contains(r["detail"].(string), "Choir") {
		t.Fatalf("main camera has no Choir: %d %v", code, r)
	}
	code, r, _ = e.do(t, "POST", "/api/macros", map[string]any{"name": "Bad", "steps": []any{
		map[string]any{"type": "camera_preset", "preset": "Choir", "camera": "Loft"}}})
	if code != 400 || !strings.Contains(r["detail"].(string), "Loft") {
		t.Fatalf("unknown camera: %d %v", code, r)
	}
	code, m, _ := e.do(t, "POST", "/api/macros", map[string]any{"name": "Choir up", "steps": []any{
		map[string]any{"type": "camera_preset", "preset": "choir", "camera": "balcony"}}})
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	st := m["steps"].([]any)[0].(map[string]any)
	if st["camera"] != camID || st["cameraName"] != "Balcony" {
		t.Fatalf("step not stored by camera id: %v", st)
	}
	// Renaming the camera keeps the step pointing at it.
	cfg := u.Cfg
	if code, _, _ := e.do(t, "PUT", "/api/cameras/"+camID, map[string]any{"name": "Loft", "host": cfg.Host, "viscaPort": cfg.ViscaPort, "httpPort": cfg.HTTPPort}); code != 200 {
		t.Fatalf("rename camera: %d", code)
	}
	id := strconv.Itoa(int(m["id"].(float64)))
	if code, rep, _ := e.do(t, "POST", "/api/macros/"+id+"/run", nil); code != 200 || rep["ok"] != true {
		t.Fatalf("run: %d %v", code, rep)
	}
	for i := 0; i < 50 && m2.State().Pan != 555; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if m2.State().Pan != 555 {
		t.Fatalf("second camera did not recall Choir: %v", m2.State())
	}
	if e.mock.State().Pan != 100 {
		t.Fatalf("main camera moved instead: %v", e.mock.State())
	}
}
