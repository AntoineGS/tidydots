package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/tui/forms"
	"github.com/AntoineGS/tidydots/internal/workspace"
)

// Field type aliases from forms package for use in root tui methods.
type applicationFieldType = forms.ApplicationFieldType

const (
	appFieldName        = forms.AppFieldName
	appFieldDescription = forms.AppFieldDescription
	appFieldPackages    = forms.AppFieldPackages
	appFieldWhen        = forms.AppFieldWhen
)

// initApplicationForm initializes the application form.
// If appIdx >= 0, loads data from the existing application at that index (edit mode).
// If appIdx < 0, creates an empty form (new mode).
func (m *Model) initApplicationForm(appIdx int) {
	m.initApplicationFormForRole(appIdx, "")
}

func (m *Model) initApplicationFormForRole(appIdx int, selectedRole workspace.Role) {
	// Resolve config index and app data (edit mode only)
	configAppIdx := -1
	var app *config.Application
	role := workspace.Public
	if selectedRole != "" {
		role = selectedRole
	}

	if appIdx >= 0 {
		if appIdx >= len(m.Applications) {
			return
		}
		appName := m.Applications[appIdx].Application.Name
		if m.Workspace != nil {
			roles := []workspace.Role{workspace.Public, workspace.Private}
			if selectedRole != "" {
				roles = []workspace.Role{selectedRole}
			} else if owner := m.Applications[appIdx].PackageOwner; owner != "" {
				roles = []workspace.Role{owner, workspace.Public, workspace.Private}
			}
			seen := make(map[workspace.Role]bool)
			for _, candidate := range roles {
				if seen[candidate] {
					continue
				}
				seen[candidate] = true
				repo, err := m.Workspace.Repository(candidate)
				if err != nil {
					continue
				}
				for i := range repo.Config.Applications {
					if repo.Config.Applications[i].Name == appName {
						role, app = candidate, &repo.Config.Applications[i]
						break
					}
				}
				if app != nil {
					break
				}
			}
		} else {
			configAppIdx = m.findConfigApplicationIndex(appName)
			if configAppIdx < 0 {
				return
			}
			app = &m.Config.Applications[configAppIdx]
		}
	}

	nameInput := newFormInput(PlaceholderNeovim, CharLimitName, InputWidthNarrow)
	nameInput.Focus()

	descriptionInput := newFormInput("e.g., Neovim text editor", CharLimitDesc, InputWidthNarrow)
	packageNameInput := newFormInput(PlaceholderNeovim, CharLimitPkgName, InputWidthNarrow)
	whenInput := newFormInput(PlaceholderWhen, 0, InputWidthWide)

	gitURLInput, gitBranchInput, gitLinuxInput, gitWindowsInput := newGitTextInputs()
	installerLinuxInput, installerWindowsInput, installerBinaryInput := newInstallerTextInputs()
	customLinuxInput, customWindowsInput := forms.NewCustomTextInputs()
	urlLinuxInput, urlLinuxCommandInput, urlWindowsInput, urlWindowsCommandInput := forms.NewURLTextInputs()
	var urlPackage *config.EntryPackage
	if app != nil {
		urlPackage = app.Package
	}
	urlLinuxBinary, urlWindowsBinary := forms.NewURLBinaryInputs(urlPackage)

	depInput := newFormInput(PlaceholderDep, CharLimitDep, InputWidthNarrow)

	packageManagers := make(map[string]string)
	packageDeps := make(map[string][]string)
	hasGitPackage := false
	gitSudo := false
	hasInstallerPackage := false
	hasCustomPackage := false
	hasURLPackage := false

	if app != nil {
		nameInput.SetValue(app.Name)
		descriptionInput.SetValue(app.Description)
		whenInput.SetValue(app.When)

		// Load package managers (only string-based managers, skip git and installer)
		if app.Package != nil && len(app.Package.Managers) > 0 {
			for k, v := range app.Package.Managers {
				if k == TypeGit || k == TypeInstaller {
					continue
				}
				if !v.IsGit() && !v.IsInstaller() {
					packageManagers[k] = v.PackageName
				}
			}
		}

		// Load git package if present
		if app.Package != nil {
			if gitVal, ok := app.Package.Managers[TypeGit]; ok && gitVal.IsGit() {
				hasGitPackage = true
				gitURLInput.SetValue(gitVal.Git.URL)
				gitBranchInput.SetValue(gitVal.Git.Branch)
				gitSudo = gitVal.Git.Sudo

				if target, ok := gitVal.Git.Targets[OSLinux]; ok {
					gitLinuxInput.SetValue(target)
				}
				if target, ok := gitVal.Git.Targets[OSWindows]; ok {
					gitWindowsInput.SetValue(target)
				}
			}
		}
		if app.Package != nil {
			if command, ok := app.Package.Custom[OSLinux]; ok {
				hasCustomPackage = true
				customLinuxInput.SetValue(command)
			}
			if command, ok := app.Package.Custom[OSWindows]; ok {
				hasCustomPackage = true
				customWindowsInput.SetValue(command)
			}
			if spec, ok := app.Package.URL[OSLinux]; ok {
				hasURLPackage = true
				urlLinuxInput.SetValue(spec.URL)
				urlLinuxCommandInput.SetValue(spec.Command)
			}
			if spec, ok := app.Package.URL[OSWindows]; ok {
				hasURLPackage = true
				urlWindowsInput.SetValue(spec.URL)
				urlWindowsCommandInput.SetValue(spec.Command)
			}
		}

		// Load installer package if present
		if app.Package != nil {
			if installerVal, ok := app.Package.Managers[TypeInstaller]; ok && installerVal.IsInstaller() {
				hasInstallerPackage = true
				if cmd, ok := installerVal.Installer.Command[OSLinux]; ok {
					installerLinuxInput.SetValue(cmd)
				}
				if cmd, ok := installerVal.Installer.Command[OSWindows]; ok {
					installerWindowsInput.SetValue(cmd)
				}
				installerBinaryInput.SetValue(installerVal.Installer.Binary)
			}
		}

		// Load package deps
		if app.Package != nil && len(app.Package.Managers) > 0 {
			for k, v := range app.Package.Managers {
				if k == TypeGit || k == TypeInstaller {
					continue
				}
				if len(v.Deps) > 0 {
					packageDeps[k] = append([]string{}, v.Deps...)
				}
			}
		}
	}

	m.applicationForm = &ApplicationForm{
		NameInput:        nameInput,
		DescriptionInput: descriptionInput,
		PackageManagers:  packageManagers,
		PackagesCursor:   0,
		EditingPackage:   false,
		PackageNameInput: packageNameInput,
		LastPackageName:  "",
		WhenInput:        whenInput,
		FocusIndex:       0,
		EditingField:     false,
		OriginalValue:    "",
		EditAppIdx:       configAppIdx,
		RepositoryRole:   role,
		OriginalAppName: func() string {
			if app != nil {
				return app.Name
			}
			return ""
		}(),
		RepositoryChoices:      m.applicationRepositoryChoices(appIdx),
		Err:                    "",
		GitURLInput:            gitURLInput,
		GitBranchInput:         gitBranchInput,
		GitLinuxInput:          gitLinuxInput,
		GitWindowsInput:        gitWindowsInput,
		GitFieldCursor:         -1,
		HasGitPackage:          hasGitPackage,
		GitSudo:                gitSudo,
		InstallerLinuxInput:    installerLinuxInput,
		InstallerWindowsInput:  installerWindowsInput,
		InstallerBinaryInput:   installerBinaryInput,
		InstallerFieldCursor:   -1,
		HasInstallerPackage:    hasInstallerPackage,
		CustomLinuxInput:       customLinuxInput,
		CustomWindowsInput:     customWindowsInput,
		CustomFieldCursor:      -1,
		HasCustomPackage:       hasCustomPackage,
		URLLinuxInput:          urlLinuxInput,
		URLLinuxBinaryInput:    urlLinuxBinary,
		URLWindowsBinaryInput:  urlWindowsBinary,
		URLLinuxCommandInput:   urlLinuxCommandInput,
		URLWindowsInput:        urlWindowsInput,
		URLWindowsCommandInput: urlWindowsCommandInput,
		URLFieldCursor:         -1,
		HasURLPackage:          hasURLPackage,
		PackageDeps:            packageDeps,
		DepsCursor:             0,
		EditingDeps:            false,
		EditingDepItem:         false,
		DepsManagerKey:         "",
		DepInput:               depInput,
	}

	m.activeForm = FormApplication
	m.Screen = ScreenAddForm
}

