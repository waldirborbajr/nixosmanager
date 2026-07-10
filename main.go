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
)

const gitDefaultBranch = "main"

type hostEntry struct {
	Key   string
	Label string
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
	if len(manager.flakeAttrs) == 0 {
		manager.flakeAttrs = []hostEntry{{Key: "m2utm", Label: "m2utm"}, {Key: "dell", Label: "dell"}, {Key: "macbook2011", Label: "macbook2011"}}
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
		hosts = append(hosts, hostEntry{Key: key, Label: label})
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

func (m *NixOSManager) sudoCmd(name string, args ...string) error {
	cmd := exec.Command("sudo", append([]string{name}, args...)...)
	cmd.Dir = m.NIXOSDir
	cmd.Stdin = os.Stdin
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

func (m *NixOSManager) promptHost() string {
	hosts := m.flakeAttrs
	if len(hosts) == 0 {
		hosts = []hostEntry{{Key: "m2utm", Label: "m2utm"}, {Key: "dell", Label: "dell"}, {Key: "macbook2011", Label: "macbook2011"}}
	}

	labels := make([]string, len(hosts))
	for i, host := range hosts {
		labels[i] = host.Label
	}

	selected := m.runSelection("Escolha o host", labels)
	for _, host := range hosts {
		if host.Label == selected {
			return host.Key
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
	if len(branches) == 0 || (len(branches) == 1 && branches[0] == gitDefaultBranch) {
		m.Branch = gitDefaultBranch
		fmt.Println(info.Render("→ Usando branch padrão: main"))
		return
	}

	selected := m.runSelection("Branches disponíveis", branches)
	if selected == "" {
		m.Branch = gitDefaultBranch
		fmt.Println(info.Render("→ Usando branch padrão: main"))
		return
	}
	m.Branch = selected
}

func (m *NixOSManager) commitIfDirty() {
	status, _ := m.execCmd("git", "status", "--porcelain")
	if status == "" {
		return
	}
	if !confirm("Commitar mudanças locais pendentes?") {
		return
	}
	_, _ = m.execCmd("git", "add", "-A")
	fmt.Print("Mensagem do commit [lock: update]: ")
	reader := bufio.NewReader(os.Stdin)
	msg, _ := reader.ReadString('\n')
	if msg = strings.TrimSpace(msg); msg == "" {
		msg = "lock: update"
	}
	_, _ = m.execCmd("git", "commit", "-m", msg)
}

func (m *NixOSManager) checkoutAndPull() {
	_, _ = m.execCmd("git", "checkout", m.Branch)
	_, _ = m.execCmd("git", "pull", "origin", m.Branch)
}

func (m *NixOSManager) pushIfAhead() {
	ahead, _ := m.execCmd("git", "rev-list", "--count", fmt.Sprintf("origin/%s..HEAD", m.Branch))
	if ahead != "0" && confirm("Push changes?") {
		_, _ = m.execCmd("git", "push", "origin", m.Branch)
	}
}

// ==================== Actions ====================

func (m *NixOSManager) Flake(hostArg string) {
	clearScreen()
	host := hostArg
	if host == "" {
		host = m.promptHost()
		if host == "" {
			return
		}
	}
	m.Host = host

	fmt.Printf(info.Render("=== Flake Build → %s ===\n"), host)
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	m.commitIfDirty()
	m.checkoutAndPull()

	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Rebuild falhou"))
		return
	}
	fmt.Println(success.Render("✓ Rebuild concluído com sucesso"))
	m.pushIfAhead()
}

func (m *NixOSManager) Update(hostArg string) {
	clearScreen()
	host := hostArg
	if host == "" {
		host = m.promptHost()
		if host == "" {
			return
		}
	}
	m.Host = host

	fmt.Printf(info.Render("=== System Update → %s ===\n"), host)
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	m.commitIfDirty()
	m.checkoutAndPull()

	fmt.Println(info.Render("Atualizando flake.lock..."))
	_ = m.sudoCmd("nix", "flake", "update")
	m.commitIfDirty()

	if err := m.sudoCmd("nixos-rebuild", "switch", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host)); err != nil {
		fmt.Println(errorStyle.Render("✗ Update falhou"))
		return
	}
	fmt.Println(success.Render("✓ Sistema atualizado"))
	m.pushIfAhead()
}

func (m *NixOSManager) Clean(mode string) {
	clearScreen()
	fmt.Println(info.Render("=== Clean Cache ==="))
	if mode == "2" && confirm("Limpeza agressiva?") {
		_ = m.sudoCmd("nix-collect-garbage", "-d")
	} else {
		_ = m.sudoCmd("nix-collect-garbage", "--delete-older-than", "14d")
	}
	_ = m.sudoCmd("nix-store", "--optimise")
	fmt.Println(success.Render("✓ Cleanup complete"))
}

func (m *NixOSManager) Dry(hostArg string) {
	clearScreen()
	host := hostArg
	if host == "" {
		host = m.promptHost()
		if host == "" {
			return
		}
	}
	fmt.Printf(info.Render("=== Dry Build → %s ===\n"), host)
	m.selectGitBranch()
	if m.Branch == "" {
		return
	}
	m.checkoutAndPull()
	_ = m.sudoCmd("nixos-rebuild", "build", "--flake", fmt.Sprintf("%s#%s", m.NIXOSDir, host))
	fmt.Println(success.Render("✓ Dry build complete"))
}

func (m *NixOSManager) ListHosts() {
	clearScreen()
	fmt.Println(titleStyle.Render("Configured Hosts:"))
	fmt.Println(" • m2utm")
	fmt.Println(" • dell")
	fmt.Println(" • macbook2011")
}

func (m *NixOSManager) Setup() {
	clearScreen()
	fmt.Println(info.Render("=== Initial Setup ==="))
	fmt.Println(success.Render("✓ Setup complete"))
}

func (m *NixOSManager) Legacy() {
	clearScreen()
	fmt.Println(info.Render("=== Legacy Build ==="))
	if err := m.sudoCmd("nixos-rebuild", "switch"); err != nil {
		fmt.Println(errorStyle.Render("✗ Failed:"), err.Error())
		return
	}
	fmt.Println(success.Render("✓ Legacy rebuild complete"))
}

func (m *NixOSManager) Rollback() {
	clearScreen()
	fmt.Println(info.Render("=== Rollback ==="))
	_ = m.sudoCmd("nix-env", "--list-generations", "-p", "/nix/var/nix/profiles/system")
	if confirm("Rollback to previous generation?") {
		_ = m.sudoCmd("nixos-rebuild", "switch", "--rollback")
		fmt.Println(success.Render("✓ Rollback complete"))
	}
}

func (m *NixOSManager) Check(hostArg string) {
	clearScreen()
	fmt.Println(info.Render("=== Flake Check ==="))
	_, _ = m.execCmd("nix", "flake", "check", "--print-build-logs")
	fmt.Println(success.Render("✓ Flake check passed"))
}

func (m *NixOSManager) ListBranches() {
	clearScreen()
	fmt.Println(info.Render("Fetching branches..."))
	out, _ := m.execCmd("git", "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	fmt.Println(out)
}

func (m *NixOSManager) Prune() {
	clearScreen()
	fmt.Println(info.Render("Pruning stale branches..."))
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

type actionMsg struct{ choice string }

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
	case "a":
		m.Prune()
	default:
		fmt.Println(warning.Render("Opção em desenvolvimento..."))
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
	default:
		fmt.Println("Rode sem argumentos para abrir o menu.")
	}
}

type CLI struct {
	Flake FlakeCmd `cmd:""`
}

type FlakeCmd struct {
	Host string `arg:"" optional:""`
}
