package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	mauve   = lipgloss.Color("#cba6f7")
	blue    = lipgloss.Color("#89b4fa")
	sky     = lipgloss.Color("#89dce5")
	green   = lipgloss.Color("#a6e3a1")
	yellow  = lipgloss.Color("#f9e2af")
	red     = lipgloss.Color("#f38ba8")
	teal    = lipgloss.Color("#94e2d5")
	overlay = lipgloss.Color("#6c7086")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(mauve)
	success    = lipgloss.NewStyle().Foreground(green)
	warning    = lipgloss.NewStyle().Foreground(yellow)
	errorStyle = lipgloss.NewStyle().Foreground(red)
	info       = lipgloss.NewStyle().Foreground(blue)
	bold       = lipgloss.NewStyle().Bold(true)
)

const gitDefaultBranch = "main"
const gitRepoURL = "git@github.com:waldirborbajr/nixos-config.git"

type hostEntry struct {
	Key    string
	Label  string
	Host   string // Machine hostname
}

type NixOSManager struct {
	NIXOSDir   string
	Host       string
	Branch     string
	flakeAttrs []hostEntry
}

func NewNixOSManager() *NixOSManager {
	dir := os.Getenv("NIXOS_DIR")
	if dir == "" {
		wd, err := os.Getwd()
		if err == nil && wd != "" {
			dir = wd
		} else {
			ex, _ := os.Executable()
			dir = filepath.Dir(ex)
		}
	}

	manager := &NixOSManager{NIXOSDir: dir}
	manager.flakeAttrs = manager.loadHosts()
	// Fallback to hardcoded hosts if hosts.conf doesn't exist
	if len(manager.flakeAttrs) == 0 {
		manager.flakeAttrs = []hostEntry{
			{Key: "m2utm", Label: "MacBook M2 - UTM", Host: "macutm"},
			{Key: "dell", Label: "Dell Inspiron 1456", Host: "dell1456"},
			{Key: "macbook2011", Label: "MacBook Pro 13in (2011)", Host: "mac2011"},
		}
	}
	return manager
}

func (m *NixOSManager) loadHosts() []hostEntry {
	path := filepath.Join(m.NIXOSDir, "hosts.conf")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	lines := strings.Split(string(data), "\n")
	var hosts []hostEntry
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		label := strings.TrimSpace(parts[1])
		label = strings.Trim(label, "\"'")
		if key == "" || label == "" {
			continue
		}
		// Extract hostname from label if in format "label (hostname)"
		host := key
		if idx := strings.Index(label, "("); idx != -1 {
			if endIdx := strings.Index(label, ")"); endIdx != -1 {
				host = strings.TrimSpace(label[idx+1:endIdx])
				label = strings.TrimSpace(label[:idx])
			}
		}
		hosts = append(hosts, hostEntry{Key: key, Label: label, Host: host})
	}
	return hosts
}

func clearScreen() {
	fmt.Print("\033[H\033[2J")
}

// ==================== Helpers ====================

func (m *NixOSManager) execCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = m.NIXOSDir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

func (m *NixOSManager) execCmdWithStdin(name string, stdin io.Reader, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = m.NIXOSDir
	cmd.Stdin = stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (m *NixOSManager) sudoCmd(name string, args ...string) error {
	cmd := exec.Command("sudo", append([]string{name}, args...)...)
	cmd.Dir = m.NIXOSDir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (m *NixOSManager) sudoCmdWithStdin(name string, stdin io.Reader, args ...string) error {
	cmd := exec.Command("sudo", append([]string{name}, args...)...)
	cmd.Dir = m.NIXOSDir
	cmd.Stdin = stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func confirm(question string) bool {
	fmt.Printf("%s [y/N] ", warning.Render(question))
	var resp string
	fmt.Scanln(&resp)
	return strings.ToLower(resp) == "y" || strings.ToLower(resp) == "s"
}

// ==================== Selection Models ====================

type selectionModel struct {
	title    string
	options  []string
	cursor   int
	selected string
}

func (m selectionModel) Init() tea.Cmd { return nil }

func (m selectionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			if m.cursor < len(m.options)-1 {
				m.cursor++
			}
			return m, nil
		case "enter":
			m.selected = m.options[m.cursor]
			return m, tea.Quit
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m selectionModel) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.title) + "\n\n")
	for i, option := range m.options {
		if i == m.cursor {
			b.WriteString(lipgloss.NewStyle().Foreground(mauve).Render("> "+option) + "\n")
		} else {
			b.WriteString("  " + option + "\n")
		}
	}
	b.WriteString("\nUse ↑/↓ ou k/j para navegar, Enter para selecionar, q para sair\n")
	return b.String()
}