func (m Model) applicationRepositoryChoices(appIdx int) []workspace.Role {
	if m.Workspace == nil {
		return nil
	}
	roles := make([]workspace.Role, 0, 2)
	for _, role := range []workspace.Role{workspace.Public, workspace.Private} {
		if _, err := m.Workspace.Repository(role); err != nil {
			continue
		}
		if appIdx < 0 {
			roles = append(roles, role)
			continue
		}
		if appIdx >= len(m.Applications) {
			continue
		}
		appName := m.Applications[appIdx].Application.Name
		repo, _ := m.Workspace.Repository(role)
		for _, app := range repo.Config.Applications {
			if app.Name == appName {
				roles = append(roles, role)
				break
			}
		}
	}
	return roles
}

// getApplicationFieldType returns the field type at the current focus index
func (m *Model) getApplicationFieldType() applicationFieldType {
	if m.applicationForm == nil {
		return appFieldName
	}

	return m.applicationForm.GetFieldType()
}

// updateApplicationForm handles key events for the application form
func (m Model) updateApplicationForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}
	if m.applicationForm.WhenMode == forms.WhenModeChooser {
		return m.updateWhenChooser(msg)
	}

	// Handle deps list editing
	if m.applicationForm.EditingDeps {
		if m.applicationForm.EditingDepItem {
			return m.updateDepsItemInput(msg)
		}
		return m.updateDepsList(msg)
	}

	// Handle editing a git text field
	if m.applicationForm.EditingGitField {
		return m.updateApplicationGitFieldInput(msg)
	}

	// Handle editing an installer text field
	if m.applicationForm.EditingInstallerField {
		return m.updateApplicationInstallerFieldInput(msg)
	}

	if m.applicationForm.EditingCustomField || m.applicationForm.EditingURLField {
		return m.updateApplicationPackageMethodInput(msg)
	}

	// Handle editing a text field
	if m.applicationForm.EditingField {
		return m.updateApplicationFieldInput(msg)
	}

	// Handle editing package name
	if m.applicationForm.EditingPackage {
		return m.updateApplicationPackageInput(msg)
	}

	// Handle editing when expression
	if m.applicationForm.EditingWhen {
		return m.updateApplicationWhenInput(msg)
	}
	if m.getApplicationFieldType() == forms.AppFieldScope && isApplicationScopeSelectionKey(msg) {
		return m.updateApplicationRepositoryScope(msg)
	}

	// Handle packages list navigation
	if m.getApplicationFieldType() == appFieldPackages {
		if m.applicationForm.PackagesCursor == len(displayPackageManagers) && m.applicationForm.GitFieldCursor >= 0 {
			return m.updateApplicationGitFields(msg)
		}
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+1 && m.applicationForm.InstallerFieldCursor >= 0 {
			return m.updateApplicationInstallerFields(msg)
		}
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+2 && m.applicationForm.CustomFieldCursor >= 0 {
			return m.updateApplicationCustomFields(msg)
		}
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+3 && m.applicationForm.URLFieldCursor >= 0 {
			return m.updateApplicationURLFields(msg)
		}
		return m.updateApplicationPackagesList(msg)
	}

	if m, cmd, handled := m.handleCommonKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, FormNavKeys.Cancel):
		// Return to list view
		m.activeForm = FormNone
		m.applicationForm = nil
		m.Screen = ScreenResults
		return m, nil

	case key.Matches(msg, FormNavKeys.Down):
		m.applicationForm.FocusIndex++
		if m.applicationForm.FocusIndex > 4 {
			m.applicationForm.FocusIndex = 0
		}
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FormNavKeys.Up):
		m.applicationForm.FocusIndex--
		if m.applicationForm.FocusIndex < 0 {
			m.applicationForm.FocusIndex = 4
		}
		if m.getApplicationFieldType() == appFieldPackages {
			m.applicationForm.PackagesCursor = len(displayPackageManagers) + 1
			m.applicationForm.GitFieldCursor = -1
			m.applicationForm.InstallerFieldCursor = -1
		}
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FormNavKeys.TabNext):
		m.applicationForm.FocusIndex++
		if m.applicationForm.FocusIndex > 4 {
			m.applicationForm.FocusIndex = 0
		}
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FormNavKeys.TabPrev):
		m.applicationForm.FocusIndex--
		if m.applicationForm.FocusIndex < 0 {
			m.applicationForm.FocusIndex = 4
		}
		if m.getApplicationFieldType() == appFieldPackages {
			m.applicationForm.PackagesCursor = len(displayPackageManagers) + 1
			m.applicationForm.GitFieldCursor = -1
			m.applicationForm.InstallerFieldCursor = -1
		}
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FormNavKeys.Edit):
		// Enter edit mode for text fields
		ft := m.getApplicationFieldType()
		if ft == appFieldName || ft == appFieldDescription {
			m.enterApplicationFieldEditMode()
			return m, nil
		}
		if ft == appFieldWhen {
			m.applicationForm.OriginalValue = m.applicationForm.WhenInput.Value()
			if len(m.HostnameChoices) > 0 {
				m.startWhenChooser()
			} else {
				m.startWhenTextEdit()
			}
			return m, nil
		}

	case key.Matches(msg, FormNavKeys.Save):
		// Save the form
		if err := m.saveApplicationForm(); err != nil {
			m.applicationForm.Err = err.Error()
			return m, nil
		}
		// Success - go back to list
		m.activeForm = FormNone
		m.applicationForm = nil
		m.Screen = ScreenResults
		return m, tea.Batch(m.dispatchUncheckedPackageStates(), m.dispatchLoadingSubEntryStates())
	}

	// Clear error when navigating
	m.applicationForm.Err = ""

	return m, nil
}

