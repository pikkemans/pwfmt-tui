package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ---------- tactical list delegates ----------

type tacticalDeviceDelegate struct {
	st *Styles
}

func (d tacticalDeviceDelegate) Height() int                             { return 2 }
func (d tacticalDeviceDelegate) Spacing() int                            { return 1 }
func (d tacticalDeviceDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

func (d tacticalDeviceDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	di, ok := item.(deviceItem)
	if !ok {
		return
	}
	st := *d.st
	selected := index == m.Index()
	avail := m.Width()
	if avail < 24 {
		avail = 24
	}

	dirTag := "[RX]"
	if di.d.Output {
		dirTag = "[TX]"
	}
	star := ""
	if di.d.IsDefault {
		star = "★ "
	}

	prefixPlain := fmt.Sprintf("  %02d %s %s", index+1, dirTag, star)
	if selected {
		prefixPlain = fmt.Sprintf("▶ %02d %s %s", index+1, dirTag, star)
	}
	titleMax := avail - lipgloss.Width(prefixPlain) - 2
	title := truncateStr(di.d.Description, titleMax)

	cur := di.d.Current
	if cur == "" {
		cur = "IDLE / UNKNOWN"
	}
	pinText := "PIN:AUTO"
	if di.d.Pinned != nil {
		pinText = "PIN:" + di.d.Pinned.String()
	}
	subPlain := fmt.Sprintf("     %s  │  %s", cur, pinText)
	subPlain = truncateStr(subPlain, avail-2)

	if selected {
		l1 := st.PrimaryBold.Render("▶ ") +
			st.Secondary.Render(fmt.Sprintf("%02d ", index+1)) +
			st.PillActive.Render(dirTag) + " " +
			st.Warn.Render(star) +
			st.Bright.Render(title)
		var pinStyled string
		if di.d.Pinned != nil {
			pinStyled = st.Primary.Render(pinText)
		} else {
			pinStyled = st.Muted.Render(pinText)
		}
		l2 := "     " + st.Secondary.Render(truncateStr(cur, avail/2)) +
			st.Dim.Render("  │  ") + pinStyled
		row1 := st.SelectedRow.Width(avail).Render(l1)
		row2 := st.SelectedRow.Width(avail).Render(l2)
		fmt.Fprintf(w, "%s\n%s", row1, row2)
		return
	}

	l1 := st.Dim.Render(fmt.Sprintf("  %02d ", index+1)) +
		st.Muted.Render(dirTag) + " " +
		st.Warn.Render(star) +
		st.Primary.Render(title)
	l2 := st.Dim.Render(subPlain)
	fmt.Fprintf(w, "%s\n%s", l1, l2)
}

type tacticalOptionDelegate struct {
	st *Styles
}

func (d tacticalOptionDelegate) Height() int                             { return 2 }
func (d tacticalOptionDelegate) Spacing() int                            { return 0 }
func (d tacticalOptionDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

func (d tacticalOptionDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	oi, ok := item.(optionItem)
	if !ok {
		return
	}
	st := *d.st
	selected := index == m.Index()
	avail := m.Width()
	if avail < 24 {
		avail = 24
	}

	label := "AUTO // RELEASE HARDWARE PIN"
	meta := "let PipeWire negotiate rate & bit depth"
	if oi.opt != nil {
		label = oi.opt.String()
		meta = fmt.Sprintf("FMT:%-8s │ NYQ:%-8s │ BW:%s",
			oi.opt.Format, nyquistKHz(oi.opt.Rate), calcBandwidthMbps(oi.opt.Rate, oi.opt.Bits(), 2))
	}

	badge := ""
	if oi.active {
		badge = " [LOCKED]"
	}
	label = truncateStr(label, avail-lipgloss.Width(badge)-6)
	meta = truncateStr(meta, avail-6)

	if selected {
		l1 := st.PrimaryBold.Render("▶ ") + st.Bright.Render(label)
		if oi.active {
			l1 += " " + st.PillActive.Render("LOCKED")
		}
		l2 := "  " + st.Secondary.Render(meta)
		fmt.Fprintf(w, "%s\n%s",
			st.SelectedRow.Width(avail).Render(l1),
			st.SelectedRow.Width(avail).Render(l2))
		return
	}

	l1 := st.Dim.Render("  ") + st.Primary.Render(label)
	if oi.active {
		l1 += " " + st.Pill.Render("LOCKED")
	}
	l2 := st.Dim.Render("  " + meta)
	fmt.Fprintf(w, "%s\n%s", l1, l2)
}

// ---------- hackerman model ----------

var gradeKey = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "color grade"))

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(65*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

type hackermanModel struct {
	backend     Backend
	screen      screen
	devices     list.Model
	options     list.Model
	current     Device
	busy        bool
	busyMsg     string
	busyStart   int
	confirm     bool
	graph       bool
	allowedRate string
	status      string
	isErr       bool
	w, h        int

	// VFX state
	booting     bool
	frame       int
	revealFrame int
	paletteIdx  int
	styles      *Styles
}

func newTacticalList(delegate list.ItemDelegate) list.Model {
	l := list.New(nil, delegate, 0, 0)
	l.SetShowTitle(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(true)
	l.Styles.PaginationStyle = lipgloss.NewStyle().PaddingLeft(1)
	return l
}

func initialHackermanModel(b Backend, skipBoot bool) hackermanModel {
	st := makeStyles(palettes[0])
	return hackermanModel{
		backend:     b,
		devices:     newTacticalList(tacticalDeviceDelegate{st: &st}),
		options:     newTacticalList(tacticalOptionDelegate{st: &st}),
		booting:     !skipBoot,
		paletteIdx:  0,
		styles:      &st,
		allowedRate: "scanning...",
	}
}

func (m hackermanModel) Init() tea.Cmd {
	return tea.Batch(loadDevicesCmd(m.backend), tickCmd())
}

func (m *hackermanModel) splitLayout() bool {
	return m.w >= 96 && m.h >= 20
}

func (m *hackermanModel) listDimensions() (int, int) {
	if m.w <= 0 || m.h <= 0 {
		return 60, 14
	}
	listH := m.h - 11
	if listH < 5 {
		listH = 5
	}
	var listW int
	if m.splitLayout() {
		leftPaneW := (m.w * 56) / 100
		if leftPaneW < 46 {
			leftPaneW = 46
		}
		listW = leftPaneW - 4
	} else {
		listW = m.w - 4
	}
	if listW < 24 {
		listW = 24
	}
	return listW, listH
}

func (m *hackermanModel) resize() {
	lw, lh := m.listDimensions()
	m.devices.SetSize(lw, lh)
	m.options.SetSize(lw, lh)
}

func (m *hackermanModel) openOptions(d Device) tea.Cmd {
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
	cmd := m.options.SetItems(items)
	m.options.Select(sel)
	m.screen = screenOptions
	m.revealFrame = m.frame
	return cmd
}

func (m *hackermanModel) cyclePalette() {
	m.paletteIdx = (m.paletteIdx + 1) % len(palettes)
	*m.styles = makeStyles(palettes[m.paletteIdx])
	m.revealFrame = m.frame
}

func (m hackermanModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.resize()
		return m, nil

	case tickMsg:
		m.frame++
		if m.booting && m.frame >= bootFrames {
			m.booting = false
			m.revealFrame = m.frame
		}
		return m, tickCmd()

	case devicesMsg:
		if msg.err != nil {
			m.status, m.isErr = msg.err.Error(), true
			m.revealFrame = m.frame
			return m, nil
		}
		m.graph = msg.graph
		m.allowedRate = msg.allowed
		items := make([]list.Item, len(msg.devs))
		for i, d := range msg.devs {
			items[i] = deviceItem{d}
			if m.screen == screenOptions && d.NodeName == m.current.NodeName {
				m.current = d
			}
		}
		idx := m.devices.Index()
		cmd := m.devices.SetItems(items)
		if idx >= 0 && idx < len(items) {
			m.devices.Select(idx)
		}
		if m.screen == screenOptions {
			oi := m.options.Index()
			cmd = tea.Batch(cmd, m.openOptions(m.current))
			m.options.Select(oi)
		}
		return m, cmd

	case appliedMsg:
		m.busy = false
		m.revealFrame = m.frame
		if msg.err != nil {
			m.status, m.isErr = msg.err.Error(), true
		} else {
			m.status, m.isErr = msg.result, false
		}
		return m, loadDevicesCmd(m.backend)

	case tea.KeyMsg:
		if key.Matches(msg, km.Quit) {
			return m, tea.Quit
		}
		if m.booting {
			m.booting = false
			m.revealFrame = m.frame
			return m, nil
		}
		if m.busy {
			return m, nil
		}
		if key.Matches(msg, gradeKey) && !m.confirm {
			m.cyclePalette()
			return m, nil
		}
		if m.confirm {
			m.confirm = false
			if key.Matches(msg, km.Graph) {
				m.busy = true
				m.busyStart = m.frame
				m.busyMsg = "CYCLING PIPEWIRE STACK & LOCKING MASTER CLOCK"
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
			m.revealFrame = m.frame
			return m, loadDevicesCmd(m.backend)
		case key.Matches(msg, km.Back) && m.screen == screenOptions:
			m.screen = screenDevices
			m.revealFrame = m.frame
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
				m.busyStart = m.frame
				m.busyMsg = "INJECTING WIREPLUMBER RULE & PROBING HARDWARE"
				if m.graph {
					m.busyMsg = "CYCLING PIPEWIRE + WIREPLUMBER & PROBING HARDWARE"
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

func (m hackermanModel) activeTelemetryTarget() (Device, int, int, bool) {
	var d Device
	if m.screen == screenOptions {
		d = m.current
		if oi, ok := m.options.SelectedItem().(optionItem); ok && oi.opt != nil {
			return d, oi.opt.Rate, oi.opt.Bits(), true
		}
	} else if di, ok := m.devices.SelectedItem().(deviceItem); ok {
		d = di.d
	}
	rate := parseRateFromSpec(d.Current)
	bits := parseBitsFromSpec(d.Current)
	if d.Pinned != nil {
		rate = d.Pinned.Rate
		bits = d.Pinned.Bits()
	}
	return d, rate, bits, d.NodeName != ""
}

func (m hackermanModel) revealProgress() float64 {
	return float64(m.frame-m.revealFrame) / 6.0
}

func (m hackermanModel) View() string {
	st := *m.styles
	if m.booting {
		return renderBootScreen(m.w, m.h, m.frame, m.backend.IsDemo(), st)
	}

	w := m.w
	if w < 48 {
		w = 80
	}

	d, rate, bits, hasTarget := m.activeTelemetryTarget()

	header := m.renderHeader(w, rate, st)
	var body string
	if m.splitLayout() {
		body = m.renderSplitBody(w, d, rate, bits, hasTarget, st)
	} else {
		body = m.renderCompactBody(w, st)
	}
	statusBar := m.renderStatusBar(w, st)
	footer := m.renderFooter(w, st)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, statusBar, footer)
}

func (m hackermanModel) renderHeader(w, rate int, st Styles) string {
	modeTag := st.PillActive.Render("LIVE")
	if m.backend.IsDemo() {
		modeTag = st.PillWarn.Render("SIM")
	}

	title := st.PrimaryBold.Render("◢ PWFMT") + st.Dim.Render("//") + st.Secondary.Render("AUDIO_BUS")
	gradeTag := st.Pill.Render(st.P.Name)

	var clkBadge string
	if m.graph {
		clkBadge = st.Pill.Render("CLK:FOLLOW")
	} else {
		clkBadge = st.Dim.Render("[CLK:FIXED]")
	}

	pulse := "●"
	if (m.frame/5)%2 == 0 {
		pulse = "◉"
	}
	var stateBadge string
	switch {
	case m.busy:
		stateBadge = st.Warn.Render(pulse + " LOCKING")
	case m.confirm:
		stateBadge = st.Warn.Render("▲ ARMED")
	case m.isErr:
		stateBadge = st.Alert.Render("✖ FAULT")
	default:
		stateBadge = st.Primary.Render(pulse + " SYNC")
	}

	left := title + " " + modeTag + " " + gradeTag
	right := clkBadge + " " + stateBadge

	gap := w - lipgloss.Width(left) - lipgloss.Width(right) - 4
	mid := ""
	if gap >= 16 {
		specW := gap - 6
		if specW > 22 {
			specW = 22
		}
		mid = "  " + renderMiniSpectrum(specW, m.frame, rate, m.busy, st) + "  "
	}

	innerGap := w - lipgloss.Width(left) - lipgloss.Width(mid) - lipgloss.Width(right) - 2
	if innerGap < 1 {
		innerGap = 1
	}
	topLine := " " + left + mid + strings.Repeat(" ", innerGap) + right + " "
	bar := st.HeaderBar.Width(w).Render(topLine)
	rule := st.Dim.Render(strings.Repeat("━", w))
	return bar + "\n" + rule
}

func (m hackermanModel) renderLeftPanel(panelW, contentH int, st Styles) string {
	innerW := panelW - 4
	if innerW < 20 {
		innerW = 20
	}

	var secTitle, badge string
	if m.screen == screenDevices {
		secTitle = scrambleText("SEC-01 // ALSA_NODE_MATRIX", m.revealProgress(), m.frame)
		badge = fmt.Sprintf("[%02d NODES]", len(m.devices.Items()))
	} else {
		name := truncateStr(strings.ToUpper(m.current.Description), innerW-28)
		secTitle = scrambleText("SEC-01 // PCM_OVERRIDE :: "+name, m.revealProgress(), m.frame)
		badge = fmt.Sprintf("[%02d MODES]", len(m.options.Items()))
	}

	gap := innerW - lipgloss.Width(secTitle) - lipgloss.Width(badge)
	if gap < 1 {
		gap = 1
	}
	hdr := st.PrimaryBold.Render(secTitle) + strings.Repeat(" ", gap) + st.Secondary.Render(badge)
	div := st.Dim.Render(strings.Repeat("─", innerW))

	var listView string
	if m.screen == screenDevices {
		listView = m.devices.View()
	} else {
		listView = m.options.View()
	}

	content := lipgloss.JoinVertical(lipgloss.Left, hdr, div, listView)
	return st.PanelBorder.
		Width(panelW - 2).
		Height(contentH + 2).
		Padding(0, 1).
		Render(content)
}

func (m hackermanModel) renderRightPanel(panelW, contentH int, d Device, rate, bits int, hasTarget bool, st Styles) string {
	innerW := panelW - 4
	if innerW < 24 {
		innerW = 24
	}

	var blocks []string

	dirBadge := "TX/OUT"
	if hasTarget && !d.Output {
		dirBadge = "RX/IN"
	}
	scopeHdrLeft := st.PrimaryBold.Render("SEC-02 // SIGNAL_SCOPE")
	scopeHdrRight := st.Secondary.Render(fmt.Sprintf("%.1fkHz · %db · %s", float64(rate)/1000.0, bits, dirBadge))
	sGap := innerW - lipgloss.Width(scopeHdrLeft) - lipgloss.Width(scopeHdrRight)
	if sGap < 1 {
		sGap = 1
	}
	blocks = append(blocks, scopeHdrLeft+strings.Repeat(" ", sGap)+scopeHdrRight)

	scopeH := 4
	if contentH >= 24 {
		scopeH = 5
	}
	blocks = append(blocks, renderOscilloscope(innerW, scopeH, m.frame, rate, bits, d.Output || !hasTarget, m.busy, st))

	blocks = append(blocks, st.Dim.Render(strings.Repeat("─", innerW)))
	specHdr := st.PrimaryBold.Render("SEC-03 // FFT_SPECTRUM") + "  " + st.Muted.Render("NYQUIST "+nyquistKHz(rate))
	blocks = append(blocks, specHdr)
	specH := 2
	if contentH >= 22 {
		specH = 3
	}
	blocks = append(blocks, renderSpectrum(innerW, specH, m.frame, rate, m.busy, st))

	blocks = append(blocks, st.Dim.Render(strings.Repeat("─", innerW)))
	blocks = append(blocks, st.PrimaryBold.Render("SEC-04 // NODE_TELEMETRY"))

	kv := func(k, v string, highlight bool) string {
		keyStr := st.Muted.Render(fmt.Sprintf("%-9s", k))
		valMax := innerW - 11
		val := truncateStr(v, valMax)
		if highlight {
			return keyStr + st.Dim.Render("│ ") + st.Secondary.Render(val)
		}
		return keyStr + st.Dim.Render("│ ") + st.Primary.Render(val)
	}

	if hasTarget {
		hwAddr := "VIRTUAL"
		if d.Card >= 0 && d.PCM >= 0 {
			hwAddr = fmt.Sprintf("hw:card%d,pcm%d (%s)", d.Card, d.PCM, dirBadge)
		}
		ch := parseChannelsFromSpec(d.Current)
		pinStr := "AUTO (PIPEWIRE)"
		if d.Pinned != nil {
			pinStr = "LOCKED " + d.Pinned.String()
		}
		specStr := d.Current
		if specStr == "" {
			specStr = "IDLE"
		}
		blocks = append(blocks,
			kv("HW_ADDR", hwAddr, true),
			kv("NODE_ID", d.NodeName, false),
			kv("SPEC", specStr, true),
			kv("BITRATE", fmt.Sprintf("%s (%dch · %d-bit)", calcBandwidthMbps(rate, bits, ch), ch, bits), false),
			kv("PIN", pinStr, d.Pinned != nil),
			kv("CLK_BUS", m.allowedRate, false),
		)
	} else {
		blocks = append(blocks, st.Dim.Render("AWAITING ALSA NODE TELEMETRY..."))
	}

	usedLines := 0
	for _, bl := range blocks {
		usedLines += strings.Count(bl, "\n") + 1
	}
	remLines := contentH - usedLines
	if remLines >= 4 {
		blocks = append(blocks, st.Dim.Render(strings.Repeat("─", innerW)))
		blocks = append(blocks, st.PrimaryBold.Render("SEC-05 // KERNEL_BUS"))
		hexLines := remLines - 2
		if hexLines > 4 {
			hexLines = 4
		}
		blocks = append(blocks, renderHexBus(hexLines, m.frame, d.NodeName, rate, bits, st))
	}

	content := strings.Join(blocks, "\n")
	return st.PanelBorder.
		Width(panelW - 2).
		Height(contentH + 2).
		Padding(0, 1).
		Render(content)
}

func (m hackermanModel) renderSplitBody(w int, d Device, rate, bits int, hasTarget bool, st Styles) string {
	_, listH := m.listDimensions()
	contentH := listH + 2
	leftW := (w * 56) / 100
	if leftW < 46 {
		leftW = 46
	}
	rightW := w - leftW
	left := m.renderLeftPanel(leftW, contentH, st)
	right := m.renderRightPanel(rightW, contentH, d, rate, bits, hasTarget, st)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m hackermanModel) renderCompactBody(w int, st Styles) string {
	_, listH := m.listDimensions()
	contentH := listH + 2
	return m.renderLeftPanel(w, contentH, st)
}

func (m hackermanModel) renderStatusBar(w int, st Styles) string {
	var line string
	switch {
	case m.busy:
		phases := []string{"WRITING CONF", "RESTARTING DAEMON", "PROBING /PROC/ASOUND", "VERIFYING CLOCK"}
		phase := phases[((m.frame-m.busyStart)/5)%len(phases)]
		bar := renderCyberBar(18, m.frame, st, true)
		maxMsg := w - 46
		if maxMsg < 12 {
			maxMsg = 12
		}
		line = st.WarnBanner.Render("EXEC") + " " + bar + " " +
			st.Warn.Render(phase) + st.Dim.Render(" // ") +
			st.Bright.Render(truncateStr(m.busyMsg, maxMsg))
	case m.confirm:
		target := strings.ToUpper(graphLabel(!m.graph))
		line = st.WarnBanner.Render("▲ ARMED") + " " +
			st.Warn.Render(fmt.Sprintf("PRESS [G] AGAIN: %s (RESTARTS PIPEWIRE · BRIEF AUDIO DROP) · ANY KEY ABORTS", target))
	case m.status != "" && m.isErr:
		line = st.AlertBanner.Render("✖ FAULT") + " " + st.Alert.Render(m.status)
	case m.status != "":
		decoded := scrambleText(m.status, m.revealProgress(), m.frame)
		line = st.OkBanner.Render("✔ VERIFIED") + " " + st.PrimaryBold.Render(decoded)
	case m.screen == screenOptions:
		msg := "APPLYING RESTARTS WIREPLUMBER — AUDIO DROPS FOR ~1s"
		if m.graph {
			msg = "APPLYING RESTARTS PIPEWIRE (CLOCK FOLLOW ACTIVE) — BRIEF AUDIO DROP"
		}
		line = st.PillWarn.Render("NOTICE") + " " + st.Muted.Render(msg)
	default:
		line = st.Dim.Render("SYS // ") + st.Muted.Render("READY · SELECT NODE TO OVERRIDE HARDWARE SAMPLE RATE & BIT DEPTH")
	}
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(1).Render(" " + line)
}

func (m hackermanModel) renderFooter(w int, st Styles) string {
	capKey := func(k, desc string) string {
		return st.Pill.Render(k) + " " + st.Muted.Render(desc)
	}
	var parts []string
	if m.screen == screenDevices {
		parts = []string{
			capKey("ENTER", "inspect"),
			capKey("G", "clock_mode"),
			capKey("R", "rescan"),
			capKey("C", "grade"),
			capKey("Q", "exit"),
		}
	} else {
		parts = []string{
			capKey("ENTER", "apply_pin"),
			capKey("ESC", "back"),
			capKey("R", "rescan"),
			capKey("C", "grade"),
			capKey("Q", "exit"),
		}
	}
	rule := st.Dim.Render(strings.Repeat("─", w))
	keysLine := lipgloss.NewStyle().MaxWidth(w).MaxHeight(1).Render(" " + strings.Join(parts, "  "))
	return rule + "\n" + keysLine
}
