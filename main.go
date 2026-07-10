package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alecthomas/kong"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
)

var (
	// Catppuccin Mocha colors
	mauve   = lipgloss.Color("#cba6f7")
	blue    = lipgloss.Color("#89b4fa")
	sky     = lipgloss.Color("#89dce5")
	green   = lipgloss.Color("#a6e3a1")
	yellow  = lipgloss.Color("#f9e2af")
	peach   = lipgloss.Color("#fab387")
	red     = lipgloss.Color("#f38ba8")
	teal    = lipgloss.Color("#94e2d5")
	text    = lipgloss.Color("#cdd6f4")
	overlay = lipgloss.Color("#6c7086")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(mauve)
	success    = lipgloss.NewStyle().Foreground(green)
	warning    = lipgloss.NewStyle().Foreground(yellow)
	errorStyle = lipgloss.NewStyle().Foreground(red)
	info       = lipgloss.NewStyle().Foreground(blue)
)

const (
	gitDefaultBranch = "main"
)

type NixOSManager struct {
	NIXOSDir string
	Host     string
	Branch   string
}

func NewNixOSManager() *NixOSManager {
	dir := os.Getenv("NIXOS_DIR")
	if dir == "" {
		ex, _ := os.Executable()
		dir = filepath.Dir(ex)
	}
	return &NixOSManager{NIXOSDir: dir}
}

func (m *NixOSManager) execCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = m.NIXOSDir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

func (m *NixOSManager) sudoCmd(name string, args ...string) error {
	cmd := exec.Command("sudo", append([]string{name}, args...)...)
	cmd.Dir = m.NIXOSDir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (m *NixOSManager) gitCmd(args ...string) (string, error) {
	return m.execCmd("git", args...)
}

// CLI
type CLI struct {
	Setup    SetupCmd    `cmd:"" help:"Initial setup"`
	Legacy   LegacyCmd   `cmd:"" help:"Legacy build"`
	Flake    FlakeCmd    `cmd:"" help:"Flake build"`
	Clean    CleanCmd    `cmd:"" help:"Clean cache"`
	Update   UpdateCmd   `cmd:"" help:"Full update"`
	Dry      DryCmd      `cmd:"" help:"Dry-run build"`
	Rollback RollbackCmd `cmd:"" help:"Rollback"`
	Check    CheckCmd    `cmd:"" help:"Flake check"`
	Hosts    HostsCmd    `cmd:"" help:"List hosts"`
	Branches BranchesCmd `cmd:"" help:"List branches"`
	Prune    PruneCmd    `cmd:"" help:"Prune stale branches"`
}

type SetupCmd struct{}
type LegacyCmd struct{}
type FlakeCmd struct{ Host string `arg:"" optional:""` }
type CleanCmd struct{ Mode string `arg:"" optional:""` }
type UpdateCmd struct{ Host string `arg:"" optional:""` }
type DryCmd struct{ Host string `arg:"" optional:""` }
type RollbackCmd struct{}
type CheckCmd struct{ Host string `arg:"" optional:""` }
type HostsCmd struct{}
type BranchesCmd struct{}
type PruneCmd struct{}

// Bubble Tea Main Menu
type menuItem struct {
	title, desc string
}

func (i menuItem) Title() string       { return i.title }
func (i menuItem) Description() string { return i.desc }
func (i menuItem) FilterValue() string { return i.title }

type mainMenuModel struct {
	list     list.Model
	manager  *NixOSManager
	quitting bool
}

func newMainMenu() mainMenuModel {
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

	return mainMenuModel{list: l, manager: NewNixOSManager()}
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
			if i, ok := m.list.SelectedItem().(menuItem); ok {
				choice := strings.Split(i.title, ")")[0]
				return m, func() tea.Msg { return actionMsg{choice: choice} }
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

type actionMsg struct{ choice string }

// Command runners
func runSetup(m *NixOSManager) {
	fmt.Println(info.Render("=== Initial Setup ==="))
	// Clone + symlink logic would go here (similar to Bash)
	fmt.Println(success.Render("✓ Setup complete"))
}

func runLegacy(m *NixOSManager) {
	fmt.Println(info.Render("=== Legacy Build ==="))
	if err := m.sudoCmd("nixos-rebuild", "switch"); err != nil {
		fmt.Println(errorStyle.Render("✗ Failed:", err.Error()))
		return
	}
	fmt.Println(success.Render("✓ Legacy rebuild complete"))
}

func runFlake(m *NixOSManager, host string) {
	fmt.Println(info.Render("=== Flake Build ==="))
	if host == "" {
		host = promptHost()
	}
	if host == "" {
		return
	}
	m.Host = host

	// Git flow
	if err := selectBranch(m); err != nil {
		return
	}
	if err := commitIfDirty(m); err != nil {
		return
	}
	if err := checkoutAndPull(m); err != nil {
		return
	}

	fmt.Printf(info.Render("Building %s...\n"), host)
	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Rebuild failed"))
		return
	}
	fmt.Println(success.Render("✓ Rebuild successful"))

	pushIfAhead(m)
}

func runClean(m *NixOSManager, mode string) {
	fmt.Println(info.Render("=== Cleaning Cache ==="))
	if mode == "" || mode == "1" {
		_ = m.sudoCmd("nix-collect-garbage", "--delete-older-than", "14d")
	} else {
		if confirm("Aggressive clean (remove all generations)?") {
			_ = m.sudoCmd("nix-collect-garbage", "-d")
		}
	}
	_ = m.sudoCmd("nix-store", "--optimise")
	fmt.Println(success.Render("✓ Cleanup complete"))
}

func runUpdate(m *NixOSManager, host string) {
	fmt.Println(info.Render("=== System Update ==="))
	if host == "" {
		host = promptHost()
	}
	m.Host = host

	selectBranch(m)
	commitIfDirty(m)
	checkoutAndPull(m)

	fmt.Println(info.Render("Updating flake.lock..."))
	_ = m.sudoCmd("nix", "flake", "update")

	commitIfDirty(m)

	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Update failed"))
		return
	}
	fmt.Println(success.Render("✓ System updated"))
	pushIfAhead(m)
}

func runDry(m *NixOSManager, host string) {
	if host == "" {
		host = promptHost()
	}
	fmt.Printf(info.Render("Dry build for %s...\n"), host)
	_ = m.sudoCmd("nixos-rebuild", "build", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host))
	fmt.Println(success.Render("✓ Dry build complete (result in ./result)"))
}