// updateApplicationFieldInput handles key events when editing a text field
func (m Model) updateApplicationFieldInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	var cmd tea.Cmd
	ft := m.getApplicationFieldType()

	if m, cmd, handled := m.handleTextEditKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, TextEditKeys.Cancel):
		// Cancel editing and restore original value
		m.cancelApplicationFieldEdit()
		return m, nil

	case key.Matches(msg, TextEditKeys.Confirm) || key.Matches(msg, TextEditKeys.SaveForm):
		// Save and exit edit mode
		m.applicationForm.EditingField = false
		m.updateApplicationFormFocus()
		return m, nil
	}

	// Handle text input for the focused field
	switch ft {
	case appFieldName:
		m.applicationForm.NameInput, cmd = m.applicationForm.NameInput.Update(msg)
	case appFieldDescription:
		m.applicationForm.DescriptionInput, cmd = m.applicationForm.DescriptionInput.Update(msg)
	case appFieldPackages, appFieldWhen:
		// List/when fields don't need text input updates here
	}

	// Clear error when typing
	m.applicationForm.Err = ""

	return m, cmd
}

// updateApplicationPackagesList handles key events when packages list is focused
func (m Model) updateApplicationPackagesList(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	gitItemIdx := len(displayPackageManagers)
	installerItemIdx := len(displayPackageManagers) + 1
	customItemIdx := len(displayPackageManagers) + 2
	urlItemIdx := len(displayPackageManagers) + 3
	maxCursor := urlItemIdx

	if m, cmd, handled := m.handleCommonKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, FormNavKeys.Cancel):
		m.activeForm = FormNone
		m.applicationForm = nil
		m.Screen = ScreenResults
		return m, nil

	case key.Matches(msg, FormNavKeys.Up):
		if m.applicationForm.PackagesCursor > 0 {
			m.applicationForm.PackagesCursor--
			// Reset field cursors when moving between items
			m.applicationForm.GitFieldCursor = -1
			m.applicationForm.InstallerFieldCursor = -1
			m.applicationForm.CustomFieldCursor = -1
			m.applicationForm.URLFieldCursor = -1
		} else {
			// Move to previous field
			m.applicationForm.FocusIndex--
			m.updateApplicationFormFocus()
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.Down):
		switch {
		case m.applicationForm.PackagesCursor == gitItemIdx && m.applicationForm.HasGitPackage && m.applicationForm.GitFieldCursor == -1:
			m.applicationForm.GitFieldCursor = 0
		case m.applicationForm.PackagesCursor == installerItemIdx && m.applicationForm.HasInstallerPackage && m.applicationForm.InstallerFieldCursor == -1:
			m.applicationForm.InstallerFieldCursor = 0
		case m.applicationForm.PackagesCursor == customItemIdx && m.applicationForm.HasCustomPackage && m.applicationForm.CustomFieldCursor == -1:
			m.applicationForm.CustomFieldCursor = 0
		case m.applicationForm.PackagesCursor == urlItemIdx && m.applicationForm.HasURLPackage && m.applicationForm.URLFieldCursor == -1:
			m.applicationForm.URLFieldCursor = 0
		case m.applicationForm.PackagesCursor < maxCursor:
			m.applicationForm.PackagesCursor++
			m.applicationForm.GitFieldCursor = -1
			m.applicationForm.InstallerFieldCursor = -1
			m.applicationForm.CustomFieldCursor = -1
			m.applicationForm.URLFieldCursor = -1
		default:
			// Move to next field
			m.applicationForm.FocusIndex++
			if m.applicationForm.FocusIndex > 4 {
				m.applicationForm.FocusIndex = 0
			}
			m.applicationForm.ResetCursors()
			m.updateApplicationFormFocus()
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.TabNext):
		m.applicationForm.FocusIndex++
		if m.applicationForm.FocusIndex > 4 {
			m.applicationForm.FocusIndex = 0
		}
		m.applicationForm.ResetCursors()
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FormNavKeys.TabPrev):
		m.applicationForm.FocusIndex--
		m.applicationForm.GitFieldCursor = -1
		m.applicationForm.InstallerFieldCursor = -1
		m.applicationForm.CustomFieldCursor = -1
		m.applicationForm.URLFieldCursor = -1
		m.updateApplicationFormFocus()
		return m, nil

	case key.Matches(msg, FilesListKeys.Edit):
		return m.handlePackagesListActivate(gitItemIdx, installerItemIdx)

	case key.Matches(msg, FormNavKeys.Delete):
		return m.handlePackagesListDelete(gitItemIdx, installerItemIdx)

	case key.Matches(msg, key.NewBinding(key.WithKeys("p"))):
		// Enter deps editing for the current native manager
		if m.applicationForm.PackagesCursor >= 0 && m.applicationForm.PackagesCursor < len(displayPackageManagers) {
			manager := displayPackageManagers[m.applicationForm.PackagesCursor]
			m.applicationForm.DepsManagerKey = manager
			m.applicationForm.EditingDeps = true
			m.applicationForm.DepsCursor = 0
			return m, nil
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.Save):
		// Save the form
		if err := m.saveApplicationForm(); err != nil {
			m.applicationForm.Err = err.Error()
			return m, nil
		}
		m.activeForm = FormNone
		m.applicationForm = nil
		m.Screen = ScreenResults
		return m, tea.Batch(m.dispatchUncheckedPackageStates(), m.dispatchLoadingSubEntryStates())
	}

	return m, nil
}