func (m *NixOSManager) runSelection(title string, options []string) string {
	if len(options) == 0 {
		return ""
	}

	model := selectionModel{title: title, options: options}
	final, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil {
		return ""
	}

	if result, ok := final.(selectionModel); ok {
		return result.selected
	}
	return ""
}

// selectFlakeAttr - priority: explicit arg > NIXOS_FLAKE_ATTR env var > interactive prompt
func (m *NixOSManager) selectFlakeAttr(hostArg string) string {
	// 1. Check explicit argument
	if hostArg != "" {
		for _, entry := range m.flakeAttrs {
			if entry.Key == hostArg {
				return hostArg
			}
		}
		var opts []string
		for _, e := range m.flakeAttrs {
			opts = append(opts, e.Key)
		}
		fmt.Printf(errorStyle.Render("Unknown host: %s (options: %s)\n"), hostArg, strings.Join(opts, ", "))
		return ""
	}

	// 2. Check NIXOS_FLAKE_ATTR environment variable
	if envHost := os.Getenv("NIXOS_FLAKE_ATTR"); envHost != "" {
		for _, entry := range m.flakeAttrs {
			if entry.Key == envHost {
				return envHost
			}
		}
		fmt.Printf(warning.Render("NIXOS_FLAKE_ATTR='%s' is invalid, ignoring.\n"), envHost)
	}

	// 3. Interactive prompt - show with numbers like shell script
	fmt.Println(info.Render("Available hosts:"))
	for i, entry := range m.flakeAttrs {
		fmt.Printf("  %s %d) %s %s\n", 
			yellow.Render("●"), 
			i+1, 
			bold.Render(entry.Label),
			overlay.Render(fmt.Sprintf("(%s)", entry.Host)))
	}
	
	fmt.Printf("%s Choose a host [1-%d]: ", info.Render("?"), len(m.flakeAttrs))
	var choice string
	fmt.Scanln(&choice)
	
	if idx, err := strconv.Atoi(choice); err == nil && idx >= 1 && idx <= len(m.flakeAttrs) {
		return m.flakeAttrs[idx-1].Key
	}
	
	fmt.Println(errorStyle.Render("Invalid choice."))
	return ""
}

func (m *NixOSManager) promptHost() string {
	return m.selectFlakeAttr("")
}

func (m *NixOSManager) detectFlakeAttr() string {
	// Try multiple ways to get hostname like shell script
	hostname, err := os.Hostname()
	if err != nil {
		// Try reading /etc/hostname as fallback
		if data, err := os.ReadFile("/etc/hostname"); err == nil {
			hostname = strings.TrimSpace(string(data))
		} else {
			return ""
		}
	}
	hostname = strings.Split(hostname, ".")[0] // Get short hostname
	
	for _, entry := range m.flakeAttrs {
		if entry.Host == hostname {
			return entry.Key
		}
	}
	return ""
}

// ==================== Git ====================