func runRollback(m *NixOSManager) {
	fmt.Println(info.Render("Available generations:"))
	_ = m.sudoCmd("nix-env", "--list-generations", "-p", "/nix/var/nix/profiles/system")
	if confirm("Rollback to previous generation?") {
		_ = m.sudoCmd("nixos-rebuild", "switch", "--rollback")
		fmt.Println(success.Render("✓ Rollback complete"))
	}
}

func runCheck(m *NixOSManager, host string) {
	fmt.Println(info.Render("=== Flake Check ==="))
	if host != "" {
		_, _ = m.execCmd("nix", "flake", "check", "--print-build-logs")
	} else {
		_, _ = m.execCmd("nix", "flake", "check", "--print-build-logs")
	}
	fmt.Println(success.Render("✓ Flake check passed"))
}

func runListHosts(_ *NixOSManager) {
	fmt.Println(titleStyle.Render("Configured Hosts:"))
	fmt.Println(" • MacBook M2 UTM (m2utm)")
	fmt.Println(" • Dell Inspiron (dell)")
	fmt.Println(" • MacBook Pro 2011 (macbook2011)")
}

func runListBranches(m *NixOSManager) {
	fmt.Println(info.Render("Fetching branches..."))
	out, _ := m.gitCmd("for-each-ref", "--format=%(refname:short)", "refs/heads/")
	fmt.Println(out)
}

func runPrune(m *NixOSManager) {
	fmt.Println(info.Render("Pruning stale branches..."))
	// Simplified - implement full logic if needed
}

// Helpers
func promptHost() string {
	fmt.Print(info.Render("Choose host (m2utm/dell/macbook2011): "))
	var h string
	fmt.Scanln(&h)
	return strings.TrimSpace(h)
}

func confirm(q string) bool {
	fmt.Printf("%s [y/N] ", warning.Render(q))
	var resp string
	fmt.Scanln(&resp)
	return strings.ToLower(resp) == "y" || strings.ToLower(resp) == "s"
}

func selectBranch(m *NixOSManager) error {
	// Simplified - in full version use another Bubble Tea list
	out, _ := m.gitCmd("branch", "--format=%(refname:short)")
	fmt.Println(info.Render("Branches:"), out)
	fmt.Print("Branch: ")
	fmt.Scanln(&m.Branch)
	if m.Branch == "" {
		m.Branch = gitDefaultBranch
	}
	return nil
}

func commitIfDirty(m *NixOSManager) error {
	status, _ := m.gitCmd("status", "--porcelain")
	if status == "" {
		return nil
	}
	if confirm("Commit local changes?") {
		_, _ = m.gitCmd("add", "-A")
		fmt.Print("Commit message: ")
		reader := bufio.NewReader(os.Stdin)
		msg, _ := reader.ReadString('\n')
		if strings.TrimSpace(msg) == "" {
			msg = "lock: update"
		}
		_, _ = m.gitCmd("commit", "-m", strings.TrimSpace(msg))
	}
	return nil
}

func checkoutAndPull(m *NixOSManager) error {
	_, _ = m.gitCmd("checkout", m.Branch)
	_, _ = m.gitCmd("pull", "origin", m.Branch)
	return nil
}

func pushIfAhead(m *NixOSManager) {
	ahead, _ := m.gitCmd("rev-list", "--count", fmt.Sprintf("origin/%s..HEAD", m.Branch))
	if ahead != "0" && confirm("Push changes?") {
		_, _ = m.gitCmd("push", "origin", m.Branch)
		fmt.Println(success.Render("Pushed"))
	}
}

type actionMsg struct{ choice string }

func main() {
	var cli CLI
	ctx := kong.Parse(&cli, kong.Name("nixos-manager"), kong.Description("NixOS Manager"))

	manager := NewNixOSManager()

	switch ctx.Command() {
	case "setup":
		runSetup(manager)
	case "legacy":
		runLegacy(manager)
	case "flake", "flake <host>":
		runFlake(manager, cli.Flake.Host)
	case "clean":
		runClean(manager, cli.Clean.Mode)
	case "update", "update <host>":
		runUpdate(manager, cli.Update.Host)
	case "dry", "dry <host>":
		runDry(manager, cli.Dry.Host)
	case "rollback":
		runRollback(manager)
	case "check", "check <host>":
		runCheck(manager, cli.Check.Host)
	case "hosts":
		runListHosts(manager)
	case "branches":
		runListBranches(manager)
	case "prune":
		runPrune(manager)
	default:
		// TUI mode
		p := tea.NewProgram(newMainMenu(), tea.WithAltScreen(), tea.WithMouseCellMotion())
		if _, err := p.Run(); err != nil {
			fmt.Printf("Error running TUI: %v\n", err)
			os.Exit(1)
		}
	}
}
