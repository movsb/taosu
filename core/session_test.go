package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func sessionText(s *Session, text string) Result {
	var result Result
	for _, c := range text {
		event := Event{Key: Text, Text: string(c)}
		if c == ' ' {
			event = Event{Key: Space}
		}
		result = s.Handle(event)
	}
	return result
}
func TestInlinePhraseEditingAndReadingSelection(t *testing.T) {
	r := testRuntime(t)
	s := NewSession(r, nil, nil)
	defer s.Close()
	sessionText(s, "zm")
	v := s.View()
	if !v.EditingPhrase || v.MarkedText != "\u200b" || s.Phase() != EditingPhrase {
		t.Fatal(v)
	}
	sessionText(s, "wq ")
	sessionText(s, "vbg ")
	if s.View().Phrase != "你好" || s.View().Composition != "" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Enter})
	if s.Phase() != ChoosingReading || len(s.View().Rows) != 1 || s.View().Rows[0].Text != "ni hao" {
		t.Fatal(s.View())
	}
	result := s.Handle(Event{Key: Space})
	if result.Commit != "" || s.Phase() != Normal || s.View().Notice != "已添加" || s.View().MarkedText != "" {
		t.Fatal(result, s.View())
	}
	awaitRuntime(t, func() bool { return r.Snapshot().Dictionary.Contains("你好") })
	user, err := LoadUser(r.Directory)
	if err != nil || user.Manual["你好"] != "ni hao" || user.Counts["你"] != 0 {
		t.Fatal(user, err)
	}
	// A duplicate cannot be saved, and the phrase remains available for editing.
	sessionText(s, "zmwq vbg ")
	result = s.Handle(Event{Key: Enter})
	if !result.Beep || s.Phase() != EditingPhrase || s.View().Notice != "词条已存在" {
		t.Fatal(result, s.View())
	}
	s.Handle(Event{Key: Escape})
	if s.View().EditingPhrase || s.View().MarkedText != "" {
		t.Fatal(s.View())
	}
}
func TestPhraseCancellationAndModeChanges(t *testing.T) {
	s := NewSession(testRuntime(t), nil, nil)
	defer s.Close()
	sessionText(s, "zmwq ")
	s.Handle(Event{Key: Backspace})
	if s.View().Phrase != "" {
		t.Fatal(s.View())
	}
	sessionText(s, "wq ")
	s.Handle(Event{Key: RightShift})
	if s.Phase() != EditingPhrase || s.View().Phrase != "你" || s.Engine.Mode() != Pinyin {
		t.Fatal(s.View())
	}
	sessionText(s, "hao ")
	s.Handle(Event{Key: Enter})
	s.Handle(Event{Key: Backspace})
	if s.Phase() != EditingPhrase || s.View().Phrase != "你好" {
		t.Fatal(s.View())
	}
	if result := s.Deactivate(); result.Commit != "" || s.View().MarkedText != "" {
		t.Fatal(result, s.View())
	}
	s.Engine.RestoreMode(ModeState{Current: Wubi})
	sessionText(s, "zmwq ")
	result := s.Handle(Event{Key: LeftShift})
	if result.Commit != "" || s.Phase() != Normal || s.Engine.Mode() != English {
		t.Fatal(result, s.View())
	}
}

type fakeQueries struct {
	unicode  func(context.Context, string) ([]Candidate, error)
	external func(context.Context, Mode, string) (ExternalResult, error)
}

