package forms

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/platform"
	"github.com/AntoineGS/tidydots/internal/tui/tuishared"
)

// CommandInput is an unbounded text area used for shell commands and template
// expressions. Unlike textinput, it preserves newlines, tabs, and long values.
type CommandInput struct {
	textarea.Model
}

func encodeCommandText(value string) string {
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`).Replace(value)
}

func decodeCommandText(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) {
			switch value[i+1] {
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			}
		}
		b.WriteByte(value[i])
	}
	return b.String()
}

// NewCommandInput creates an unbounded command text area.
func NewCommandInput(placeholder string, width int) CommandInput {
	m := textarea.New()
	m.Placeholder = placeholder
	m.CharLimit = 0
	m.SetWidth(width)
	m.SetHeight(3)
	return CommandInput{Model: m}
}

// Update applies a key or paste message and refreshes the lossless value.
func (m CommandInput) Update(msg tea.Msg) (CommandInput, tea.Cmd) {
	var cmd tea.Cmd
	if paste, ok := msg.(tea.PasteMsg); ok {
		msg = tea.PasteMsg{Content: encodeCommandText(paste.Content)}
	} else if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		key := keyMsg.Key()
		if key.Text != "" {
			key.Text = encodeCommandText(key.Text)
			msg = tea.KeyPressMsg(key)
		}
	}
	m.Model, cmd = m.Model.Update(msg)
	return m, cmd
}

// SetCursor retains the textinput-compatible cursor API while treating column
// as an offset in decoded text. The common end-of-value case must skip the
// extra escape characters stored in the textarea.
func (m *CommandInput) SetCursor(column int) {
	if column >= utf8.RuneCountInString(m.Value()) {
		m.MoveCursorToEnd()
		return
	}
	m.SetCursorColumn(column)
}

// MoveCursorToEnd moves to the end of the encoded editor value, regardless of
// how many escape characters represent the decoded command.
func (m *CommandInput) MoveCursorToEnd() { m.MoveToEnd() }

// SetValue retains the original bytes because textarea normalizes tabs for
// display. Updates made interactively are captured by Update above.
func (m *CommandInput) SetValue(value string) {
	m.Model.SetValue(encodeCommandText(value))
}

// Value returns the exact command text entered or loaded.
func (m CommandInput) Value() string { return decodeCommandText(m.Model.Value()) }

// DisplayPackageManagers is platform.KnownPackageManagers excluding "git"
// (git is handled as a special case, not shown in the package manager form)
var DisplayPackageManagers = func() []string {
	var managers []string
	for _, m := range platform.KnownPackageManagers {
		if m != "git" {
			managers = append(managers, m)
		}
	}
	return managers
}()

// NewFormInput creates a textinput.Model with standard configuration.
func NewFormInput(placeholder string, charLimit int, width int) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.SetWidth(width)
	return ti
}

// NewGitTextInputs creates the four git text inputs with standard placeholders and char limits
func NewGitTextInputs() (gitURLInput, gitBranchInput, gitLinuxInput, gitWindowsInput textinput.Model) {
	gitURLInput = NewFormInput(tuishared.PlaceholderGitURL, tuishared.CharLimitPath, tuishared.InputWidthNarrow)
	gitBranchInput = NewFormInput(tuishared.PlaceholderGitBranch, tuishared.CharLimitBranch, tuishared.InputWidthNarrow)
	gitLinuxInput = NewFormInput(tuishared.PlaceholderGitLinux, tuishared.CharLimitPath, tuishared.InputWidthNarrow)
	gitWindowsInput = NewFormInput(tuishared.PlaceholderGitWindows, tuishared.CharLimitPath, tuishared.InputWidthNarrow)
	return gitURLInput, gitBranchInput, gitLinuxInput, gitWindowsInput
}

// NewInstallerTextInputs creates the three installer text inputs with standard placeholders and char limits
func NewInstallerTextInputs() (installerLinuxInput, installerWindowsInput CommandInput, installerBinaryInput textinput.Model) {
	installerLinuxInput = NewCommandInput(tuishared.PlaceholderInstallerLinux, tuishared.InputWidthNarrow)
	installerWindowsInput = NewCommandInput(tuishared.PlaceholderInstallerWindows, tuishared.InputWidthNarrow)
	installerBinaryInput = NewFormInput(tuishared.PlaceholderInstallerBinary, tuishared.CharLimitBinary, tuishared.InputWidthNarrow)
	return installerLinuxInput, installerWindowsInput, installerBinaryInput
}

// NewCustomTextInputs creates the two custom command inputs.
func NewCustomTextInputs() (linuxInput, windowsInput CommandInput) {
	linuxInput = NewCommandInput("e.g., cargo install ...", tuishared.InputWidthNarrow)
	windowsInput = NewCommandInput("e.g., scoop install ...", tuishared.InputWidthNarrow)
	return linuxInput, windowsInput
}

// NewURLTextInputs creates URL and command inputs for both operating systems.
func NewURLTextInputs() (linuxURL textinput.Model, linuxCommand CommandInput, windowsURL textinput.Model, windowsCommand CommandInput) {
	linuxURL = NewFormInput("e.g., https://example.com/tool.tar.gz", tuishared.CharLimitURL, tuishared.InputWidthNarrow)
	linuxCommand = NewCommandInput("e.g., tar -xf {file}", tuishared.InputWidthNarrow)
	windowsURL = NewFormInput("e.g., https://example.com/tool.zip", tuishared.CharLimitURL, tuishared.InputWidthNarrow)
	windowsCommand = NewCommandInput("e.g., Expand-Archive {file}", tuishared.InputWidthNarrow)
	return linuxURL, linuxCommand, windowsURL, windowsCommand
}

// RenderPackagesSection renders the packages list with editing state
// focused indicates if the packages section is currently focused
// packageManagers is the map of manager -> package name
// packagesCursor is the current cursor position within the list
// editingPackage indicates if currently editing a package name
// packageNameInput is the text input for editing package name
func RenderPackagesSection(
	focused bool,
	packageManagers map[string]string,
	packagesCursor int,
	editingPackage bool,
	packageNameInput textinput.Model,
	packageDeps map[string][]string,
) string {
	var b strings.Builder

	for i, manager := range DisplayPackageManagers {
		prefix := tuishared.IndentSpaces
		pkgName := packageManagers[manager]

		depsCount := 0
		if packageDeps != nil {
			depsCount = len(packageDeps[manager])
		}
		depsIndicator := ""
		if depsCount > 0 {
			depsIndicator = fmt.Sprintf(" (%d deps)", depsCount)
		}

		// Show input if editing this manager's package
		switch {
		case editingPackage && packagesCursor == i:
			fmt.Fprintf(&b, "%s%-8s %s\n", prefix, manager+":", packageNameInput.View())
		case focused && packagesCursor == i:
			// Focused on this manager
			if pkgName != "" {
				fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(fmt.Sprintf("%-8s %s%s", manager+":", pkgName, depsIndicator)))
			} else {
				fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(fmt.Sprintf("%-8s (not set)%s", manager+":", depsIndicator)))
			}
		default:
			// Not focused
			if pkgName != "" {
				fmt.Fprintf(&b, "%s%-8s %s%s\n", prefix, manager+":", pkgName, depsIndicator)
			} else {
				fmt.Fprintf(&b, "%s%-8s %s%s\n", prefix, manager+":", tuishared.MutedTextStyle.Render("(not set)"), depsIndicator)
			}
		}
	}

	return b.String()
}

// RenderDepsSection renders the deps editing view for a specific package manager
func RenderDepsSection(
	manager string,
	deps []string,
	cursor int,
	editingItem bool,
	depInput textinput.Model,
) string {
	var b strings.Builder
	prefix := tuishared.IndentSpaces

	fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.HelpKeyStyle.Render(fmt.Sprintf("Dependencies for %s:", manager)))

	for i, dep := range deps {
		if editingItem && cursor == i {
			fmt.Fprintf(&b, "%s  %s\n", prefix, depInput.View())
		} else if cursor == i {
			fmt.Fprintf(&b, "%s  %s\n", prefix, tuishared.SelectedMenuItemStyle.Render(dep))
		} else {
			fmt.Fprintf(&b, "%s  %s\n", prefix, dep)
		}
	}

	// Add button
	addText := "[+ Add dependency]"
	if editingItem && cursor == len(deps) {
		fmt.Fprintf(&b, "%s  %s\n", prefix, depInput.View())
	} else if cursor == len(deps) {
		fmt.Fprintf(&b, "%s  %s\n", prefix, tuishared.SelectedMenuItemStyle.Render(addText))
	} else {
		fmt.Fprintf(&b, "%s  %s\n", prefix, tuishared.MutedTextStyle.Render(addText))
	}

	return b.String()
}

// RenderGitPackageSection renders the git package section within Packages
// focused indicates if the packages section is currently focused
// onGitItem indicates if the packagesCursor is on the git item (last position)
func RenderGitPackageSection(
	focused bool,
	onGitItem bool,
	hasGitPackage bool,
	gitFieldCursor int,
	editingGitField bool,
	gitURLInput textinput.Model,
	gitBranchInput textinput.Model,
	gitLinuxInput textinput.Model,
	gitWindowsInput textinput.Model,
	gitSudo bool,
) string {
	var b strings.Builder
	prefix := tuishared.IndentSpaces

	if !hasGitPackage {
		// Collapsed: show add button
		addText := "[+ Add Git Package]"
		if focused && onGitItem {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(addText))
		} else {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.MutedTextStyle.Render(addText))
		}
		return b.String()
	}

	// Expanded: show git label and sub-fields
	gitLabel := "git:"
	if focused && onGitItem && gitFieldCursor == -1 {
		fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(gitLabel))
	} else {
		fmt.Fprintf(&b, "%s%s\n", prefix, gitLabel)
	}

	// Sub-fields with deeper indent
	onSubFields := focused && onGitItem && gitFieldCursor >= 0

	b.WriteString(RenderGitField("URL:     ", gitURLInput, onSubFields, gitFieldCursor == tuishared.GitFieldURL, editingGitField && gitFieldCursor == tuishared.GitFieldURL))
	b.WriteString(RenderGitField("Branch:  ", gitBranchInput, onSubFields, gitFieldCursor == tuishared.GitFieldBranch, editingGitField && gitFieldCursor == tuishared.GitFieldBranch))
	b.WriteString(RenderGitField("Linux:   ", gitLinuxInput, onSubFields, gitFieldCursor == tuishared.GitFieldLinux, editingGitField && gitFieldCursor == tuishared.GitFieldLinux))
	b.WriteString(RenderGitField("Windows: ", gitWindowsInput, onSubFields, gitFieldCursor == tuishared.GitFieldWindows, editingGitField && gitFieldCursor == tuishared.GitFieldWindows))

	// Sudo toggle
	subPrefix := tuishared.IndentSpaces + "  "
	sudoText := tuishared.CheckboxUnchecked + " No"
	if gitSudo {
		sudoText = tuishared.CheckboxChecked + " Yes"
	}
	if onSubFields && gitFieldCursor == tuishared.GitFieldSudo {
		fmt.Fprintf(&b, "%sSudo:    %s\n", subPrefix, tuishared.SelectedMenuItemStyle.Render(sudoText))
	} else {
		fmt.Fprintf(&b, "%sSudo:    %s\n", subPrefix, sudoText)
	}

	return b.String()
}

// RenderGitField renders a single git text field with appropriate styling
type valueInput interface {
	Value() string
	View() string
}

// RenderGitField renders a single input with appropriate styling.
func RenderGitField(label string, input valueInput, onSubFields, isCurrent, isEditing bool) string {
	prefix := tuishared.IndentSpaces + "  "

	if isEditing {
		return fmt.Sprintf("%s%s%s\n", prefix, label, input.View())
	}

	value := input.Value()
	if value == "" {
		value = tuishared.MutedTextStyle.Render("(not set)")
	}

	if onSubFields && isCurrent {
		return fmt.Sprintf("%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(fmt.Sprintf("%s%s", label, value)))
	}

	return fmt.Sprintf("%s%s%s\n", prefix, label, value)
}

// RenderInstallerPackageSection renders the installer package section within Packages
// focused indicates if the packages section is currently focused
// onInstallerItem indicates if the packagesCursor is on the installer item
func RenderInstallerPackageSection(
	focused bool,
	onInstallerItem bool,
	hasInstallerPackage bool,
	installerFieldCursor int,
	editingInstallerField bool,
	installerLinuxInput CommandInput,
	installerWindowsInput CommandInput,
	installerBinaryInput textinput.Model,
) string {
	var b strings.Builder
	prefix := tuishared.IndentSpaces

	if !hasInstallerPackage {
		// Collapsed: show add button
		addText := "[+ Add Installer Package]"
		if focused && onInstallerItem {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(addText))
		} else {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.MutedTextStyle.Render(addText))
		}
		return b.String()
	}

	// Expanded: show installer label and sub-fields
	installerLabel := "installer:"
	if focused && onInstallerItem && installerFieldCursor == -1 {
		fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(installerLabel))
	} else {
		fmt.Fprintf(&b, "%s%s\n", prefix, installerLabel)
	}

	// Sub-fields with deeper indent
	onSubFields := focused && onInstallerItem && installerFieldCursor >= 0

	b.WriteString(RenderGitField("Linux:   ", installerLinuxInput, onSubFields, installerFieldCursor == tuishared.InstallerFieldLinux, editingInstallerField && installerFieldCursor == tuishared.InstallerFieldLinux))
	b.WriteString(RenderGitField("Windows: ", installerWindowsInput, onSubFields, installerFieldCursor == tuishared.InstallerFieldWindows, editingInstallerField && installerFieldCursor == tuishared.InstallerFieldWindows))
	b.WriteString(RenderGitField("Binary:  ", installerBinaryInput, onSubFields, installerFieldCursor == tuishared.InstallerFieldBinary, editingInstallerField && installerFieldCursor == tuishared.InstallerFieldBinary))

	return b.String()
}

// RenderCustomPackageSection renders the expandable custom command package.
func RenderCustomPackageSection(focused, onItem, hasPackage bool, cursor int, editing bool, linux, windows CommandInput) string {
	return renderPackageMethodSection(focused, onItem, hasPackage, cursor, editing, "custom", "[+ Add Custom Package]", []packageMethodField{
		{"Linux:   ", linux}, {"Windows: ", windows},
	})
}

// NewURLBinaryInputs initializes the optional status checks for URL downloads.
func NewURLBinaryInputs(pkg *config.EntryPackage) (linux, windows textinput.Model) {
	linux = NewFormInput(tuishared.PlaceholderInstallerBinary, tuishared.CharLimitBinary, tuishared.InputWidthNarrow)
	windows = NewFormInput(tuishared.PlaceholderInstallerBinary, tuishared.CharLimitBinary, tuishared.InputWidthNarrow)
	if pkg != nil {
		linux.SetValue(pkg.URL[tuishared.OSLinux].Binary)
		windows.SetValue(pkg.URL[tuishared.OSWindows].Binary)
	}
	return linux, windows
}

// RenderURLPackageSection renders the expandable URL download package.
func RenderURLPackageSection(focused, onItem bool, f *ApplicationForm) string {
	return renderPackageMethodSection(focused, onItem, f.HasURLPackage, f.URLFieldCursor, f.EditingURLField, "url:", "[+ Add URL Download Package]", []packageMethodField{
		{"Linux URL:       ", f.URLLinuxInput}, {"Linux command:   ", f.URLLinuxCommandInput}, {"Linux binary:    ", f.URLLinuxBinaryInput},
		{"Windows URL:     ", f.URLWindowsInput}, {"Windows command: ", f.URLWindowsCommandInput}, {"Windows binary:  ", f.URLWindowsBinaryInput},
	})
}

type packageMethodField struct {
	label string
	input valueInput
}

func renderPackageMethodSection(focused, onItem, hasPackage bool, cursor int, editing bool, label, addText string, fields []packageMethodField) string {
	var b strings.Builder
	prefix := tuishared.IndentSpaces
	if !hasPackage {
		if focused && onItem {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(addText))
		} else {
			fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.MutedTextStyle.Render(addText))
		}
		return b.String()
	}
	if focused && onItem && cursor == -1 {
		fmt.Fprintf(&b, "%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(label))
	} else {
		fmt.Fprintf(&b, "%s%s\n", prefix, label)
	}
	for i, field := range fields {
		b.WriteString(RenderGitField(field.label, field.input, focused && onItem && cursor >= 0, cursor == i, editing && cursor == i))
	}
	return b.String()
}

// RenderWhenField renders the when expression text field
func RenderWhenField(
	focused bool,
	editing bool,
	whenInput textinput.Model,
) string {
	prefix := tuishared.IndentSpaces

	if editing {
		return fmt.Sprintf("%s%s\n", prefix, whenInput.View())
	}

	value := whenInput.Value()
	if value == "" {
		if focused {
			return fmt.Sprintf("%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render("(no condition)"))
		}
		return fmt.Sprintf("%s%s\n", prefix, tuishared.MutedTextStyle.Render("(no condition)"))
	}

	if focused {
		return fmt.Sprintf("%s%s\n", prefix, tuishared.SelectedMenuItemStyle.Render(value))
	}

	return fmt.Sprintf("%s%s\n", prefix, value)
}

// BuildPackageSpec creates a config.EntryPackage from a managers map
func BuildPackageSpec(managers map[string]string) *config.EntryPackage {
	if len(managers) == 0 {
		return nil
	}

	managersTyped := make(map[string]config.ManagerValue, len(managers))
	for k, v := range managers {
		managersTyped[k] = config.ManagerValue{PackageName: v}
	}

	return &config.EntryPackage{
		Managers: managersTyped,
	}
}

// MergeGitPackage merges git package data into an existing EntryPackage
func MergeGitPackage(
	pkg *config.EntryPackage,
	hasGit bool,
	urlInput textinput.Model,
	branchInput textinput.Model,
	linuxInput textinput.Model,
	windowsInput textinput.Model,
	sudo bool,
) *config.EntryPackage {
	if !hasGit {
		return pkg
	}

	url := strings.TrimSpace(urlInput.Value())
	if url == "" {
		return pkg
	}

	if pkg == nil {
		pkg = &config.EntryPackage{
			Managers: make(map[string]config.ManagerValue),
		}
	}

	gitPkg := &config.GitPackage{
		URL:     url,
		Branch:  strings.TrimSpace(branchInput.Value()),
		Targets: make(map[string]string),
		Sudo:    sudo,
	}

	if linux := strings.TrimSpace(linuxInput.Value()); linux != "" {
		gitPkg.Targets[tuishared.OSLinux] = linux
	}

	if windows := strings.TrimSpace(windowsInput.Value()); windows != "" {
		gitPkg.Targets[tuishared.OSWindows] = windows
	}

	pkg.Managers[tuishared.TypeGit] = config.ManagerValue{Git: gitPkg}

	return pkg
}

// MergeInstallerPackage merges installer package data into an existing EntryPackage
func MergeInstallerPackage(
	pkg *config.EntryPackage,
	hasInstaller bool,
	linuxInput valueInput,
	windowsInput valueInput,
	binaryInput valueInput,
) *config.EntryPackage {
	if !hasInstaller {
		return pkg
	}

	linux := linuxInput.Value()
	windows := windowsInput.Value()

	if strings.TrimSpace(linux) == "" && strings.TrimSpace(windows) == "" {
		return pkg
	}

	if pkg == nil {
		pkg = &config.EntryPackage{
			Managers: make(map[string]config.ManagerValue),
		}
	}

	installerPkg := &config.InstallerPackage{
		Command: make(map[string]string),
		Binary:  strings.TrimSpace(binaryInput.Value()),
	}

	if strings.TrimSpace(linux) != "" {
		installerPkg.Command[tuishared.OSLinux] = linux
	}

	if strings.TrimSpace(windows) != "" {
		installerPkg.Command[tuishared.OSWindows] = windows
	}

	pkg.Managers[tuishared.TypeInstaller] = config.ManagerValue{Installer: installerPkg}

	return pkg
}

// MergeCustomPackage merges OS-specific custom commands into an EntryPackage.
func MergeCustomPackage(pkg *config.EntryPackage, hasCustom bool, linuxInput, windowsInput valueInput) *config.EntryPackage {
	if !hasCustom {
		return pkg
	}
	linux, windows := linuxInput.Value(), windowsInput.Value()
	if strings.TrimSpace(linux) == "" && strings.TrimSpace(windows) == "" {
		if pkg != nil {
			pkg.Custom = nil
		}
		return pkg
	}
	if pkg == nil {
		pkg = &config.EntryPackage{Managers: make(map[string]config.ManagerValue)}
	}
	pkg.Custom = make(map[string]string)
	if strings.TrimSpace(linux) != "" {
		pkg.Custom[tuishared.OSLinux] = linux
	}
	if strings.TrimSpace(windows) != "" {
		pkg.Custom[tuishared.OSWindows] = windows
	}
	return pkg
}

// MergeURLPackage merges OS-specific URL install specs into an EntryPackage.
func MergeURLPackage(pkg *config.EntryPackage, hasURL bool, linuxURL, linuxCommand, windowsURL, windowsCommand valueInput) *config.EntryPackage {
	if !hasURL {
		return pkg
	}
	values := []struct {
		os, url, command string
	}{
		{tuishared.OSLinux, strings.TrimSpace(linuxURL.Value()), linuxCommand.Value()},
		{tuishared.OSWindows, strings.TrimSpace(windowsURL.Value()), windowsCommand.Value()},
	}
	if values[0].url == "" && values[0].command == "" && values[1].url == "" && values[1].command == "" {
		if pkg != nil {
			pkg.URL = nil
		}
		return pkg
	}
	if pkg == nil {
		pkg = &config.EntryPackage{Managers: make(map[string]config.ManagerValue)}
	}
	pkg.URL = make(map[string]config.URLInstallSpec)
	for _, value := range values {
		if value.url != "" || strings.TrimSpace(value.command) != "" {
			pkg.URL[value.os] = config.URLInstallSpec{URL: value.url, Command: value.command}
		}
	}
	return pkg
}

// BuildTargetsFromInputs creates Targets map from Linux and Windows text inputs
func BuildTargetsFromInputs(linuxInput, windowsInput textinput.Model) map[string]string {
	targets := make(map[string]string)
	if linux := strings.TrimSpace(linuxInput.Value()); linux != "" {
		targets["linux"] = linux
	}

	if windows := strings.TrimSpace(windowsInput.Value()); windows != "" {
		targets["windows"] = windows
	}

	return targets
}