// handlePackagesListActivate handles enter/space on the packages list
func (m Model) handlePackagesListActivate(gitItemIdx, installerItemIdx int) (tea.Model, tea.Cmd) {
	// Handle git item
	if m.applicationForm.PackagesCursor == gitItemIdx {
		if !m.applicationForm.HasGitPackage {
			m.applicationForm.HasGitPackage = true
		}
		m.applicationForm.GitFieldCursor = GitFieldURL
		return m, nil
	}
	// Handle installer item
	if m.applicationForm.PackagesCursor == installerItemIdx {
		if !m.applicationForm.HasInstallerPackage {
			m.applicationForm.HasInstallerPackage = true
		}
		m.applicationForm.InstallerFieldCursor = InstallerFieldLinux
		return m, nil
	}
	customItemIdx := len(displayPackageManagers) + 2
	if m.applicationForm.PackagesCursor == customItemIdx {
		m.applicationForm.HasCustomPackage = true
		m.applicationForm.CustomFieldCursor = 0
		return m, nil
	}
	urlItemIdx := len(displayPackageManagers) + 3
	if m.applicationForm.PackagesCursor == urlItemIdx {
		m.applicationForm.HasURLPackage = true
		m.applicationForm.URLFieldCursor = 0
		return m, nil
	}
	// Edit the selected package manager's package name
	if m.applicationForm.PackagesCursor < 0 || m.applicationForm.PackagesCursor >= len(displayPackageManagers) {
		return m, nil
	}
	manager := displayPackageManagers[m.applicationForm.PackagesCursor]
	currentValue := m.applicationForm.PackageManagers[manager]

	// Auto-populate with last package name if empty
	if currentValue == "" && m.applicationForm.LastPackageName != "" {
		currentValue = m.applicationForm.LastPackageName
	}

	m.applicationForm.EditingPackage = true
	m.applicationForm.PackageNameInput.SetValue(currentValue)
	m.applicationForm.PackageNameInput.Focus()
	m.applicationForm.PackageNameInput.SetCursor(len(currentValue))
	return m, nil
}

// handlePackagesListDelete handles delete/backspace on the packages list
func (m Model) handlePackagesListDelete(gitItemIdx, installerItemIdx int) (tea.Model, tea.Cmd) {
	// Handle git item deletion
	if m.applicationForm.PackagesCursor == gitItemIdx && m.applicationForm.GitFieldCursor == -1 {
		m.applicationForm.HasGitPackage = false
		m.applicationForm.GitFieldCursor = -1
		m.applicationForm.GitSudo = false
		m.applicationForm.GitURLInput.SetValue("")
		m.applicationForm.GitBranchInput.SetValue("")
		m.applicationForm.GitLinuxInput.SetValue("")
		m.applicationForm.GitWindowsInput.SetValue("")
		m.applicationForm.Err = ""
		return m, nil
	}
	// Handle installer item deletion
	if m.applicationForm.PackagesCursor == installerItemIdx && m.applicationForm.InstallerFieldCursor == -1 {
		m.applicationForm.HasInstallerPackage = false
		m.applicationForm.InstallerFieldCursor = -1
		m.applicationForm.InstallerLinuxInput.SetValue("")
		m.applicationForm.InstallerWindowsInput.SetValue("")
		m.applicationForm.InstallerBinaryInput.SetValue("")
		m.applicationForm.Err = ""
		return m, nil
	}
	customItemIdx := len(displayPackageManagers) + 2
	if m.applicationForm.PackagesCursor == customItemIdx && m.applicationForm.CustomFieldCursor == -1 {
		m.applicationForm.HasCustomPackage = false
		m.applicationForm.CustomFieldCursor = -1
		m.applicationForm.CustomLinuxInput.SetValue("")
		m.applicationForm.CustomWindowsInput.SetValue("")
		m.applicationForm.Err = ""
		return m, nil
	}
	urlItemIdx := len(displayPackageManagers) + 3
	if m.applicationForm.PackagesCursor == urlItemIdx && m.applicationForm.URLFieldCursor == -1 {
		m.applicationForm.HasURLPackage = false
		m.applicationForm.URLFieldCursor = -1
		m.applicationForm.URLLinuxInput.SetValue("")
		m.applicationForm.URLLinuxBinaryInput.SetValue("")
		m.applicationForm.URLWindowsBinaryInput.SetValue("")
		m.applicationForm.URLLinuxCommandInput.SetValue("")
		m.applicationForm.URLWindowsInput.SetValue("")
		m.applicationForm.URLWindowsCommandInput.SetValue("")
		m.applicationForm.Err = ""
		return m, nil
	}
	// Clear the package name for the selected manager
	if m.applicationForm.PackagesCursor < 0 || m.applicationForm.PackagesCursor >= len(displayPackageManagers) {
		return m, nil
	}
	manager := displayPackageManagers[m.applicationForm.PackagesCursor]
	delete(m.applicationForm.PackageManagers, manager)
	m.applicationForm.Err = ""
	return m, nil
}