func (q fakeQueries) Unicode(ctx context.Context, query string) ([]Candidate, error) {
	return q.unicode(ctx, query)
}
func (q fakeQueries) External(ctx context.Context, mode Mode, code string) (ExternalResult, error) {
	return q.external(ctx, mode, code)
}
func awaitSession(t *testing.T, s *Session) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for s.View().Busy {
		s.Poll()
		if time.Now().After(deadline) {
			t.Fatal("query timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestExternalCollectionAndCommit(t *testing.T) {
	r := testRuntime(t)
	queries := fakeQueries{external: func(_ context.Context, mode Mode, code string) (ExternalResult, error) {
		if mode != Wubi || code != "wq" {
			return ExternalResult{}, fmt.Errorf("wrong query")
		}
		return ExternalResult{Words: []string{"你", "你龘"}, Readings: map[string][]string{"龘": {"da"}}}, nil
	}}
	s := NewSession(r, nil, queries)
	defer s.Close()
	sessionText(s, "wq*")
	awaitSession(t, s)
	if s.Phase() != ExternalWords || len(s.View().Rows) != 1 || s.View().Rows[0].Text != "你龘" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Space})
	if s.Phase() != ExternalReading || s.View().Rows[0].Text != "ni da" {
		t.Fatal(s.View())
	}
	result := s.Handle(Event{Key: Text, Text: "1"})
	if result.Commit != "你龘" || s.Phase() != Normal {
		t.Fatal(result, s.View())
	}
	if err := r.Usage.Save(); err != nil {
		t.Fatal(err)
	}
	user, _ := LoadUser(r.Directory)
	if user.Manual["你龘"] != "ni da" || user.Counts["你龘"] != 1 {
		t.Fatal(user)
	}
}
func TestUnicodeStaleResultsAndCancellation(t *testing.T) {
	started, release, exited := make(chan struct{}), make(chan struct{}), make(chan struct{})
	queries := fakeQueries{unicode: func(_ context.Context, query string) ([]Candidate, error) {
		if query == "s" {
			close(started)
			<-release
			close(exited)
			return []Candidate{{Text: "旧"}}, nil
		}
		return []Candidate{{Text: "😊", Hint: "U+1F60A\tSMILING FACE"}}, nil
	}}
	s := NewSession(testRuntime(t), nil, queries)
	defer s.Close()
	sessionText(s, "u?s")
	<-started
	sessionText(s, "m")
	awaitSession(t, s)
	close(release)
	<-exited
	s.Poll()
	if len(s.View().Rows) != 1 || s.View().Rows[0].Text != "😊" || s.View().Composition != "u?sm" {
		t.Fatal(s.View())
	}
	result := s.Handle(Event{Key: Enter})
	if result.Commit != "😊" || s.View().MarkedText != "" {
		t.Fatal(result, s.View())
	}
	cancelled := make(chan struct{})
	s.queries = fakeQueries{unicode: func(ctx context.Context, _ string) ([]Candidate, error) {
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	}}
	sessionText(s, "u?x")
	s.Handle(Event{Key: Escape})
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("query was not cancelled")
	}
	s.Poll()
	if s.Phase() != Normal || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
}
func TestReadingCombinationsAreLazy(t *testing.T) {
	readings, err := makeReadings(strings.Repeat("重", 12), func(rune) []string { return []string{"zhong", "chong", "tong", "dong", "ao", "zhong", "invalid1"} })
	if err != nil || readings.count != 244140625 || readings.at(0) != strings.TrimSpace(strings.Repeat("zhong ", 12)) || readings.at(244140624) != strings.TrimSpace(strings.Repeat("ao ", 12)) {
		t.Fatal(readings, err)
	}
	if _, err := makeReadings(strings.Repeat("重", 64), func(rune) []string { return []string{"zhong", "chong"} }); err == nil {
		t.Fatal("did not detect combination overflow")
	}
}

func TestTSFProbesDoNotMutateInput(t *testing.T) {
	s := NewSession(testRuntime(t), nil, nil)
	defer s.Close()
	for _, event := range []Event{{Key: Text, Text: "w"}, {Key: Text, Text: ","}} {
		if !s.WantsEvent(event) || s.Engine.Code() != "" {
			t.Fatal("key probe mutated input")
		}
	}
	if s.WantsEvent(Event{Key: Space}) || s.WantsEvent(Event{Key: Text, Text: "c", Shortcut: true}) {
		t.Fatal("unexpected interception")
	}
	sessionText(s, "wq")
	if !s.WantsEvent(Event{Key: Space}) || s.Engine.Code() != "wq" {
		t.Fatal("probe changed composition")
	}
	s.Handle(Event{Key: LeftShift})
	if s.WantsEvent(Event{Key: Text, Text: "w"}) {
		t.Fatal("English intercepted")
	}
}

func TestExternalQueryNoticeMinimumDuration(t *testing.T) {
	s := NewSession(testRuntime(t), nil, fakeQueries{external: func(context.Context, Mode, string) (ExternalResult, error) {
		return ExternalResult{Words: []string{"你龘"}}, nil
	}})
	defer s.Close()
	started := time.Now()
	sessionText(s, "wq*")
	if view := s.View(); !view.Busy || view.Notice != "正在查询扩展词库…" {
		t.Fatal(view)
	}
	awaitSession(t, s)
	if elapsed := time.Since(started); elapsed < 500*time.Millisecond {
		t.Fatalf("query notice disappeared after %v", elapsed)
	}
	// A fresh query can be cancelled immediately, including its minimum timer.
	s.Handle(Event{Key: Escape})
	sessionText(s, "*")
	s.Handle(Event{Key: Escape})
	if view := s.View(); view.Busy || s.Phase() != Normal || view.Notice != "" {
		t.Fatal(view)
	}
}
