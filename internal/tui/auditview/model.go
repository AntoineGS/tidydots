// Package auditview presents package audit results and requests one decision at a time.
package auditview

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	ui "github.com/AntoineGS/tidydots/internal/tui/tuishared"
)

// Row is a package and its current classification.
type Row struct{ Name, State, Source, Owner, Reason string }

// Decision is a confirmed change for a single repository.
type Decision struct{ Name, Action, Owner, Reason string }

// Run returns on quit or after one successful callback. The caller implements
// the preview in dry-run mode, and refreshes the inventory after a write.
func Run(rows []Row, paired bool, dryRun bool, apply func(Decision) error) error {
	_, err := tea.NewProgram(newModel(rows, paired, dryRun, apply)).Run()
	if err != nil {
		return fmt.Errorf("package audit: %w", err)
	}
	return nil
}

type mode int

const (
	browse mode = iota
	search
	editReason
	chooseOwner
	review
	done
)

const (
	unexplained = "unexplained"
	deferred    = "deferred"
	manage      = "manage"
	clearPolicy = "clear"
	public      = "public"
	private     = "private"
)

type model struct {
	rows, visible  []Row
	all            bool
	cursor         int
	query          string
	input          textinput.Model
	paired, dryRun bool
	apply          func(Decision) error
	mode           mode
	pending        Decision
	failure        string
	width, height  int
}

func newModel(rows []Row, paired, dryRun bool, apply func(Decision) error) *model {
	m := &model{rows: rows, paired: paired, dryRun: dryRun, apply: apply, width: 80, height: 24}
	m.filter()
	return m
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		m.input.SetWidth(max(1, m.width-20))
		return m, nil
	}
	keyMsg, pressed := msg.(tea.KeyPressMsg)
	key := keyMsg.String()
	if key == ui.KeyCtrlC {
		return m, m.quit()
	}
	if m.tooSmall() {
		if key == "q" || key == ui.KeyEsc {
			return m, m.quit()
		}
		return m, nil
	}
	if m.mode == search || m.mode == editReason {
		return m, m.updateInput(msg, key)
	}
	if !pressed {
		return m, nil
	}
	switch m.mode {
	case browse:
		switch key {
		case "/":
			return m, m.edit(search, m.query)
		case ui.KeyEsc:
			if m.query == "" {
				return m, m.quit()
			}
			m.query = ""
			m.filter()
		case "q":
			return m, m.quit()
		default:
			m.navigate(key)
		}
	case chooseOwner:
		switch key {
		case ui.KeyEsc:
			m.mode = browse
		case "1":
			m.pending.Owner = public
			m.mode = review
		case "2":
			m.pending.Owner = private
			m.mode = review
		}
	case review:
		switch key {
		case ui.KeyEsc:
			m.mode = browse
		case "e", ui.KeyEnter:
			if m.canEditReason() {
				return m, m.edit(editReason, m.pending.Reason)
			}
		case "y":
			if m.apply == nil {
				m.failure = "No decision handler available."
				break
			}
			if err := m.apply(m.pending); err != nil {
				m.failure = plain(err.Error())
			} else {
				return m, m.quit()
			}
		}
	}
	return m, nil
}

func (m *model) quit() tea.Cmd {
	m.mode = done
	return tea.Quit
}

func (m *model) canEditReason() bool {
	return m.pending.Action != clearPolicy && m.pending.Action != manage
}

func (m *model) edit(next mode, value string) tea.Cmd {
	m.failure = ""
	m.mode = next
	m.input = textinput.New()
	m.input.Prompt = ""
	m.input.SetWidth(max(1, m.width-20))
	m.input.SetValue(plain(value))
	return m.input.Focus()
}

func (m *model) updateInput(msg tea.Msg, key string) tea.Cmd {
	if key == ui.KeyEsc || key == ui.KeyEnter {
		m.input.Blur()
		value := strings.TrimSpace(m.input.Value())
		if m.mode == search {
			if key == ui.KeyEnter {
				m.query = value
			}
			m.mode = browse
			m.filter()
		} else {
			if key == ui.KeyEnter {
				m.pending.Reason = value
			}
			m.mode = review
		}
		return nil
	}
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if value := m.input.Value(); plain(value) != value {
		m.input.SetValue(plain(value))
	}
	if m.mode == search && m.input.Value() != before {
		m.filter()
	}
	return cmd
}

func (m *model) filter() {
	m.visible = m.visible[:0]
	query := m.query
	if m.mode == search {
		query = m.input.Value()
	}
	query = strings.ToLower(strings.TrimSpace(query))
	for _, r := range m.rows {
		if !m.all && r.State != unexplained && r.State != deferred {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(r.Name), query) {
			m.visible = append(m.visible, r)
		}
	}
	m.cursor = 0
}

func (m *model) current() Row {
	if len(m.visible) == 0 {
		return Row{}
	}
	return m.visible[m.cursor]
}

func (m *model) navigate(key string) {
	switch key {
	case "a":
		m.all = !m.all
		m.filter()
	case "up", "k":
		m.cursor--
	case ui.KeyDown, "j":
		m.cursor++
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.visible) - 1
	case "pgup":
		m.cursor -= m.pageSize()
	case "pgdown":
		m.cursor += m.pageSize()
	default:
		for _, a := range m.actions() {
			if a.key == key {
				m.begin(a.name)
				break
			}
		}
	}
	m.cursor = max(0, min(m.cursor, len(m.visible)-1))
}

type action struct{ key, name string }

// The keyboard handler and the hints share the same fail-closed action list.
func (m *model) actions() []action {
	r := m.current()
	policies := []action{{"i", "ignore"}, {"d", "defer"}, {"b", "baseline"}}
	switch r.State {
	case unexplained:
		return append([]action{{"m", manage}}, policies...)
	case deferred, "ignored", "baseline":
		if r.Owner == public || (m.paired && r.Owner == private) {
			return append(policies, action{"c", clearPolicy})
		}
	}
	return nil
}

func (m *model) begin(actionName string) {
	r := m.current()
	m.failure = ""
	m.pending = Decision{Name: r.Name, Action: actionName, Owner: r.Owner}
	m.mode = review
	if r.State != unexplained {
		if actionName != clearPolicy {
			m.pending.Reason = r.Reason
		}
		return
	}
	m.pending.Owner = public
	if m.paired {
		m.pending.Owner = ""
		m.mode = chooseOwner
	}
}