// updateDepsList handles navigation within the deps list
func (m Model) updateDepsList(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	manager := m.applicationForm.DepsManagerKey
	deps := m.applicationForm.PackageDeps[manager]
	maxIdx := len(deps) // last position is "Add" button

	switch {
	case key.Matches(msg, FormNavKeys.Cancel):
		m.applicationForm.EditingDeps = false
		m.applicationForm.DepsManagerKey = ""
		return m, nil

	case key.Matches(msg, FormNavKeys.Up):
		if m.applicationForm.DepsCursor > 0 {
			m.applicationForm.DepsCursor--
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.Down):
		if m.applicationForm.DepsCursor < maxIdx {
			m.applicationForm.DepsCursor++
		}
		return m, nil

	case key.Matches(msg, FilesListKeys.Edit):
		if m.applicationForm.DepsCursor == maxIdx {
			// Add new dep
			m.applicationForm.EditingDepItem = true
			m.applicationForm.DepInput.SetValue("")
			m.applicationForm.DepInput.Focus()
			return m, nil
		}
		if m.applicationForm.DepsCursor < len(deps) {
			// Edit existing dep
			m.applicationForm.EditingDepItem = true
			m.applicationForm.DepInput.SetValue(deps[m.applicationForm.DepsCursor])
			m.applicationForm.DepInput.Focus()
			m.applicationForm.DepInput.SetCursor(len(deps[m.applicationForm.DepsCursor]))
			return m, nil
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.Delete):
		if m.applicationForm.DepsCursor < len(deps) {
			deps = append(deps[:m.applicationForm.DepsCursor], deps[m.applicationForm.DepsCursor+1:]...)
			if len(deps) == 0 {
				delete(m.applicationForm.PackageDeps, manager)
			} else {
				m.applicationForm.PackageDeps[manager] = deps
			}
			if m.applicationForm.DepsCursor > 0 && m.applicationForm.DepsCursor >= len(deps) {
				m.applicationForm.DepsCursor--
			}
		}
		return m, nil

	case key.Matches(msg, FormNavKeys.Save):
		if err := m.saveApplicationForm(); err != nil {
			m.applicationForm.Err = err.Error()
			return m, nil
		}
		m.activeForm = FormNone
		m.applicationForm = nil
		m.Screen = ScreenResults
		return m, tea.Batch(m.dispatchUncheckedPackageStates(), m.dispatchLoadingSubEntryStates())
	}

	return m, nil
}

// updateDepsItemInput handles text input when editing a dep item
func (m Model) updateDepsItemInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	var cmd tea.Cmd

	if m, cmd, handled := m.handleTextEditKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, TextEditKeys.Cancel):
		m.applicationForm.EditingDepItem = false
		m.applicationForm.DepInput.SetValue("")
		return m, nil

	case key.Matches(msg, TextEditKeys.Confirm):
		value := strings.TrimSpace(m.applicationForm.DepInput.Value())
		if value != "" {
			manager := m.applicationForm.DepsManagerKey
			deps := m.applicationForm.PackageDeps[manager]
			if m.applicationForm.DepsCursor < len(deps) {
				// Edit existing
				deps[m.applicationForm.DepsCursor] = value
				m.applicationForm.PackageDeps[manager] = deps
			} else {
				// Add new
				m.applicationForm.PackageDeps[manager] = append(deps, value)
			}
		}
		m.applicationForm.EditingDepItem = false
		m.applicationForm.DepInput.SetValue("")
		return m, nil
	}

	m.applicationForm.DepInput, cmd = m.applicationForm.DepInput.Update(msg)
	return m, cmd
}

// updateApplicationPackageInput handles key events when editing a package name
func (m Model) updateApplicationPackageInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	var cmd tea.Cmd

	if m, cmd, handled := m.handleTextEditKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, TextEditKeys.Cancel):
		// Cancel editing package name
		m.applicationForm.EditingPackage = false
		m.applicationForm.PackageNameInput.SetValue("")
		m.applicationForm.Err = ""
		return m, nil

	case key.Matches(msg, SearchKeys.Confirm) || key.Matches(msg, TextEditKeys.SaveForm):
		pkgName := strings.TrimSpace(m.applicationForm.PackageNameInput.Value())
		if m.applicationForm.PackagesCursor < 0 || m.applicationForm.PackagesCursor >= len(displayPackageManagers) {
			m.applicationForm.EditingPackage = false
			m.applicationForm.PackageNameInput.SetValue("")
			return m, nil
		}
		manager := displayPackageManagers[m.applicationForm.PackagesCursor]

		if pkgName != "" {
			m.applicationForm.PackageManagers[manager] = pkgName
			m.applicationForm.LastPackageName = pkgName // Remember for auto-populate
		} else {
			// Clear if empty
			delete(m.applicationForm.PackageManagers, manager)
		}

		m.applicationForm.EditingPackage = false
		m.applicationForm.PackageNameInput.SetValue("")
		return m, nil
	}

	// Handle text input
	m.applicationForm.PackageNameInput, cmd = m.applicationForm.PackageNameInput.Update(msg)
	m.applicationForm.Err = ""
	return m, cmd
}