func (m *NixOSManager) listGitBranches() []string {
	_, _ = m.execCmd("git", "fetch", "--all", "--prune", "--quiet")
	out, _ := m.execCmd("git", "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	locals := strings.Fields(out)
	out, _ = m.execCmd("git", "for-each-ref", "--format=%(refname:strip=3)", "refs/remotes/origin/")
	remotes := strings.Fields(out)

	set := make(map[string]bool)
	for _, b := range append(locals, remotes...) {
		if b != "" && b != "HEAD" && b != "origin" {
			set[b] = true
		}
	}
	var bs []string
	for b := range set {
		bs = append(bs, b)
	}
	return bs
}

func (m *NixOSManager) selectGitBranch() {
	branches := m.listGitBranches()
	
	// If no branches or only default branch, use default automatically
	if len(branches) == 0 || (len(branches) == 1 && branches[0] == gitDefaultBranch) {
		m.Branch = gitDefaultBranch
		fmt.Println(info.Render("→ Using default branch: main"))
		return
	}

	// Show branches and let user select - matching shell script format
	fmt.Println(info.Render("Branches found:"))
	for i, b := range branches {
		if b == gitDefaultBranch {
			fmt.Printf("  %s %d) %s %s\n", yellow.Render("●"), i+1, bold.Render(b), overlay.Render("(default)"))
		} else {
			fmt.Printf("  %s %d) %s\n", yellow.Render("●"), i+1, b)
		}
	}
	
	fmt.Printf("%s Which branch? [1-%d, Enter = %s]: ", info.Render("?"), len(branches), gitDefaultBranch)
	var choice string
	fmt.Scanln(&choice)
	
	if choice == "" {
		m.Branch = gitDefaultBranch
		fmt.Println(info.Render("→ Using default branch: main"))
		return
	}
	
	if idx, err := strconv.Atoi(choice); err == nil && idx >= 1 && idx <= len(branches) {
		m.Branch = branches[idx-1]
	} else {
		fmt.Printf(warning.Render("Invalid choice — falling back to '%s'.\n"), gitDefaultBranch)
		m.Branch = gitDefaultBranch
	}
}

func (m *NixOSManager) commitIfDirty() {
	status, _ := m.execCmd("git", "status", "--porcelain")
	if status == "" {
		fmt.Println(success.Render("Working tree clean — nothing to commit."))
		return
	}
	
	fmt.Println(warning.Render("Uncommitted local changes:"))
	// Show git status with color like shell script
	cmd := exec.Command("git", "-c", "color.status=always", "status", "--short")
	cmd.Dir = m.NIXOSDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
	
	if !confirm("Commit these changes now and continue with the build?") {
		fmt.Println(warning.Render("Continuing with UNCOMMITTED changes (build will use the current directory state)."))
		return
	}
	
	_, _ = m.execCmd("git", "add", "-A")
	fmt.Print("Commit message [lock: update]: ")
	reader := bufio.NewReader(os.Stdin)
	msg, _ := reader.ReadString('\n')
	if msg = strings.TrimSpace(msg); msg == "" {
		msg = "lock: update"
	}
	_, _ = m.execCmd("git", "commit", "-m", msg)
	fmt.Println(success.Render("Local commit created."))
}

func (m *NixOSManager) gitCheckoutBranch() {
	// Check if branch exists locally
	if _, err := m.execCmd("git", "show-ref", "--verify", "--quiet", "refs/heads/"+m.Branch); err == nil {
		_, _ = m.execCmd("git", "checkout", m.Branch)
		fmt.Printf(success.Render("Switched to branch %s\n"), bold.Render(m.Branch))
		return
	}
	
	// Check if branch exists on origin
	if _, err := m.execCmd("git", "ls-remote", "--exit-code", "--heads", "origin", m.Branch); err == nil {
		_, _ = m.execCmd("git", "checkout", "-b", m.Branch, "origin/"+m.Branch)
		fmt.Printf(success.Render("Switched to branch %s\n"), bold.Render(m.Branch))
		return
	}
	
	fmt.Printf(errorStyle.Render("Branch '%s' not found locally or on origin.\n"), m.Branch)
}

func (m *NixOSManager) gitSyncPull() {
	// Check if branch exists on origin before pulling
	if _, err := m.execCmd("git", "ls-remote", "--exit-code", "--heads", "origin", m.Branch); err != nil {
		fmt.Printf(warning.Render("Branch '%s' doesn't exist on origin yet — skipping pull (local-only branch).\n"), m.Branch)
		return
	}
	
	fmt.Printf(info.Render("Pulling changes from branch %s...\n"), bold.Render(m.Branch))
	_, _ = m.execCmd("git", "pull", "origin", m.Branch)
}

func (m *NixOSManager) pushIfAhead() {
	_, _ = m.execCmd("git", "fetch", "origin", m.Branch, "--quiet")
	ahead, _ := m.execCmd("git", "rev-list", "--count", "origin/"+m.Branch+"..HEAD")
	
	if ahead == "0" || ahead == "" {
		fmt.Println(success.Render("Nothing to push — already in sync with origin/" + m.Branch))
		return
	}
	
	fmt.Printf(info.Render("%s local commit(s) ahead of origin/%s\n"), ahead, m.Branch)
	if confirm("Push to " + m.Branch + "?") {
		_, _ = m.execCmd("git", "push", "origin", m.Branch)
		fmt.Println(success.Render("Push complete."))
	} else {
		fmt.Println(warning.Render("Push cancelled by user — changes remain local only."))
	}
}

// ==================== Check etc/nixos symlink ====================

func (m *NixOSManager) checkEtcSymlink() bool {
	// Check if /etc/nixos is a symlink pointing to NIXOS_DIR
	info, err := os.Lstat("/etc/nixos")
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return false
	}
	target, err := os.Readlink("/etc/nixos")
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	absDir, err := filepath.Abs(m.NIXOSDir)
	if err != nil {
		return false
	}
	return absTarget == absDir
}

