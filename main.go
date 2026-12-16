package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ---------- list items ----------

type deviceItem struct{ d Device }

func (i deviceItem) Title() string {
	t := i.d.Description
	if i.d.IsDefault {
		t = "★ " + t
	}
	return t
}

func (i deviceItem) Description() string {
	cur := i.d.Current
	if cur == "" {
		cur = "unknown"
	}
	pin := "PipeWire default"
	if i.d.Pinned != nil {
		pin = "pinned " + i.d.Pinned.String()
	}
	return fmt.Sprintf("%-6s · %s · %s", i.d.Direction(), cur, pin)
}

func (i deviceItem) FilterValue() string { return i.d.Description }

type optionItem struct {
	opt    *Option // nil = reset to default
	active bool
}

func (i optionItem) Title() string {
	t := "Default (let PipeWire decide)"
	if i.opt != nil {
		t = i.opt.String()
	}
	if i.active {
		t += "  ✓"
	}
	return t
}

func (i optionItem) Description() string {
	if i.opt == nil {
		return "remove the pinned rate and format"
	}
	return "audio.format = " + i.opt.Format
}

func (i optionItem) FilterValue() string { return i.Title() }

// ---------- shared messages & commands ----------

type screen int

const (
	screenDevices screen = iota
	screenOptions
)

type keys struct {
	Select, Back, Graph, Refresh, Quit key.Binding
}

func (k keys) ShortHelp() []key.Binding {
	return []key.Binding{k.Select, k.Back, k.Graph, k.Refresh, k.Quit}
}
func (k keys) FullHelp() [][]key.Binding { return [][]key.Binding{k.ShortHelp()} }

var km = keys{
	Select:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select/apply")),
	Back:    key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back")),
	Graph:   key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "graph rate follows device")),
	Refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
	Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
}

type devicesMsg struct {
	devs    []Device
	graph   bool
	allowed string
	err     error
}

type appliedMsg struct {
	result string
	err    error
}

func loadDevicesCmd(b Backend) tea.Cmd {
	return func() tea.Msg {
		d, err := b.ListDevices()
		if err != nil {
			return devicesMsg{err: err}
		}
		return devicesMsg{
			devs:    d,
			graph:   b.GraphFollow(),
			allowed: b.AllowedRates(),
		}
	}
}

func graphCmd(b Backend, on bool) tea.Cmd {
	return func() tea.Msg {
		r, err := b.SetGraphFollow(on)
		return appliedMsg{r, err}
	}
}

func graphLabel(on bool) string {
	if on {
		return "graph rate follows device"
	}
	return "graph rate fixed (resampled)"
}

func applyCmd(b Backend, d Device, opt *Option) tea.Cmd {
	return func() tea.Msg {
		r, err := b.Apply(d, opt)
		return appliedMsg{r, err}
	}
}

// ---------- classic model ----------

type model struct {
	backend Backend
	screen  screen
	devices list.Model
	options list.Model
	current Device
	spinner spinner.Model
	help    help.Model
	busy    bool
	busyMsg string
	confirm bool // waiting for a second "g" to toggle the graph rate
	graph   bool // graph rate follows device (PipeWire drop-in present)
	status  string
	isErr   bool
	w, h    int
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	statusStyle = lipgloss.NewStyle().Padding(0, 2)
)

func newList(title string) list.Model {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = title
	l.Styles.Title = titleStyle
	l.SetShowHelp(false)
	l.SetFilteringEnabled(false)
	l.SetShowStatusBar(false)
	return l
}

func initialModel(b Backend) model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	return model{
		backend: b,
		devices: newList("Audio devices"),
		options: newList("Sample rate / bit depth"),
		spinner: sp,
		help:    help.New(),
	}
}

func (m model) Init() tea.Cmd { return tea.Batch(loadDevicesCmd(m.backend), m.spinner.Tick) }

func (m *model) resize() {
	h := m.h - 4 // status + help lines
	m.devices.SetSize(m.w, h)
	m.options.SetSize(m.w, h)
}