// updateApplicationWhenInput handles key events when editing the when expression
func (m Model) updateApplicationWhenInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.applicationForm == nil {
		return m, nil
	}

	var cmd tea.Cmd

	if m, cmd, handled := m.handleTextEditKeys(msg); handled {
		return m, cmd
	}

	switch {
	case key.Matches(msg, TextEditKeys.Cancel):
		// Cancel editing and restore original value
		m.applicationForm.WhenInput.SetValue(m.applicationForm.OriginalValue)
		m.applicationForm.EditingWhen = false
		m.applicationForm.WhenInput.Blur()
		m.applicationForm.Err = ""
		return m, nil

	case key.Matches(msg, TextEditKeys.Confirm) || key.Matches(msg, TextEditKeys.SaveForm):
		// Save and exit edit mode
		m.applicationForm.EditingWhen = false
		m.applicationForm.WhenInput.Blur()
		return m, nil
	}

	// Handle text input
	m.applicationForm.WhenInput, cmd = m.applicationForm.WhenInput.Update(msg)
	m.applicationForm.Err = ""

	return m, cmd
}

// viewApplicationForm renders the application form
func (m Model) viewApplicationForm() string {
	if m.applicationForm == nil {
		return ""
	}

	var b strings.Builder
	ft := m.getApplicationFieldType()
	if m.Workspace != nil {
		label := "Repository scope: " + strings.ToUpper(string(m.applicationForm.RepositoryRole))
		if ft == forms.AppFieldScope {
			label = HelpKeyStyle.Render(label + "  [←/→ or enter to change]")
		}
		fmt.Fprintf(&b, "  %s\n\n", label)
	}

	// Name field
	nameLabel := "Name:"
	if ft == appFieldName {
		nameLabel = HelpKeyStyle.Render("Name:")
	}
	fmt.Fprintf(&b, "  %s\n", nameLabel)
	fmt.Fprintf(&b, "  %s\n\n", m.renderApplicationFieldValue(appFieldName, "(empty)"))

	// Description field
	descLabel := "Description:"
	if ft == appFieldDescription {
		descLabel = HelpKeyStyle.Render("Description:")
	}
	fmt.Fprintf(&b, "  %s\n", descLabel)
	fmt.Fprintf(&b, "  %s\n\n", m.renderApplicationFieldValue(appFieldDescription, "(optional)"))

	// Packages section
	packagesLabel := "Packages:"
	if ft == appFieldPackages {
		packagesLabel = HelpKeyStyle.Render("Packages:")
	}
	fmt.Fprintf(&b, "  %s\n", packagesLabel)

	if m.applicationForm.EditingDeps {
		// Show deps editing view instead of regular packages section
		b.WriteString(renderDepsSection(
			m.applicationForm.DepsManagerKey,
			m.applicationForm.PackageDeps[m.applicationForm.DepsManagerKey],
			m.applicationForm.DepsCursor,
			m.applicationForm.EditingDepItem,
			m.applicationForm.DepInput,
		))
	} else {
		b.WriteString(renderPackagesSection(
			ft == appFieldPackages,
			m.applicationForm.PackageManagers,
			m.applicationForm.PackagesCursor,
			m.applicationForm.EditingPackage,
			m.applicationForm.PackageNameInput,
			m.applicationForm.PackageDeps,
		))
		onGitItem := ft == appFieldPackages && m.applicationForm.PackagesCursor == len(displayPackageManagers)
		b.WriteString(renderGitPackageSection(
			ft == appFieldPackages,
			onGitItem,
			m.applicationForm.HasGitPackage,
			m.applicationForm.GitFieldCursor,
			m.applicationForm.EditingGitField,
			m.applicationForm.GitURLInput,
			m.applicationForm.GitBranchInput,
			m.applicationForm.GitLinuxInput,
			m.applicationForm.GitWindowsInput,
			m.applicationForm.GitSudo,
		))
		onInstallerItem := ft == appFieldPackages && m.applicationForm.PackagesCursor == len(displayPackageManagers)+1
		b.WriteString(renderInstallerPackageSection(
			ft == appFieldPackages,
			onInstallerItem,
			m.applicationForm.HasInstallerPackage,
			m.applicationForm.InstallerFieldCursor,
			m.applicationForm.EditingInstallerField,
			m.applicationForm.InstallerLinuxInput,
			m.applicationForm.InstallerWindowsInput,
			m.applicationForm.InstallerBinaryInput,
		))
		onCustomItem := ft == appFieldPackages && m.applicationForm.PackagesCursor == len(displayPackageManagers)+2
		b.WriteString(renderCustomPackageSection(ft == appFieldPackages, onCustomItem, m.applicationForm.HasCustomPackage, m.applicationForm.CustomFieldCursor, m.applicationForm.EditingCustomField, m.applicationForm.CustomLinuxInput, m.applicationForm.CustomWindowsInput))
		onURLItem := ft == appFieldPackages && m.applicationForm.PackagesCursor == len(displayPackageManagers)+3
		b.WriteString(renderURLPackageSection(ft == appFieldPackages, onURLItem, m.applicationForm))
	}
	b.WriteString("\n")

	// When section
	whenLabel := "When:"
	if ft == appFieldWhen {
		whenLabel = HelpKeyStyle.Render("When:")
	}
	fmt.Fprintf(&b, "  %s\n", whenLabel)
	if m.applicationForm.WhenMode == forms.WhenModeChooser {
		b.WriteString(m.renderWhenChooser())
	} else {
		b.WriteString(renderWhenField(ft == appFieldWhen, m.applicationForm.EditingWhen, m.applicationForm.WhenInput))
	}
	b.WriteString("\n")

	// Error message
	if m.applicationForm.Err != "" {
		b.WriteString(ErrorStyle.Render("  Error: " + m.applicationForm.Err))
		b.WriteString("\n\n")
	}

	// Help
	b.WriteString(m.renderApplicationFormHelp())

	return BaseStyle.Render(b.String())
}