// ==================== Actions ====================

func (m *NixOSManager) Setup() {
	clearScreen()
	fmt.Println(info.Render("=== Initial Setup ==="))
	fmt.Println(info.Render("Initial setup for a fresh machine"))
	fmt.Println()
	
	// 1) Ensure the config repo exists locally
	if _, err := os.Stat(m.NIXOSDir); err == nil {
		fmt.Printf(success.Render("Config repo already present at %s\n"), m.NIXOSDir)
	} else {
		fmt.Printf(warning.Render("Config repo not found at %s\n"), m.NIXOSDir)
		if confirm(fmt.Sprintf("Clone it now from %s (branch %s)?", gitRepoURL, gitDefaultBranch)) {
			_, _ = m.execCmd("git", "clone", "--branch", gitDefaultBranch, gitRepoURL, m.NIXOSDir)
			fmt.Printf(success.Render("Repo cloned to %s\n"), m.NIXOSDir)
		} else {
			fmt.Println(errorStyle.Render("Cannot continue setup without the config repo. Aborting."))
			return
		}
	}
	
	// 2) Ensure /etc/nixos is a symlink to the repo
	if m.checkEtcSymlink() {
		fmt.Printf(success.Render("/etc/nixos is already correctly symlinked to %s\n"), m.NIXOSDir)
	} else {
		if _, err := os.Lstat("/etc/nixos"); err == nil {
			fmt.Println(warning.Render("/etc/nixos already exists and is not the expected symlink."))
			if confirm(fmt.Sprintf("Back it up to /etc/nixos.bak and replace it with a symlink to %s?", m.NIXOSDir)) {
				_ = m.sudoCmd("mv", "/etc/nixos", "/etc/nixos.bak")
				fmt.Println(success.Render("Backed up existing /etc/nixos to /etc/nixos.bak"))
			} else {
				fmt.Println(warning.Render("Skipping symlink setup — legacy (non-flake) builds may not work correctly."))
				return
			}
		}
		_ = m.sudoCmd("ln", "-s", m.NIXOSDir, "/etc/nixos")
		fmt.Printf(success.Render("Created symlink: /etc/nixos -> %s\n"), m.NIXOSDir)
	}
	
	// 3) Detect / confirm this machine's flake attr
	detected := m.detectFlakeAttr()
	if detected != "" {
		var label string
		for _, entry := range m.flakeAttrs {
			if entry.Key == detected {
				label = entry.Label
				break
			}
		}
		fmt.Printf(success.Render("This machine's hostname matches flake host: %s (%s)\n"), 
			bold.Render(detected), label)
	} else {
		hostname, _ := os.Hostname()
		fmt.Printf(warning.Render("This machine's hostname (%s) does not match any known flake host.\n"), hostname)
		fmt.Printf(warning.Render("Check HOST_ATTR_TO_MACHINE in this script, or set the hostname to match one of: "))
		var keys []string
		for _, e := range m.flakeAttrs {
			keys = append(keys, e.Key)
		}
		fmt.Printf("%s\n", strings.Join(keys, ", "))
	}
	
	fmt.Println()
	fmt.Println(success.Render("Setup complete. You can now run: nixos-manager flake"))
}

