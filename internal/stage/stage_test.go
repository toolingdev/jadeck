package stage

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "stage.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	s.now = func() time.Time { return now }
	return s, &now
}

func TestOpenSeedsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stage.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if l := s.Channels(); len(l) != 2 || l[0].ID != "pulpit" || l[1].ID != "worship" {
		t.Fatalf("seed: %+v", l)
	}
	if _, err := s.Send("pulpit", "5 minutes", "Booth"); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	st := again.State(nil)
	if len(st[0].Messages) != 1 || st[0].Messages[0].Text != "5 minutes" {
		t.Fatalf("not persisted: %+v", st[0].Messages)
	}
}

func TestChannels(t *testing.T) {
	s, _ := open(t)
	c, err := s.CreateChannel("  Kids Room! ", "")
	if err != nil || c.ID != "kids-room" || c.Name != "Kids Room!" || c.Color != "#F5A524" {
		t.Fatalf("create: %+v %v", c, err)
	}
	if _, err := s.CreateChannel("kids room!", "#000000"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate name accepted: %v", err)
	}
	c2, err := s.CreateChannel("Kids-Room", "#112233")
	if err != nil || c2.ID != "kids-room-2" {
		t.Fatalf("slug clash: %+v %v", c2, err)
	}
	for _, bad := range [][2]string{{"", ""}, {strings.Repeat("x", 41), ""}, {"ok", "red"}} {
		if _, err := s.CreateChannel(bad[0], bad[1]); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q %q accepted", bad[0], bad[1])
		}
	}
	if _, err := s.UpdateChannel(c2.ID, "Pulpit", "#112233"); !errors.Is(err, ErrInvalid) {
		t.Fatal("rename onto another channel's name accepted")
	}
	if u, err := s.UpdateChannel(c2.ID, "Nursery", "#445566"); err != nil || u.Name != "Nursery" || u.ID != c2.ID {
		t.Fatalf("rename: %+v %v", u, err)
	}
	if err := s.DeleteChannel(c2.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteChannel(c2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	for len(s.Channels()) < maxChannels {
		if _, err := s.CreateChannel("c"+itoa(len(s.Channels())), ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateChannel("one too many", ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("channel limit not enforced")
	}
}

func TestSendAndToday(t *testing.T) {
	s, now := open(t)
	if _, err := s.Send("pulpit", "   ", "Booth"); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty message accepted")
	}
	if _, err := s.Send("pulpit", strings.Repeat("é", MaxText+1), "Booth"); !errors.Is(err, ErrInvalid) {
		t.Fatal("long message accepted")
	}
	if _, err := s.Send("nope", "hi", "Booth"); !errors.Is(err, ErrNotFound) {
		t.Fatal("unknown channel accepted")
	}
	m, err := s.Send("pulpit", "  wrap up ", "  "+strings.Repeat("b", 50))
	if err != nil || m.Text != "wrap up" || len([]rune(m.From)) != maxName {
		t.Fatalf("send: %+v %v", m, err)
	}
	for i := 0; i < maxMessages+5; i++ {
		s.Send("pulpit", "x", "Booth")
	}
	if n := len(s.State(nil)[0].Messages); n != maxMessages {
		t.Fatalf("kept %d messages, want %d", n, maxMessages)
	}
	// The next day starts empty.
	*now = now.Add(24 * time.Hour)
	if n := len(s.State(nil)[0].Messages); n != 0 {
		t.Fatalf("yesterday's messages still shown: %d", n)
	}
	s.Send("pulpit", "new day", "Booth")
	if err := s.Clear("pulpit"); err != nil || len(s.State(nil)[0].Messages) != 0 {
		t.Fatalf("clear: %v", err)
	}
}

func TestSeenAndReply(t *testing.T) {
	s, _ := open(t)
	m, _ := s.Send("pulpit", "5 minutes", "Booth")
	if err := s.Seen("pulpit", m.ID, ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("blank screen accepted")
	}
	s.Seen("pulpit", m.ID, "Pulpit iPad")
	s.Seen("pulpit", m.ID, "Pulpit iPad")
	if got := s.State(nil)[0].Messages[0].Seen; len(got) != 1 {
		t.Fatalf("seen twice: %v", got)
	}
	if err := s.Seen("pulpit", "gone", "x"); !errors.Is(err, ErrInvalid) {
		t.Fatal("seen on a missing message")
	}
	r, err := s.Reply("pulpit", m.ID, "Stage", "👍 Got it")
	if err != nil || len(r.Replies) != 1 || r.Done {
		t.Fatalf("reply: %+v %v", r, err)
	}
	r, _ = s.Reply("pulpit", m.ID, "Stage", "Need 2 more")
	if len(r.Replies) != 1 || r.Replies[0].Text != "Need 2 more" || len(r.Seen) != 2 {
		t.Fatalf("a screen's new reply must replace its old one and count as seen: %+v", r)
	}
	if _, err := s.Reply("pulpit", m.ID, "Stage", ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty reply accepted")
	}
	s.SetOneAnswer("pulpit", true)
	m2, _ := s.Send("pulpit", "Wrap up", "Booth")
	if r, _ := s.Reply("pulpit", m2.ID, "Stage", "OK"); !r.Done {
		t.Fatal("one-answer channel: first reply must answer for everyone")
	}
}

func TestTimer(t *testing.T) {
	s, now := open(t)
	if _, err := s.Timer("pulpit", TimerOp{Op: "add", Seconds: 60}); !errors.Is(err, ErrInvalid) {
		t.Fatal("add with no timer")
	}
	for _, sec := range []int{0, maxTimer + 1} {
		if _, err := s.Timer("pulpit", TimerOp{Op: "start", Seconds: sec}); !errors.Is(err, ErrInvalid) {
			t.Errorf("start %d accepted", sec)
		}
	}
	tm, err := s.Timer("pulpit", TimerOp{Op: "start", Label: "Sermon", Seconds: 600})
	if err != nil || !tm.Running || tm.Total != 600 || !tm.EndsAt.Equal(now.UTC().Add(600*time.Second)) {
		t.Fatalf("start: %+v %v", tm, err)
	}
	*now = now.Add(100 * time.Second)
	tm, _ = s.Timer("pulpit", TimerOp{Op: "pause"})
	if tm.Running || tm.Left != 500 {
		t.Fatalf("pause: %+v", tm)
	}
	tm, _ = s.Timer("pulpit", TimerOp{Op: "add", Seconds: 60})
	if tm.Left != 560 || tm.Total != 660 {
		t.Fatalf("add while paused: %+v", tm)
	}
	// Taking off more than is left stops at 0, never below.
	tm, _ = s.Timer("pulpit", TimerOp{Op: "add", Seconds: -1000})
	if tm.Left != 0 || tm.Total < 0 {
		t.Fatalf("negative add: %+v", tm)
	}
	for _, sec := range []int{0, maxTimer + 1, -maxTimer - 1} {
		if _, err := s.Timer("pulpit", TimerOp{Op: "add", Seconds: sec}); !errors.Is(err, ErrInvalid) {
			t.Errorf("add %d accepted", sec)
		}
	}
	tm, _ = s.Timer("pulpit", TimerOp{Op: "add", Seconds: 120})
	tm, _ = s.Timer("pulpit", TimerOp{Op: "resume"})
	if !tm.Running || !tm.EndsAt.Equal(now.UTC().Add(120*time.Second)) {
		t.Fatalf("resume: %+v", tm)
	}
	// Adding never pushes past 6 hours.
	tm, _ = s.Timer("pulpit", TimerOp{Op: "add", Seconds: maxTimer})
	if left := tm.EndsAt.Sub(now.UTC()); left != maxTimer*time.Second || tm.Total > maxTimer {
		t.Fatalf("add capped at 6 h: left %v total %d", left, tm.Total)
	}
	// Pausing a timer that already ran out keeps 0 left, not negative.
	*now = now.Add(7 * time.Hour)
	if tm, _ = s.Timer("pulpit", TimerOp{Op: "pause"}); tm.Left != 0 {
		t.Fatalf("pause after the end: %+v", tm)
	}
	if tm, _ = s.Timer("pulpit", TimerOp{Op: "stop"}); tm != nil {
		t.Fatalf("stop: %+v", tm)
	}
	if _, err := s.Timer("pulpit", TimerOp{Op: "explode"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("unknown op accepted")
	}
}

func TestStatePresence(t *testing.T) {
	s, _ := open(t)
	all, leaveAll := s.Subscribe("Booth", nil)
	pul, leavePul := s.Subscribe("Pulpit iPad", []string{"pulpit", " "})
	if got := s.State(pul); len(got) != 1 || got[0].ID != "pulpit" {
		t.Fatalf("filtered state: %+v", got)
	}
	st := s.State(all)
	if len(st) != 2 || len(st[0].Screens) != 2 || len(st[1].Screens) != 1 || st[1].Screens[0].Name != "Booth" {
		t.Fatalf("presence: %+v", st)
	}
	select {
	case <-all.C:
	default:
		t.Fatal("a new screen must wake listeners")
	}
	leavePul()
	leaveAll()
	if st := s.State(nil); len(st[0].Screens) != 0 {
		t.Fatalf("left screens still online: %+v", st[0].Screens)
	}
}

// Whatever the store hands out is a copy: encoding it while screens reply
// and timers change must not race (go test -race).
func TestStateIsACopy(t *testing.T) {
	s, _ := open(t)
	m, _ := s.Send("pulpit", "5 minutes", "Booth")
	s.Timer("pulpit", TimerOp{Op: "start", Seconds: 600})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			json.Marshal(s.State(nil))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			r, _ := s.Reply("pulpit", m.ID, "Stage "+itoa(i%3), "ok")
			json.Marshal(r)
			tm, _ := s.Timer("pulpit", TimerOp{Op: "add", Seconds: 1})
			json.Marshal(tm)
			s.Seen("pulpit", m.ID, "Screen "+itoa(i))
		}
	}()
	wg.Wait()
	st := s.State(nil)
	st[0].Messages[0].Seen[0] = "changed"
	st[0].Timer.Label = "changed"
	again := s.State(nil)
	if again[0].Messages[0].Seen[0] == "changed" || again[0].Timer.Label == "changed" {
		t.Fatal("State shares memory with the store")
	}
}