func (m Model) updateApplicationRepositoryScope(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := m.applicationForm
	if f == nil {
		return m, nil
	}
	if len(f.RepositoryChoices) < 2 {
		return m, nil
	}
	step := 0
	switch msg.String() {
	case "left", "h":
		step = -1
	case "right", "l", "enter", "e":
		step = 1
	default:
		return m, nil
	}
	index := 0
	for i, role := range f.RepositoryChoices {
		if role == f.RepositoryRole {
			index = i
			break
		}
	}
	index = (index + step + len(f.RepositoryChoices)) % len(f.RepositoryChoices)
	selected := f.RepositoryChoices[index]
	drafts := f.RepositoryDrafts
	if drafts == nil {
		drafts = make(map[workspace.Role]*forms.ApplicationForm)
	}
	currentDraft := *f
	currentDraft.RepositoryDrafts = nil
	drafts[f.RepositoryRole] = &currentDraft
	sharedName, originalName := f.NameInput.Value(), f.OriginalAppName
	appIdx := -1
	if originalName != "" {
		for i := range m.Applications {
			if m.Applications[i].Application.Name == originalName {
				appIdx = i
				break
			}
		}
	}
	m.initApplicationFormForRole(appIdx, selected)
	next := m.applicationForm
	next.NameInput.SetValue(sharedName)
	next.OriginalAppName = originalName
	next.RepositoryDrafts = drafts
	if draft := drafts[selected]; draft != nil {
		restored := *draft
		restored.NameInput.SetValue(sharedName)
		restored.OriginalAppName = originalName
		restored.EditAppIdx = next.EditAppIdx
		restored.RepositoryChoices = next.RepositoryChoices
		restored.RepositoryDrafts = drafts
		m.applicationForm = &restored
		next = m.applicationForm
	}
	next.FocusIndex = 4
	next.UpdateFocus()
	return m, nil
}

func isApplicationScopeSelectionKey(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "left", "h", "right", "l", "enter", "e":
		return true
	default:
		return false
	}
}

// renderApplicationFieldValue renders a field value with appropriate styling
func (m Model) renderApplicationFieldValue(fieldType applicationFieldType, placeholder string) string {
	if m.applicationForm == nil {
		return placeholder
	}

	currentFt := m.getApplicationFieldType()
	isEditing := m.applicationForm.EditingField && currentFt == fieldType
	isFocused := currentFt == fieldType

	var input textinput.Model
	switch fieldType {
	case appFieldName:
		input = m.applicationForm.NameInput
	case appFieldDescription:
		input = m.applicationForm.DescriptionInput
	case appFieldPackages, appFieldWhen:
		return placeholder
	default:
		return placeholder
	}

	if isEditing {
		return input.View()
	}

	value := input.Value()
	if value == "" {
		value = MutedTextStyle.Render(placeholder)
	}

	if isFocused {
		return SelectedMenuItemStyle.Render(value)
	}
	return value
}