func (m *model) openOptions(d Device) tea.Cmd {
	m.current = d
	items := []list.Item{optionItem{opt: nil, active: d.Pinned == nil}}
	sel := 0
	for i := range d.Options {
		o := d.Options[i]
		active := d.Pinned != nil && *d.Pinned == o
		if active {
			sel = i + 1
		}
		items = append(items, optionItem{opt: &o, active: active})
	}
	m.options.Title = fmt.Sprintf("%s (%s)", d.Description, strings.ToLower(d.Direction()))
	cmd := m.options.SetItems(items)
	m.options.Select(sel)
	m.screen = screenOptions
	return cmd
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.resize()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case devicesMsg:
		if msg.err != nil {
			m.status, m.isErr = msg.err.Error(), true
			return m, nil
		}
		m.graph = msg.graph
		m.devices.Title = "Audio devices · " + graphLabel(m.graph)
		items := make([]list.Item, len(msg.devs))
		for i, d := range msg.devs {
			items[i] = deviceItem{d}
			if m.screen == screenOptions && d.NodeName == m.current.NodeName {
				m.current = d
			}
		}
		idx := m.devices.Index()
		cmd := m.devices.SetItems(items)
		m.devices.Select(idx)
		if m.screen == screenOptions {
			oi := m.options.Index()
			cmd = tea.Batch(cmd, m.openOptions(m.current))
			m.options.Select(oi)
		}
		return m, cmd

	case appliedMsg:
		m.busy = false
		if msg.err != nil {
			m.status, m.isErr = msg.err.Error(), true
		} else {
			m.status, m.isErr = "Applied: "+msg.result, false
		}
		return m, loadDevicesCmd(m.backend)

	case tea.KeyMsg:
		if key.Matches(msg, km.Quit) {
			return m, tea.Quit
		}
		if m.busy {
			return m, nil
		}
		if m.confirm {
			m.confirm = false
			if key.Matches(msg, km.Graph) {
				m.busy = true
				m.busyMsg = "Restarting PipeWire and verifying…"
				m.status, m.isErr = "", false
				return m, graphCmd(m.backend, !m.graph)
			}
			return m, nil
		}
		switch {
		case key.Matches(msg, km.Graph) && m.screen == screenDevices:
			m.confirm = true
			m.status = ""
			return m, nil
		case key.Matches(msg, km.Refresh):
			m.status = ""
			return m, loadDevicesCmd(m.backend)
		case key.Matches(msg, km.Back) && m.screen == screenOptions:
			m.screen = screenDevices
			return m, nil
		case key.Matches(msg, km.Select):
			if m.screen == screenDevices {
				if it, ok := m.devices.SelectedItem().(deviceItem); ok {
					m.status = ""
					return m, m.openOptions(it.d)
				}
				return m, nil
			}
			if it, ok := m.options.SelectedItem().(optionItem); ok {
				m.busy = true
				m.busyMsg = "Restarting WirePlumber and verifying…"
				if m.graph {
					m.busyMsg = "Restarting PipeWire and verifying…"
				}
				m.status, m.isErr = "", false
				return m, applyCmd(m.backend, m.current, it.opt)
			}
			return m, nil
		}
	}

	var cmd tea.Cmd
	if m.screen == screenDevices {
		m.devices, cmd = m.devices.Update(msg)
	} else {
		m.options, cmd = m.options.Update(msg)
	}
	return m, cmd
}

func (m model) View() string {
	var b strings.Builder
	if m.screen == screenDevices {
		b.WriteString(m.devices.View())
	} else {
		b.WriteString(m.options.View())
	}
	b.WriteString("\n")
	switch {
	case m.busy:
		b.WriteString(statusStyle.Render(m.spinner.View() + " " + m.busyMsg))
	case m.confirm:
		b.WriteString(statusStyle.Render(warnStyle.Render(fmt.Sprintf(
			"g again: %s. Restarts PipeWire, audio drops briefly. Other key cancels.",
			graphLabel(!m.graph)))))
	case m.status != "" && m.isErr:
		b.WriteString(statusStyle.Render(errStyle.Render("✗ " + m.status)))
	case m.status != "":
		b.WriteString(statusStyle.Render(okStyle.Render("✓ " + m.status)))
	case m.screen == screenOptions:
		w := "Applying restarts WirePlumber: all audio drops out for a second."
		if m.graph {
			w = "Applying restarts PipeWire (graph rate follows device): all audio drops out briefly."
		}
		b.WriteString(statusStyle.Render(warnStyle.Render(w)))
	}
	b.WriteString("\n" + statusStyle.Render(m.help.View(km)))
	return b.String()
}

// ---------- entry ----------

// version is set at build time by the release workflow (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	var demo, listMode, hackerman, noBoot bool
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--version":
			fmt.Println("pwfmt-tui", version)
			return
		case "--demo":
			demo = true
		case "--list":
			listMode = true
		case "--i-am-hackerman":
			hackerman = true
		case "--no-boot":
			noBoot = true
		}
	}

	var backend Backend = liveBackend{}
	if demo {
		backend = newDemoBackend()
	}

	if listMode {
		devs, err := backend.ListDevices()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Graph: %s (allowed-rates %s)\n\n", graphLabel(backend.GraphFollow()), backend.AllowedRates())
		for _, d := range devs {
			fmt.Printf("%s\n  %s\n", deviceItem{d}.Title(), deviceItem{d}.Description())
			for _, o := range d.Options {
				fmt.Printf("    - %s (%s)\n", o, o.Format)
			}
		}
		return
	}

	var root tea.Model = initialModel(backend)
	if hackerman {
		root = initialHackermanModel(backend, noBoot)
	}
	if _, err := tea.NewProgram(root, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