func (m *NixOSManager) Legacy() {
	clearScreen()
	fmt.Println(info.Render("=== Legacy Build ==="))
	fmt.Println(info.Render("Building WITHOUT flake (classic channels)..."))
	
	if m.checkEtcSymlink() {
		if err := m.sudoCmd("nixos-rebuild", "switch"); err != nil {
			fmt.Println(errorStyle.Render("✗ Failed:"), err.Error())
			return
		}
	} else {
		fmt.Printf(warning.Render("/etc/nixos is not a symlink to %s — using explicit -I nixos-config.\n"), m.NIXOSDir)
		if err := m.sudoCmd("nixos-rebuild", "switch", "-I", "nixos-config="+filepath.Join(m.NIXOSDir, "configuration.nix")); err != nil {
			fmt.Println(errorStyle.Render("✗ Failed:"), err.Error())
			return
		}
	}
	fmt.Println(success.Render("✓ Legacy rebuild complete"))
}

func (m *NixOSManager) Flake(hostArg string) {
	clearScreen()
	host := m.selectFlakeAttr(hostArg)
	if host == "" {
		return
	}
	m.Host = host

	var label string
	for _, entry := range m.flakeAttrs {
		if entry.Key == host {
			label = entry.Label
			break
		}
	}
	fmt.Printf(info.Render("=== Flake Build → %s ===\n"), host)
	
	// Step 1: Select branch
	fmt.Println(info.Render("[1/5] Selecting git branch"))
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	
	// Step 2: Commit if dirty
	fmt.Println(info.Render("[2/5] Checking for local changes"))
	m.commitIfDirty()
	
	// Step 3: Checkout and pull
	fmt.Printf(info.Render("[3/5] Switching to %s and syncing\n"), m.Branch)
	m.gitCheckoutBranch()
	m.gitSyncPull()
	
	// Step 4: Rebuild
	fmt.Printf(info.Render("[4/5] Applying rebuild — %s (%s)\n"), label, host)
	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Rebuild failed"))
		return
	}
	fmt.Printf(success.Render("Rebuild complete on %s (%s).\n"), label, host)
	
	// Step 5: Push if ahead
	fmt.Println(info.Render("[5/5] Pushing pending changes"))
	m.pushIfAhead()
}

func (m *NixOSManager) Update(hostArg string) {
	clearScreen()
	host := m.selectFlakeAttr(hostArg)
	if host == "" {
		return
	}
	m.Host = host

	var label string
	for _, entry := range m.flakeAttrs {
		if entry.Key == host {
			label = entry.Label
			break
		}
	}
	fmt.Printf(info.Render("=== System Update → %s ===\n"), host)
	
	// Step 1: Select branch
	fmt.Println(info.Render("[1/7] Selecting git branch"))
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	
	// Step 2: Commit if dirty
	fmt.Println(info.Render("[2/7] Checking for local changes"))
	m.commitIfDirty()
	
	// Step 3: Checkout and pull
	fmt.Printf(info.Render("[3/7] Switching to %s and syncing\n"), m.Branch)
	m.gitCheckoutBranch()
	m.gitSyncPull()
	
	// Step 4: Update flake.lock
	fmt.Println(info.Render("[4/7] Updating flake.lock (nix flake update)"))
	_ = m.sudoCmd("nix", "flake", "update")
	
	// Step 5: Commit updated flake.lock
	fmt.Println(info.Render("[5/7] Committing updated flake.lock (if changed)"))
	m.commitIfDirty()
	
	// Step 6: Rebuild
	fmt.Printf(info.Render("[6/7] Applying rebuild — %s (%s)\n"), label, host)
	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Update failed"))
		return
	}
	fmt.Printf(success.Render("System updated on %s (%s).\n"), label, host)
	
	// Step 7: Push if ahead
	fmt.Println(info.Render("[7/7] Pushing pending changes"))
	m.pushIfAhead()
}