// renderApplicationFormHelp renders context-sensitive help for the application form
func (m Model) renderApplicationFormHelp() string {
	if m.applicationForm == nil {
		return ""
	}

	ft := m.getApplicationFieldType()

	if m.applicationForm.WhenMode == forms.WhenModeChooser {
		applyBinding := key.NewBinding(
			key.WithKeys("enter", "e"),
			key.WithHelp("enter/e", "apply"),
		)
		return RenderHelpFromBindings(m.width,
			FormNavKeys.Up,
			FormNavKeys.Down,
			FormNavKeys.Toggle,
			applyBinding,
			FormNavKeys.Save,
			FormNavKeys.Cancel,
		)
	}

	if m.applicationForm.EditingDeps {
		if m.applicationForm.EditingDepItem {
			return RenderHelpFromBindings(m.width,
				TextEditKeys.Confirm,
				TextEditKeys.Cancel,
			)
		}
		depsBinding := key.NewBinding(key.WithKeys("enter", "e"), key.WithHelp("enter/e", "edit"))
		return RenderHelpFromBindings(m.width,
			depsBinding,
			FormNavKeys.Delete,
			FormNavKeys.Cancel,
		)
	}

	if m.applicationForm.EditingGitField || m.applicationForm.EditingInstallerField {
		return RenderHelpFromBindings(m.width,
			TextEditKeys.Confirm,
			TextEditKeys.SaveForm,
			TextEditKeys.Cancel,
		)
	}

	if m.applicationForm.EditingPackage {
		return RenderHelpFromBindings(m.width,
			TextEditKeys.Confirm,
			TextEditKeys.SaveForm,
			TextEditKeys.Cancel,
		)
	}

	if m.applicationForm.EditingWhen {
		return RenderHelpFromBindings(m.width,
			TextEditKeys.Confirm,
			TextEditKeys.SaveForm,
			TextEditKeys.Cancel,
		)
	}

	if m.applicationForm.EditingField {
		return RenderHelpFromBindings(m.width,
			TextEditKeys.Confirm,
			TextEditKeys.SaveForm,
			TextEditKeys.Cancel,
		)
	}

	if ft == appFieldPackages {
		// Git package states
		if m.applicationForm.PackagesCursor == len(displayPackageManagers) {
			if !m.applicationForm.HasGitPackage {
				addBinding := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "add"))
				return RenderHelpFromBindings(m.width, addBinding, FormNavKeys.Save)
			}
			if m.applicationForm.GitFieldCursor == -1 {
				return RenderHelpFromBindings(m.width, FormNavKeys.Delete, FormNavKeys.Save)
			}
			if m.applicationForm.GitFieldCursor == GitFieldSudo {
				return RenderHelpFromBindings(m.width, FormNavKeys.Toggle, FormNavKeys.Save)
			}
			return RenderHelpFromBindings(m.width, FormNavKeys.Edit, FormNavKeys.Save)
		}
		// Installer package states
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+1 {
			if !m.applicationForm.HasInstallerPackage {
				addBinding := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "add"))
				return RenderHelpFromBindings(m.width, addBinding, FormNavKeys.Save)
			}
			if m.applicationForm.InstallerFieldCursor == -1 {
				return RenderHelpFromBindings(m.width, FormNavKeys.Delete, FormNavKeys.Save)
			}
			return RenderHelpFromBindings(m.width, FormNavKeys.Edit, FormNavKeys.Save)
		}
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+2 {
			if !m.applicationForm.HasCustomPackage {
				addBinding := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "add"))
				return RenderHelpFromBindings(m.width, addBinding, FormNavKeys.Save)
			}
			if m.applicationForm.CustomFieldCursor == -1 {
				return RenderHelpFromBindings(m.width, FormNavKeys.Delete, FormNavKeys.Save)
			}
			return RenderHelpFromBindings(m.width, FormNavKeys.Edit, FormNavKeys.Save)
		}
		if m.applicationForm.PackagesCursor == len(displayPackageManagers)+3 {
			if !m.applicationForm.HasURLPackage {
				addBinding := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "add"))
				return RenderHelpFromBindings(m.width, addBinding, FormNavKeys.Save)
			}
			if m.applicationForm.URLFieldCursor == -1 {
				return RenderHelpFromBindings(m.width, FormNavKeys.Delete, FormNavKeys.Save)
			}
			return RenderHelpFromBindings(m.width, FormNavKeys.Edit, FormNavKeys.Save)
		}
		// Bounds check for packagesCursor
		depsBinding := key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "deps"))
		if m.applicationForm.PackagesCursor >= 0 && m.applicationForm.PackagesCursor < len(displayPackageManagers) {
			manager := displayPackageManagers[m.applicationForm.PackagesCursor]
			if m.applicationForm.PackageManagers[manager] != "" {
				return RenderHelpFromBindings(m.width,
					FormNavKeys.Edit,
					depsBinding,
					FormNavKeys.Delete,
					FormNavKeys.Save,
				)
			}
		}
		return RenderHelpFromBindings(m.width,
			FormNavKeys.Edit,
			depsBinding,
			FormNavKeys.Save,
		)
	}

	if ft == appFieldWhen {
		return RenderHelpFromBindings(m.width,
			FormNavKeys.Edit,
			FormNavKeys.Save,
		)
	}
	if ft == forms.AppFieldScope {
		return RenderHelpFromBindings(m.width,
			key.NewBinding(key.WithKeys("left", "h", "right", "l", "enter", "e"), key.WithHelp("←/→", "choose repository scope")),
			FormNavKeys.Save,
			FormNavKeys.Cancel,
		)
	}

	// Text field focused (not editing)
	return RenderHelpFromBindings(m.width,
		FormNavKeys.Edit,
		FormNavKeys.Save,
	)
}

// saveApplicationForm validates and saves the application form
func (m *Model) saveApplicationForm() error {
	if m.applicationForm == nil {
		return errors.New("no form data")
	}

	name, description, when, pkg, err := m.applicationForm.BuildApplication()
	if err != nil {
		return err
	}
	if strings.TrimSpace(when) != "" {
		if m.Renderer == nil {
			return errors.New("cannot validate when expression without a renderer")
		}
		if _, err := m.Renderer.RenderString("when", when); err != nil {
			return fmt.Errorf("invalid when expression: %w", err)
		}
	}
	if m.Workspace != nil {
		form := m.applicationForm
		if form.OriginalAppName != "" {
			return m.saveWorkspaceApplication(form.RepositoryRole, form.OriginalAppName, name, description, when, pkg)
		}
		if err := m.validateWorkspaceTargets(); err != nil {
			return fmt.Errorf("validating workspace targets: %w", err)
		}
		app := config.Application{Name: name, Description: description, When: when, Package: pkg}
		if err := m.Workspace.AddApplication(context.Background(), form.RepositoryRole, app, m.DryRun); err != nil {
			if isCommittedTransactionError(err) {
				form.OriginalAppName = name
			}
			return m.reconcileCommittedWorkspaceError(err, nil, app.Name)
		}
		if m.DryRun {
			m.results = []ResultItem{{Name: name, Success: true, Message: "Would add application (dry-run)"}}
			return nil
		}
		return m.refreshWorkspace(nil, name)
	}

	// Save based on edit mode
	if m.applicationForm.EditAppIdx >= 0 {
		return m.saveEditedApplication(m.applicationForm.EditAppIdx, name, description, when, pkg)
	}
	return m.saveNewApplication(config.Application{
		Name:        name,
		Description: description,
		When:        when,
		Package:     pkg,
		Entries:     []config.SubEntry{}, // Empty entries initially
	})
}

// updateApplicationFormFocus updates which input field is focused
func (m *Model) updateApplicationFormFocus() {
	if m.applicationForm == nil {
		return
	}
	m.applicationForm.UpdateFocus()
}

// enterApplicationFieldEditMode enters edit mode for the current text field
func (m *Model) enterApplicationFieldEditMode() {
	if m.applicationForm == nil {
		return
	}
	m.applicationForm.EnterFieldEditMode()
}

// cancelApplicationFieldEdit cancels editing and restores the original value
func (m *Model) cancelApplicationFieldEdit() {
	if m.applicationForm == nil {
		return
	}
	m.applicationForm.CancelFieldEdit()
}

// NewApplicationForm delegates to forms.NewApplicationForm.
var NewApplicationForm = forms.NewApplicationForm
