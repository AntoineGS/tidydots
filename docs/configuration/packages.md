# Packages

The `package` field on an [Application](applications.md) defines how to install the software associated with that application. tidydots supports multiple installation methods: system package managers, git repository clones, custom shell commands, installer scripts, and URL downloads.

## Package Schema (EntryPackage)

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `managers` | map[string]ManagerValue | no | Package manager mappings |
| `custom` | map[string]string | no | OS-specific custom shell commands |
| `url` | map[string]URLInstallSpec | no | OS-specific URL download + install |

At least one of `managers`, `custom`, or `url` should be specified for the package to be installable.

## Installation Methods

tidydots first selects and validates one main installation method, then
installs applicable dependencies, then runs that selected main method. Main
method selection uses this order:

1. **Git packages** (if `managers.git` is defined)
2. **Installer packages** (if `managers.installer` is defined)
3. **Standard package managers** (the selected configured manager)
4. **Custom commands** (if `custom` has a command for the current OS)
5. **URL downloads** (if `url` has a spec for the current OS)

### Standard Package Managers

Map package manager names to package identifiers. tidydots selects the first available manager on the system.

```yaml
package:
  managers:
    pacman: "neovim"
    apt: "neovim"
    brew: "neovim"
    winget: "Neovim.Neovim"
    scoop: "neovim"
```

Each key is a package manager name and the value is the package identifier string for that manager.

### Package Dependencies

You can declare dependencies for any standard package manager. Dependencies are installed before the main package.

**Same-manager dependencies** (most common case):

```yaml
package:
  managers:
    winget:
      name: "sxyazi.yazi"
      deps:
        - "GnuWin32.Jq"
        - "Gyan.FFmpeg"
        - "sharkdp.fd"
    pacman: "yazi"  # No deps needed, pacman handles transitive deps
```

When a manager entry has dependencies, it uses the object form with `name` and `deps` instead of a plain string. If dependencies are removed, it collapses back to the plain string form.

**Cross-manager dependencies** (for installer/custom packages):

When an application is installed via `installer` or `custom`, you can declare dependencies from native package managers using a deps-only entry (no `name` field):

```yaml
package:
  managers:
    apt:
      deps:
        - "libssl-dev"
        - "cmake"
    installer:
      command:
        linux: "curl -fsSL https://example.com/install.sh | sh"
      binary: "mytool"
```

In this example, `libssl-dev` and `cmake` are installed via `apt` before the installer command runs.

**Dependency fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | no | Package identifier for the manager (omit for deps-only entries) |
| `deps` | list of strings | no | Package names to install as dependencies |

**Behavior:**

- All dependencies across eligible standard managers are installed first, before the main package
- Package status checks those same dependencies; a missing dependency makes the application actionable in the TUI and `tidydots status --actions`, even if the main package is installed
- If any dependency fails, or the selected main method is invalid for this OS, the main installation is aborted
- tidydots validates the selected main method before running dependencies; an invalid git target or URL, a blank git target, or a missing installer command for the OS therefore runs no dependencies
- A deps-only manager entry is never selected as the main installation method
- The plain string form (`pacman: "yazi"`) is equivalent to `pacman: { name: "yazi" }` with no deps

### Git Packages

Clone or update a git repository as a package. The `managers.git` key takes a nested object instead of a string.

```yaml
package:
  managers:
    git:
      url: "https://github.com/tmux-plugins/tpm.git"
      branch: "master"
      targets:
        linux: "~/.tmux/plugins/tpm"
      sudo: false
```

**Git package fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `url` | string | yes | Repository URL to clone |
| `branch` | string | no | Branch to clone (defaults to repo default branch) |
| `targets` | map[string]string | yes | OS-specific clone destination paths |
| `sudo` | bool | no | Run git commands with sudo (default: false) |

**Behavior:**

- If the target directory exists and contains a `.git/` subdirectory, tidydots runs `git pull` to update
- If the target directory does not exist, tidydots runs `git clone`
- Paths support `~` expansion

### Installer Packages

Run OS-specific shell commands to install software. The `managers.installer` key takes a nested object with a command map and optional binary check.

```yaml
package:
  managers:
    installer:
      command:
        linux: "curl -fsSL https://example.com/install.sh | sh"
        windows: "irm https://example.com/install.ps1 | iex"
      binary: "mytool"
```

**Installer package fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `command` | map[string]string | yes | OS-specific shell commands to run |
| `binary` | string | no | Binary name to check if already installed (via PATH lookup) |

**Behavior:**

- On Linux, commands run via `sh -c`
- On Windows, commands run via `powershell -Command`
- If `binary` is specified, tidydots checks if it exists in PATH before running the install command

