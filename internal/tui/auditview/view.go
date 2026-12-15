package auditview

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	ui "github.com/AntoineGS/tidydots/internal/tui/tuishared"
	"github.com/charmbracelet/x/ansi"
)

// Only render single-line, printable data, never terminal instructions.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

func (m *model) tooSmall() bool { return m.width < 32 || m.height < 12 }

func (m *model) View() tea.View {
	body := ""
	switch {
	case m.tooSmall():
		body = "Resize to 32×12 or press q."
	case m.mode == browse || m.mode == search:
		body = m.listView()
	case m.mode != done:
		body = ansi.Wrap(m.reviewView(), m.width, "")
	}
	heading := ui.PathNameStyle.Render("Package audit")
	if m.dryRun {
		heading = ui.WarningStyle.Bold(true).Render("DRY RUN") + "  " + heading
	}
	v := tea.NewView(heading + "\n\n" + body)
	v.AltScreen = true
	return v
}

func (m *model) reviewView() string {
	d := m.pending
	title := ui.SpinnerStyle.Bold(true).Render(d.Action + " · " + plain(d.Name))
	if m.mode == chooseOwner {
		return title + "\nChoose a repository:\n" + ui.RenderHelpWithWidth(m.width, "[1]", public, "[2]", private, ui.KeyEsc, "cancel")
	}
	scope := fmt.Sprintf("This hostname will be written to the %s repository.", d.Owner)
	if m.dryRun {
		scope = fmt.Sprintf("This hostname would be written to the %s repository.", d.Owner)
	}
	if m.current().State != unexplained {
		scope = "Keep original scope in the " + d.Owner + " repository."
		if d.Action == clearPolicy {
			scope = "Remove policy at its original scope in the " + d.Owner + " repository."
		}
	}
	note := ""
	if d.Action == manage {
		note = "Adds a new application using pacman by default."
	}
	if d.Action == manage && m.current().Source == "foreign" {
		note = "A new application for a foreign package requires paru or yay.\nNot necessarily from the AUR: verify its AUR identity before managing."
	}
	confirm := "confirm"
	if m.dryRun {
		confirm = "confirm preview"
	}
	keys := []string{"[y]", confirm, ui.KeyEsc, "cancel"}
	if m.canEditReason() {
		if m.mode == editReason {
			note = "Reason: " + m.input.View()
			keys = []string{ui.KeyEnter, "accept", ui.KeyEsc, "cancel edit"}
		} else {
			note = ansi.Truncate("Reason: "+plain(d.Reason), m.width, "…")
			if d.Reason == "" {
				note += ui.MutedTextStyle.Render("(optional)")
			}
			keys = append(keys, "enter/e", "edit reason")
		}
	}
	if m.failure != "" {
		note += "\n" + ui.ErrorStyle.Render(ansi.Truncate("Error: "+m.failure, m.width, "…"))
	}
	return strings.Join([]string{title, scope, note, ui.RenderHelpWithWidth(m.width, keys...)}, "\n")
}

func (m *model) help() string {
	if m.mode == search {
		return ui.RenderHelpWithWidth(m.width, ui.KeyEnter, "filter", ui.KeyEsc, "cancel")
	}
	toggle := "all"
	if m.all {
		toggle = "pending"
	}
	keys := []string{"↑/k ↓/j", "move", "/", "search", "[a]", toggle, "[q]", "quit"}
	if m.query != "" {
		keys = append(keys, ui.KeyEsc, "reset")
	}
	navigation := ui.RenderHelpWithWidth(m.width, keys...)
	keys = nil
	for _, a := range m.actions() {
		keys = append(keys, "["+a.key+"]", a.name)
	}
	if len(keys) == 0 {
		return navigation
	}
	return navigation + "\n" + strings.TrimLeft(ui.RenderHelpWithWidth(m.width, keys...), " \n")
}

func (m *model) pageSize() int {
	// Title and gap, scope, column labels, selected package detail and help.
	return max(1, m.height-5-lipgloss.Height(m.help()))
}

func (m *model) listView() string {
	n := len(m.visible)
	scope := "Unexplained + deferred"
	if m.all {
		scope = "All packages"
	}
	pos := fmt.Sprintf("%s  ·  %d/%d", scope, min(m.cursor+1, n), n)
	if m.mode == search {
		pos = fmt.Sprintf("%d/%d  / ", min(m.cursor+1, n), n) + m.input.View()
	} else if m.query != "" {
		pos += "  /" + m.query
	}
	pos = ansi.Truncate(pos, m.width, "…")
	if n == 0 {
		return pos + "\nNo packages in this view.\n" + m.help()
	}
	header := m.columns(Row{Name: "PACKAGE", State: "STATE", Source: "SOURCE", Owner: "OWNER"})
	lines := []string{pos, ui.MutedTextStyle.Render("  " + header)}
	size := m.pageSize()
	start := max(0, min(m.cursor-size/2, n-size))
	for i := start; i < min(start+size, n); i++ {
		line := ui.RenderCursor(i == m.cursor) + m.columns(m.visible[i])
		if i == m.cursor {
			line = ui.SelectedMenuItemStyle.Render(line)
		}
		lines = append(lines, line)
	}
	detail := plain(m.current().Reason)
	if detail != "" {
		detail = ui.MutedTextStyle.Render("Reason: " + ansi.Truncate(detail, m.width-8, "…"))
	}
	if m.width < 52 {
		r := m.current()
		detail = strings.TrimSpace(plain(r.Source+"  "+r.Owner) + "  " + detail)
	}
	if len(m.actions()) == 0 {
		detail = "Read-only  " + detail
	}
	return strings.Join(append(lines, ansi.Truncate(detail, m.width, "…"), m.help()), "\n")
}

func (m *model) columns(r Row) string {
	col := func(s string, w int) string {
		s = ansi.Truncate(plain(s), w, "…")
		return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
	}
	if m.width < 52 {
		return col(r.Name, m.width-15) + "  " + col(r.State, 11)
	}
	return col(r.Name, m.width-38) + "  " + col(r.State, 11) + "  " + col(r.Source, 12) + "  " + col(r.Owner, 7)
}