func (m *NixOSManager) Clean(mode string) {
	clearScreen()
	fmt.Println(info.Render("=== Clean Cache ==="))
	fmt.Println(info.Render("Cleaning old generations and collecting Nix store garbage..."))
	
	if mode == "" {
		fmt.Println("  " + yellow.Render("1)") + " Quick      — remove generations older than 14 days")
		fmt.Println("  " + red.Render("2)") + " Aggressive — remove ALL old generations (nix-collect-garbage -d)")
		fmt.Print("Choose [1/2]: ")
		fmt.Scanln(&mode)
	}
	
	switch mode {
	case "1":
		_ = m.sudoCmd("nix-collect-garbage", "--delete-older-than", "14d")
	case "2":
		// If mode was passed as argument, auto-confirm (matching shell: [ -n "$mode_arg" ] || confirm)
		if mode != "" || confirm("This removes ALL old generations, including rollback. Confirm?") {
			_ = m.sudoCmd("nix-collect-garbage", "-d")
		} else {
			fmt.Println(warning.Render("Cancelled."))
			return
		}
	default:
		fmt.Println(errorStyle.Render("Invalid option."))
		return
	}
	
	fmt.Println(info.Render("Optimizing the store (hardlink deduplication)..."))
	_ = m.sudoCmd("nix-store", "--optimise")
	fmt.Println(success.Render("Store cleanup complete."))
	
	fmt.Println(info.Render("Syncing bootloader with the remaining generations..."))
	if confirm("Run 'nixos-rebuild boot' to update the boot menu now?") {
		_ = m.sudoCmd("nixos-rebuild", "boot")
		fmt.Println(success.Render("Bootloader updated — the boot menu now reflects only the generations that still exist."))
	} else {
		fmt.Println(warning.Render("Bootloader NOT updated — the boot menu may keep showing removed generations until you run 'sudo nixos-rebuild boot' manually."))
	}
	
	// Show disk usage like shell script
	fmt.Println(info.Render("Current disk usage:"))
	_ = m.execCmd("df", "-h", "/nix/store")
}

func (m *NixOSManager) Dry(hostArg string) {
	clearScreen()
	host := m.selectFlakeAttr(hostArg)
	if host == "" {
		return
	}
	
	var label string
	for _, entry := range m.flakeAttrs {
		if entry.Key == host {
			label = entry.Label
			break
		}
	}
	fmt.Printf(info.Render("=== Dry Build → %s ===\n"), host)
	
	fmt.Println(info.Render("[1/3] Selecting git branch"))
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	
	fmt.Printf(info.Render("[2/3] Switching to %s and syncing\n"), m.Branch)
	m.gitCheckoutBranch()
	m.gitSyncPull()
	
	fmt.Printf(info.Render("[3/3] Test build (not activated) — %s (%s)\n"), label, host)
	_ = m.sudoCmd("nixos-rebuild", "build", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host))
	fmt.Println(success.Render("Test build complete — nothing was activated. Result in ./result"))
}

func (m *NixOSManager) Rollback() {
	clearScreen()
	fmt.Println(info.Render("=== Rollback ==="))
	fmt.Println(info.Render("Available generations:"))
	_ = m.sudoCmd("nix-env", "--list-generations", "-p", "/nix/var/nix/profiles/system")
	if confirm("Roll back to the previous generation?") {
		_ = m.sudoCmd("nixos-rebuild", "switch", "--rollback")
		fmt.Println(success.Render("Rollback complete."))
	} else {
		fmt.Println(warning.Render("Cancelled."))
	}
}

func (m *NixOSManager) Check(hostArg string) {
	clearScreen()
	if hostArg != "" {
		host := m.selectFlakeAttr(hostArg)
		if host == "" {
			return
		}
		var label string
		for _, entry := range m.flakeAttrs {
			if entry.Key == host {
				label = entry.Label
				break
			}
		}
		fmt.Printf(info.Render("=== Flake Check for %s (%s) ===\n"), label, host)
	} else {
		fmt.Println(info.Render("=== Flake Check (all hosts) ==="))
	}
	
	if out, err := m.execCmd("nix", "flake", "check", "--print-build-logs"); err != nil {
		fmt.Println(errorStyle.Render("Flake check failed. See output above."))
		fmt.Println(out)
	} else {
		fmt.Println(success.Render("Flake check passed successfully."))
	}
}

func (m *NixOSManager) ListHosts() {
	clearScreen()
	fmt.Println(bold.Render(sky.Render("Hosts configured in the flake:")))
	for _, entry := range m.flakeAttrs {
		fmt.Printf("  %s %s  %s\n", 
			green.Render("●"), 
			bold.Render(entry.Label),
			overlay.Render(fmt.Sprintf("(attr: %s, hostname: %s)", entry.Key, entry.Host)))
	}
	
	detected := m.detectFlakeAttr()
	fmt.Println()
	if detected != "" {
		var label string
		for _, entry := range m.flakeAttrs {
			if entry.Key == detected {
				label = entry.Label
				break
			}
		}
		fmt.Printf("%s This machine matches: %s (%s)\n", 
			success.Render("✓"), bold.Render(detected), label)
	} else {
		hostname, _ := os.Hostname()
		fmt.Printf("%s This machine (%s) does not match any known host.\n", 
			warning.Render("⚠"), hostname)
	}
}