!!! warning "Security"
    Installer commands execute arbitrary shell commands from your configuration file. Only use configurations you trust.

### Custom Commands

Run an OS-specific shell command. Unlike installer packages, custom commands are defined outside the `managers` map.

```yaml
package:
  custom:
    linux: "cargo install ripgrep"
    windows: "cargo install ripgrep"
```

| Key | Value |
|-----|-------|
| OS name (`linux`, `windows`) | Shell command to execute |

**Behavior:**

- On Linux, runs via `sh -c`
- On Windows, runs via `powershell -Command`

!!! warning "Security"
    Custom commands execute arbitrary shell commands from your configuration file. Only use configurations you trust.

#### Editing custom packages in the TUI

The application form shows **Custom** as a package method below the standard managers. Press `enter` on it to add the section, then edit the Linux and Windows command fields. At least one command is required. Removing the section clears both OS values. The form validates this requirement when saving.

### URL Downloads

Download a file from a URL and run an install command against it.

```yaml
package:
  url:
    linux:
      url: "https://github.com/example/tool/releases/latest/download/tool-linux-amd64.tar.gz"
      command: "tar xzf {file} -C ~/.local/bin"
      binary: "tool"
    windows:
      url: "https://github.com/example/tool/releases/latest/download/tool-windows.zip"
      command: "Expand-Archive -Path {file} -DestinationPath $HOME/.local/bin"
```

**URL install fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `url` | string | yes | URL to download |
| `command` | string | yes | Shell command to run after download. Use `{file}` as placeholder for the downloaded file path |
| `binary` | string | no | Executable to look up in `PATH` for installed status on this OS |

**Behavior:**

- Status checks the selected OS's `binary` and any planned dependencies. Without `binary`, URL packages report missing. The check never runs the installer or downloads the file.
- An explicit install still downloads the file to a temporary directory, even if the binary exists.
- The `{file}` placeholder in `command` is replaced with the path to the downloaded file
- On Linux, download uses `curl -fsSL`; on Windows, uses `Invoke-WebRequest`
- The temporary directory is cleaned up after installation

!!! warning "Security"
    URL downloads execute content from external sources. Only use URLs you trust.

#### Editing URL packages in the TUI

The application form shows **URL download** below Custom. Each OS has two fields: the download URL and the command to run after downloading. Both fields must be supplied for an OS if either is present. Use `{file}` in the command to refer to the temporary downloaded file. Removing the section clears all URL and command values. The form rejects incomplete OS specifications when saving.

## Supported Package Managers

| Platform | Managers | Notes |
|----------|----------|-------|
| Arch Linux | `pacman`, `yay`, `paru` | `yay` and `paru` are AUR helpers |
| Debian / Ubuntu | `apt` | Uses `apt-get install -y` |
| Fedora / RHEL | `dnf` | Uses `dnf install -y` |
| macOS | `brew` | Homebrew |
| Windows | `winget`, `scoop`, `choco` | Windows Package Manager, Scoop, Chocolatey |

All standard managers are detected by checking if their binary is available in PATH.

## Manager Selection

tidydots selects which package manager to use through a priority system:

### 1. manager_priority (Highest Priority)

If `manager_priority` is set in `tidydots.yaml`, tidydots considers its managers
in order and uses the first one that both has a package name configured for this
application and is available on the system.

```yaml
manager_priority:
  - paru
  - yay
  - pacman
```

### 2. default_manager

If no priority candidate applies, tidydots checks `default_manager`. It must be
configured for the application and available to be selected.

```yaml
default_manager: "yay"
```

### 3. Auto-Selection (Fallback)

If neither setting applies, tidydots uses the first available manager that has
a package name configured for the application, in platform discovery order:

=== "Linux / macOS"

    Tried in order: `yay` > `paru` > `pacman` > `apt` > `dnf` > `brew`

=== "Windows"

    Tried in order: `winget` > `scoop` > `choco`

The first available manager wins.

!!! note
    Manager selection applies only to standard package managers. Git and
    installer methods take precedence over ordinary managers; custom commands
    and URL downloads are fallbacks. Dependency-only manager values participate
    only in the dependency phase, not main-method selection.

## Package audit rules

The optional **top-level** `audit.packages` list records decisions about installed names, separate from `applications`. Rules never install anything.

```yaml
version: 3
audit:
  packages:
    - name: linux
      action: baseline
      when: '{{ eq .Distro "arch" }}'
      reason: Kernel selected by the ISO profile
    - name: local-tool
      action: ignore
      when: '{{ eq .Hostname "desktop" }}'
    - name: ripgrep
      action: defer
      reason: Check whether bootstrap provides this
```

