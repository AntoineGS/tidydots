package auditview

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func press(m *model, keys ...rune) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		msg := tea.KeyPressMsg{Code: key}
		if key >= ' ' && key <= '~' {
			msg.Text = string(key)
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

func requireQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected a quit message")
	}
}

func TestManageRequiresConfirmation(t *testing.T) {
	var calls []Decision
	m := newModel([]Row{{Name: "bat", State: "unexplained"}}, false, false, func(d Decision) error {
		calls = append(calls, d)
		return nil
	})
	press(m, 'm')
	requireText(t, m, "manage", "bat", "public", "confirm", "hostname", "pacman", "new application")
	press(m, tea.KeyEsc, 'y', 'm')
	if len(calls) != 0 {
		t.Fatal("wrote before confirmation")
	}
	requireQuit(t, press(m, 'y'))
	press(m, 'y') // queued key repeat must not apply twice
	if len(calls) != 1 || calls[0] != (Decision{Name: "bat", Action: "manage", Owner: "public"}) {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestPairedForeignPackageNeedsExplicitOwner(t *testing.T) {
	for key, owner := range map[rune]string{'1': "public", '2': "private"} {
		t.Run(owner, func(t *testing.T) {
			var calls []Decision
			m := newModel([]Row{{Name: "custom", State: "unexplained", Source: "foreign"}}, true, false, func(d Decision) error { calls = append(calls, d); return nil })
			press(m, 'm', tea.KeyEnter, 'y')
			if len(calls) > 0 {
				t.Fatal("implicit owner")
			}
			requireText(t, m, "public", "private")
			press(m, tea.KeyEsc, 'm', key)
			requireText(t, m, owner+" repository", "hostname", "paru", "yay", "verify", "AUR", "foreign")
			press(m, tea.KeyEsc, 'm', 'y')
			if len(calls) > 0 {
				t.Fatal("canceled owner carried over")
			}
			requireQuit(t, press(m, key, 'y'))
			if len(calls) != 1 || calls[0].Owner != owner {
				t.Fatalf("calls: %+v", calls)
			}
		})
	}
}

func requireText(t *testing.T, m *model, texts ...string) {
	t.Helper()
	view := ansi.Strip(m.View().Content)
	for _, text := range texts {
		if !strings.Contains(view, text) {
			t.Fatalf("view missing %q:\n%s", text, view)
		}
	}
}

func TestBrowseScopeAndScroll(t *testing.T) {
	rows := []Row{
		{Name: "tracked", State: "managed"},
		{Name: "waiting", State: "deferred", Owner: "private", Reason: "later", Source: "foreign"},
		{Name: "fresh", State: "unexplained"},
	}
	for range 40 {
		rows = append(rows, Row{Name: "extra", State: "unexplained"})
	}
	rows = append(rows, Row{Name: "last", State: "dependency"})
	m := newModel(rows, true, false, nil)
	m.Update(tea.WindowSizeMsg{Width: 65, Height: 14})
	requireText(t, m, "waiting", "private", "later", "foreign", "fresh")
	if strings.Contains(m.View().Content, "tracked") {
		t.Fatal("managed shown by default")
	}
	press(m, 'a')
	requireText(t, m, "tracked")
	press(m, tea.KeyEnd)
	requireText(t, m, "last")
	if strings.Contains(m.View().Content, "tracked") {
		t.Fatal("did not scroll")
	}
	for _, key := range []rune{tea.KeyPgUp, tea.KeyPgDown, tea.KeyHome, 'j', tea.KeyDown} {
		press(m, key)
		view := m.View().Content
		if strings.Count(view, "\n") >= 14 || lipgloss.Width(view) > 65 {
			t.Fatalf("oversized view:\n%s", view)
		}
	}
	press(m, 'm')
	requireText(t, m, "fresh", "Choose")
	press(m, tea.KeyEsc, 'a')
	if strings.Contains(m.View().Content, "tracked") {
		t.Fatal("toggle did not restore default scope")
	}
}

func TestEmptyReviewQueue(t *testing.T) {
	m := newModel([]Row{{Name: "tracked", State: "managed"}}, false, false, nil)
	press(m, 'j', 'k', 'm', 'y')
	requireText(t, m, "No packages")
	press(m, 'a')
	requireText(t, m, "tracked")
	requireQuit(t, press(m, 'q'))
}

func TestAllowedActionsAndOwnerLock(t *testing.T) {
	for _, state := range []string{"unexplained", "deferred", "ignored", "baseline", "managed", "dependency", "unknown"} {
		for key, action := range map[rune]string{'m': "manage", 'i': "ignore", 'd': "defer", 'b': "baseline", 'c': "clear"} {
			t.Run(state+"/"+action, func(t *testing.T) {
				row := Row{Name: "bat", State: state, Owner: "private", Reason: "keep this"}
				var calls []Decision
				m := newModel([]Row{row}, true, false, func(d Decision) error { calls = append(calls, d); return nil })
				press(m, 'a', key)
				policy := state == "deferred" || state == "ignored" || state == "baseline"
				allowed := state == "unexplained" && key != 'c' || policy && key != 'm'
				if !allowed {
					press(m, '1', 'y')
					if len(calls) != 0 {
						t.Fatalf("unexpected action %+v", calls)
					}
					return
				}
				want := Decision{Name: "bat", Action: action, Owner: "public"}
				if policy {
					requireText(t, m, "original scope", "private")
					want.Owner = "private"
					if key != 'c' {
						want.Reason = row.Reason
					}
				} else {
					requireText(t, m, "Choose")
				}
				press(m, '1')
				if !policy {
					requireText(t, m, "hostname", "public repository")
				}
				if len(calls) != 0 {
					t.Fatal("wrote before confirmation")
				}
				requireQuit(t, press(m, 'y'))
				if len(calls) != 1 || calls[0] != want {
					t.Fatalf("got %+v; want %+v", calls, want)
				}
			})
		}
	}
}

func TestMissingPolicyOwnerIsReadOnly(t *testing.T) {
	m := newModel([]Row{{Name: "bat", State: "deferred"}}, true, false, func(Decision) error { t.Fatal("policy has no owner"); return nil })
	press(m, 'i', '1', 'y', 'c', 'y')
	requireText(t, m, "Read-only")
}

func TestSearchLiveFilterAndReasonEdit(t *testing.T) {
	var calls []Decision
	m := newModel([]Row{{Name: "foo", State: "unexplained"}, {Name: "MyTool", State: "unexplained"}}, false, false, func(d Decision) error { calls = append(calls, d); return nil })
	press(m, '/', 'm', 'y')
	requireText(t, m, "MyTool", "1/1")
	press(m, 'z')
	requireText(t, m, "No packages")
	press(m, tea.KeyEsc)
	requireText(t, m, "foo", "1/2")
	press(m, '/', 't', 'o', 'o', 'l', tea.KeyEnter, 'd', 'e', 'q', 'u', 'i', 'e', 't', tea.KeyEnter)
	requireText(t, m, "quiet", "confirm", "MyTool")
	press(m, tea.KeyEnter, '!', tea.KeyEsc)
	if len(calls) != 0 || strings.Contains(m.View().Content, "quiet!") {
		t.Fatal("reason edit was not canceled")
	}
	requireQuit(t, press(m, 'y'))
	if len(calls) != 1 || calls[0] != (Decision{Name: "MyTool", Action: "defer", Owner: "public", Reason: "quiet"}) {
		t.Fatalf("wrong selection: %+v", calls)
	}
}

func TestEscapeClearsSearchAndCancelsReview(t *testing.T) {
	m := newModel([]Row{{Name: "abc", State: "unexplained"}}, true, false, func(Decision) error { t.Fatal("canceled decision"); return nil })
	press(m, '/', 'z', tea.KeyEnter, tea.KeyEsc)
	requireText(t, m, "abc")
	press(m, 'b', '2', 'e')
	m.Update(tea.PasteMsg{Content: "my package"})
	press(m, tea.KeyEnter)
	requireText(t, m, "my package")
	press(m, tea.KeyEsc, 'y')
	requireQuit(t, press(m, tea.KeyEsc))
}

func TestDryRunAndRetry(t *testing.T) {
	var attempts int
	m := newModel([]Row{{Name: "test", State: "unexplained"}}, false, true, func(Decision) error {
		attempts++
		if attempts == 1 {
			return errors.New("preview failed\x1b[2J\ntry again")
		}
		return nil
	})
	requireText(t, m, "DRY RUN")
	press(m, 'b')
	requireText(t, m, "DRY RUN", "preview", "would be written")
	if cmd := press(m, 'y'); cmd != nil {
		t.Fatal("quit on failure")
	}
	requireText(t, m, "preview failed", "try again")
	if strings.Contains(m.View().Content, "\x1b[2J") {
		t.Fatal("raw terminal command from error")
	}
	requireQuit(t, press(m, 'y'))
	if attempts != 2 {
		t.Fatal("did not retry")
	}
}

func TestSanitizeUntrustedFields(t *testing.T) {
	const unsafe = "\x1b[2J\a\r\u009b\u202e"
	row := Row{Name: "a" + unsafe, State: "deferred", Source: unsafe, Owner: "public", Reason: unsafe + "b"}
	m := newModel([]Row{row}, false, false, nil)
	check := func() {
		t.Helper()
		v := m.View().Content
		if strings.Contains(v, "\x1b[2J") || strings.ContainsAny(v, "\a\r\u009b\u202e") {
			t.Fatalf("raw control in %q", v)
		}
	}
	check()
	press(m, 'd')
	check()
	press(m, 'e')
	m.Update(tea.PasteMsg{Content: unsafe})
	check()
	press(m, tea.KeyEsc, tea.KeyEsc, '/')
	m.Update(tea.PasteMsg{Content: unsafe})
	check()
}

func TestCompactLayoutAndResizeDuringConfirmation(t *testing.T) {
	rows := []Row{{Name: "my-foreign-package", Source: "foreign", State: "unexplained"}}
	var calls int
	m := newModel(rows, true, true, func(Decision) error { calls++; return nil })
	m.Update(tea.WindowSizeMsg{Width: 38, Height: 15})
	requireText(t, m, "my-foreign-package", "foreign", "DRY RUN")
	for _, key := range []rune{'m', '2'} {
		press(m, key)
		view := m.View().Content
		if lipgloss.Width(view) > 38 || lipgloss.Height(view) > 15 {
			t.Fatalf("oversized view:\n%s", view)
		}
	}
	requireText(t, m, "hostname", "private", "verify")
	m.Update(tea.WindowSizeMsg{Width: 28, Height: 4})
	press(m, 'y')
	if calls != 0 {
		t.Fatal("applied without visible confirmation")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	requireQuit(t, press(m, 'y'))
}

func TestProgramProcessesOneDecision(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var calls []Decision
	m := newModel([]Row{{Name: "bat", State: "unexplained"}}, true, true, func(d Decision) error { calls = append(calls, d); return nil })
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithWindowSize(80, 24), tea.WithInput(strings.NewReader("i2elater\ryy")), tea.WithOutput(io.Discard), tea.WithoutSignalHandler())
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != (Decision{Name: "bat", Owner: "private", Action: "ignore", Reason: "later"}) {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestLongReasonAndErrorKeepReviewVisible(t *testing.T) {
	row := Row{Name: "pkg", State: "deferred", Owner: "public", Reason: strings.Repeat("long ", 200)}
	m := newModel([]Row{row}, false, false, func(Decision) error { return errors.New(strings.Repeat("failed ", 100)) })
	m.Update(tea.WindowSizeMsg{Width: 48, Height: 12})
	press(m, 'i', 'y')
	requireText(t, m, "pkg", "original scope", "long", "failed", "confirm")
	if lipgloss.Height(m.View().Content) > 12 {
		t.Fatal("long details pushed the confirmation off screen")
	}
}