func (m *NixOSManager) ListBranches() {
	clearScreen()
	fmt.Println(info.Render("Fetching branches..."))
	_, _ = m.execCmd("git", "fetch", "--all", "--prune", "--quiet")
	
	branches := m.listGitBranches()
	current, _ := m.execCmd("git", "rev-parse", "--abbrev-ref", "HEAD")
	
	fmt.Println(bold.Render(sky.Render("Branches (local + remote, deduplicated):")))
	for _, b := range branches {
		if b == current {
			fmt.Printf("  %s %s %s\n", green.Render("●"), bold.Render(b), overlay.Render("(current)"))
		} else {
			// Check if branch exists locally
			_, localErr := m.execCmd("git", "show-ref", "--verify", "--quiet", "refs/heads/"+b)
			// Check if branch exists on origin
			_, remoteErr := m.execCmd("git", "ls-remote", "--exit-code", "--heads", "origin", b)
			
			if localErr == nil && remoteErr != nil {
				fmt.Printf("  %s %s %s\n", yellow.Render("○"), b, overlay.Render("(local only — no match on origin)"))
			} else {
				fmt.Printf("  %s %s\n", overlay.Render("○"), b)
			}
		}
	}
}

func (m *NixOSManager) Prune() {
	clearScreen()
	fmt.Println(info.Render("Pruning stale branches..."))
	fmt.Println(info.Render("Fetching from origin (with --prune) to get an up-to-date view..."))
	_, _ = m.execCmd("git", "fetch", "--all", "--prune", "--quiet")
	
	current, _ := m.execCmd("git", "rev-parse", "--abbrev-ref", "HEAD")
	
	// Find stale local branches
	out, _ := m.execCmd("git", "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	branches := strings.Fields(out)
	
	var stale []string
	for _, b := range branches {
		if b == gitDefaultBranch || b == current {
			continue
		}
		if _, err := m.execCmd("git", "ls-remote", "--exit-code", "--heads", "origin", b); err != nil {
			stale = append(stale, b)
		}
	}
	
	if len(stale) == 0 {
		fmt.Println(success.Render("No stale local branches found — every local branch (besides '" + gitDefaultBranch + "' and the current one) still has a match on origin."))
		return
	}
	
	fmt.Println(yellow.Render("Local branches with no matching branch on origin:"))
	for i, b := range stale {
		fmt.Printf("  %s %d) %s\n", yellow.Render("●"), i+1, b)
	}
	
	if confirm(fmt.Sprintf("Delete these %d stale local branch(es)?", len(stale))) {
		for _, b := range stale {
			if err := m.execCmd("git", "branch", "-d", b); err == nil {
				fmt.Printf("%s Deleted local branch: %s\n", success.Render("✓"), b)
			} else {
				fmt.Printf("%s '%s' is not fully merged into the current branch.\n", warning.Render("⚠"), b)
				if confirm("Force delete '" + b + "' anyway (git branch -D)?") {
					_ = m.execCmd("git", "branch", "-D", b)
					fmt.Printf("%s Force-deleted local branch: %s\n", success.Render("✓"), b)
				} else {
					fmt.Printf("%s Skipped: %s\n", warning.Render("⚠"), b)
				}
			}
		}
	} else {
		fmt.Println(warning.Render("Cancelled — no branches deleted."))
	}
}

// ==================== TUI ====================

type menuItem struct{ title, desc string }

func (i menuItem) Title() string       { return i.title }
func (i menuItem) Description() string { return i.desc }
func (i menuItem) FilterValue() string { return i.title }

type mainMenuModel struct {
	list           list.Model
	manager        *NixOSManager
	quitting       bool
	selectedChoice string
}

func newMainMenu(m *NixOSManager) mainMenuModel {
	items := []list.Item{
		menuItem{title: "0) Initial setup", desc: "Fresh machine setup"},
		menuItem{title: "1) Build without flake", desc: "Classic channels"},
		menuItem{title: "2) Build with flake", desc: "Modern flake rebuild"},
		menuItem{title: "3) Clean cache", desc: "Garbage collection"},
		menuItem{title: "4) Update system", desc: "flake update + rebuild"},
		menuItem{title: "5) Test build (dry)", desc: "Build without activating"},
		menuItem{title: "6) Rollback", desc: "Previous generation"},
		menuItem{title: "7) Check flake", desc: "Validate configuration"},
		menuItem{title: "8) List hosts", desc: "Configured machines"},
		menuItem{title: "9) List branches", desc: "Git branches"},
		menuItem{title: "a) Prune branches", desc: "Remove stale local branches"},
	}

	l := list.New(items, list.NewDefaultDelegate(), 80, 20)
	l.Title = " NixOS Manager "
	l.Styles.Title = titleStyle
	l.SetShowStatusBar(false)

	return mainMenuModel{list: l, manager: m}
}

func (m mainMenuModel) Init() tea.Cmd { return nil }

func (m mainMenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if item, ok := m.list.SelectedItem().(menuItem); ok {
				m.selectedChoice = strings.Split(item.title, ")")[0]
				m.quitting = true
				return m, tea.Quit
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m mainMenuModel) View() string {
	if m.quitting {
		return "Goodbye!\n"
	}
	return m.list.View()
}

func runAction(m *NixOSManager, choice string) {
	switch choice {
	case "0":
		m.Setup()
	case "1":
		m.Legacy()
	case "2":
		m.Flake("")
	case "3":
		m.Clean("")
	case "4":
		m.Update("")
	case "5":
		m.Dry("")
	case "6":
		m.Rollback()
	case "7":
		m.Check("")
	case "8":
		m.ListHosts()
	case "9":
		m.ListBranches()
	case "a", "A":
		m.Prune()
	default:
		fmt.Println(warning.Render("Option in development..."))
	}
}

// ==================== MAIN ====================

func main() {
	m := NewNixOSManager()

	if len(os.Args) <= 1 {
		p := tea.NewProgram(newMainMenu(m), tea.WithAltScreen(), tea.WithMouseCellMotion())
		finalModel, err := p.Run()
		if err != nil {
			fmt.Printf("Erro no TUI: %v\n", err)
			os.Exit(1)
		}
		if menu, ok := finalModel.(mainMenuModel); ok && menu.selectedChoice != "" {
			runAction(m, menu.selectedChoice)
		}
		return
	}

	// CLI
	var cli CLI
	ctx := kong.Parse(&cli, kong.Name("nixos-manager"), kong.Description("NixOS Manager"))

	switch ctx.Command() {
	case "flake", "flake <host>":
		m.Flake(cli.Flake.Host)
	case "update", "update <host>":
		m.Update(cli.Update.Host)
	case "dry", "dry <host>":
		m.Dry(cli.Dry.Host)
	case "check", "check <host>":
		m.Check(cli.Check.Host)
	case "legacy":
		m.Legacy()
	case "clean", "clean <mode>":
		m.Clean(cli.Clean.Mode)
	case "rollback":
		m.Rollback()
	case "hosts":
		m.ListHosts()
	case "branches":
		m.ListBranches()
	case "prune":
		m.Prune()
	case "setup":
		m.Setup()
	default:
		fmt.Println("Run without arguments to open the menu.")
	}
}

type CLI struct {
	Flake    FlakeCmd    `cmd:""`
	Update   UpdateCmd   `cmd:""`
	Dry      DryCmd      `cmd:""`
	Check    CheckCmd    `cmd:""`
	Legacy   LegacyCmd   `cmd:""`
	Clean    CleanCmd    `cmd:""`
	Rollback RollbackCmd `cmd:""`
	Hosts    HostsCmd    `cmd:""`
	Branches BranchesCmd `cmd:""`
	Prune    PruneCmd    `cmd:""`
	Setup    SetupCmd    `cmd:""`
}

type FlakeCmd struct {
	Host string `arg:"" optional:""`
}

type UpdateCmd struct {
	Host string `arg:"" optional:""`
}

type DryCmd struct {
	Host string `arg:"" optional:""`
}

type CheckCmd struct {
	Host string `arg:"" optional:""`
}

type LegacyCmd struct{}

type CleanCmd struct {
	Mode string `arg:"" optional:""`
}

type RollbackCmd struct{}

type HostsCmd struct{}

type BranchesCmd struct{}

type PruneCmd struct{}

type SetupCmd struct{}