`name` and `action` are required. `when` and `reason` are optional. No `when` means all hosts. More than one active rule for a name across either repository stops the audit. Keep sensitive rules in the private repository. Use a client that understands `audit` when editing: older versions may drop this field on save.

[Package audit](../cli/reference.md#tidydots-audit) selects pacman, paru and yay targets and declared prerequisites using the current install plan. It matches exact installed names first, then unique virtual providers. Multiple possible providers produce a warning rather than an arbitrary choice. Matching is name-based, not version solving. The report partitions explicit packages as follows:

| State | Meaning |
|---|---|
| `managed` | Matches a selected target; takes precedence over a rule. |
| `baseline` | Rule `baseline`: supplied by the installer or bootstrap. No baseline is guessed. |
| `ignored` | Rule `ignore`: intentional exception. |
| `deferred` | Rule `defer`: still in the review queue. |
| `dependency` | Required directly or transitively by a managed or baseline package on this host. |
| `unexplained` | No coverage found. Review before deciding. |

The dependency walk crosses packages installed as dependencies but excludes optional edges. Ignored and deferred packages do not start walks. An unmatched declaration is reported separately. Shell scripts, setup commands and custom installer effects are not inferred. The current graph and locally available managers are **not a simulation of a clean install**; check the baseline and verify on a disposable system.

## Complete Examples

### Application with Multiple Manager Types

```yaml
applications:
  - name: "development-tools"
    description: "Core development environment"
    entries:
      - name: "dev-config"
        backup: "./dev"
        targets:
          linux: "~/.config/dev"
    package:
      managers:
        pacman: "base-devel"
        apt: "build-essential"
        brew: "gcc"
```

### Git Repository Package

```yaml
applications:
  - name: "tmux"
    description: "Terminal multiplexer"
    when: '{{ eq .OS "linux" }}'
    entries:
      - name: "tmux-config"
        backup: "./tmux"
        targets:
          linux: "~/.config/tmux"
    package:
      managers:
        git:
          url: "https://github.com/tmux-plugins/tpm.git"
          branch: "master"
          targets:
            linux: "~/.tmux/plugins/tpm"
```

### Installer with Binary Check

```yaml
applications:
  - name: "starship"
    description: "Cross-shell prompt"
    entries:
      - name: "starship-config"
        backup: "./starship"
        targets:
          linux: "~/.config"
    package:
      managers:
        pacman: "starship"
        brew: "starship"
        installer:
          command:
            linux: "curl -sS https://starship.rs/install.sh | sh -s -- -y"
            windows: "winget install --id Starship.Starship"
          binary: "starship"
```

In this example, if `pacman` or `brew` is available, that manager is used. Otherwise, the installer command runs -- but only if `starship` is not already found in PATH.

### Custom Command Fallback

```yaml
applications:
  - name: "rust"
    description: "Rust programming language"
    entries: []
    package:
      managers:
        pacman: "rust"
        apt: "rustc"
        brew: "rust"
      custom:
        linux: "curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y"
```

### URL Download

```yaml
applications:
  - name: "lazygit"
    description: "Terminal UI for git"
    entries: []
    package:
      managers:
        pacman: "lazygit"
        brew: "lazygit"
      url:
        linux:
          url: "https://github.com/jesseduffield/lazygit/releases/latest/download/lazygit_0.40_Linux_x86_64.tar.gz"
          command: "tar xzf {file} -C ~/.local/bin lazygit"
```

### Combining All Methods

```yaml
applications:
  - name: "tool"
    description: "Example with all installation methods"
    entries: []
    package:
      managers:
        pacman: "tool"
        apt: "tool"
        installer:
          command:
            linux: "curl -fsSL https://example.com/install.sh | sh"
          binary: "tool"
      custom:
        windows: "choco install tool -y"
      url:
        linux:
          url: "https://example.com/tool-linux.tar.gz"
          command: "tar xzf {file} -C ~/.local/bin"
```

tidydots selects and validates the main method first: git (if defined), then
installer, then a configured available standard manager, then custom, then URL.
It installs applicable dependencies before that selected main method. A failure
in the selected method is reported; tidydots does not silently continue to a
later method.

### Application with Package Dependencies

```yaml
applications:
  - name: "yazi"
    description: "Terminal file manager"
    entries:
      - name: "yazi-config"
        backup: "./yazi"
        targets:
          linux: "~/.config/yazi"
          windows: "~/AppData/Roaming/yazi/config"
    package:
      managers:
        pacman: "yazi"
        winget:
          name: "sxyazi.yazi"
          deps:
            - "GnuWin32.Jq"
            - "Gyan.FFmpeg"
            - "sharkdp.fd"
            - "BurntSushi.ripgrep.MSVC"
```
