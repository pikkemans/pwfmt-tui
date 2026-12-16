package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestSignalHelpers(t *testing.T) {
	if got := parseRateFromSpec("s24le 2ch 96000Hz"); got != 96000 {
		t.Fatalf("parseRateFromSpec = %d, want 96000", got)
	}
	if got := parseBitsFromSpec("s24le 2ch 96000Hz"); got != 24 {
		t.Fatalf("parseBitsFromSpec = %d, want 24", got)
	}
	if got := parseChannelsFromSpec("s24le 1ch 48000Hz"); got != 1 {
		t.Fatalf("parseChannelsFromSpec = %d, want 1", got)
	}
	if got := nyquistKHz(96000); got != "48.0 kHz" {
		t.Fatalf("nyquistKHz = %q, want 48.0 kHz", got)
	}
	if got := calcBandwidthMbps(96000, 24, 2); got != "4.61 Mbps" {
		t.Fatalf("calcBandwidthMbps = %q, want 4.61 Mbps", got)
	}
	if got := scrambleText("HELLO WORLD", 1.0, 5); got != "HELLO WORLD" {
		t.Fatalf("scrambleText(1.0) = %q, want HELLO WORLD", got)
	}
	if got := scrambleText("HELLO WORLD", 0.0, 5); len([]rune(got)) != len([]rune("HELLO WORLD")) || got == "HELLO WORLD" {
		t.Fatalf("scrambleText(0.0) = %q, expected scrambled same-rune-length string", got)
	}
}

func TestClassicUIStaysClean(t *testing.T) {
	backend := newDemoBackend()
	m := initialModel(backend)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = next.(model)

	devs, err := backend.ListDevices()
	if err != nil {
		t.Fatal(err)
	}
	next, _ = m.Update(devicesMsg{devs: devs, graph: backend.GraphFollow(), allowed: backend.AllowedRates()})
	m = next.(model)

	view := m.View()
	if !strings.Contains(view, "Audio devices") {
		t.Fatalf("expected classic UI title, got:\n%s", view)
	}
	if strings.Contains(view, "SEC-01") || strings.Contains(view, "PWFMT") {
		t.Fatalf("classic UI should not include hackerman HUD elements")
	}
}

func TestHUDLayoutsAndInteractions(t *testing.T) {
	backend := newDemoBackend()
	m := initialHackermanModel(backend, false)

	// Resize to wide tactical HUD (120x36)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = next.(hackermanModel)

	// Load devices
	devs, err := backend.ListDevices()
	if err != nil {
		t.Fatal(err)
	}
	next, _ = m.Update(devicesMsg{devs: devs, graph: backend.GraphFollow(), allowed: backend.AllowedRates()})
	m = next.(hackermanModel)

	// Boot screen should render while booting
	bootView := m.View()
	if !strings.Contains(bootView, "PRESS ANY KEY") {
		t.Fatalf("expected boot screen prompt, got:\n%s", bootView)
	}

	// Any key skips boot
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = next.(hackermanModel)
	if m.booting {
		t.Fatal("expected keypress to bypass boot sequence")
	}

	// Advance past reveal scramble
	for i := 0; i < 8; i++ {
		next, _ = m.Update(tickMsg{})
		m = next.(hackermanModel)
	}

	wideView := m.View()
	for _, section := range []string{"SEC-01", "SEC-02", "SEC-03", "SEC-04", "SEC-05"} {
		if !strings.Contains(wideView, section) {
			t.Errorf("expected wide HUD to contain %s", section)
		}
	}
	for i, line := range strings.Split(wideView, "\n") {
		if w := lipgloss.Width(line); w > 122 {
			t.Errorf("wide HUD line %d width = %d (> 122)", i, w)
		}
	}

	// Cycle color grades with 'c'
	if m.paletteIdx != 0 {
		t.Fatalf("initial paletteIdx = %d, want 0", m.paletteIdx)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(hackermanModel)
	if m.paletteIdx != 1 || m.styles.P.Name != "CYBER_ICE" {
		t.Fatalf("after 'c', palette = %s, want CYBER_ICE", m.styles.P.Name)
	}

	// Press 'g' to enter ARMED confirmation state
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(hackermanModel)
	if !m.confirm {
		t.Fatal("expected 'g' to arm clock override confirmation")
	}
	if !strings.Contains(m.View(), "ARMED") {
		t.Fatal("expected ARMED banner in confirmation view")
	}
	// Cancel with 'x'
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(hackermanModel)
	if m.confirm {
		t.Fatal("expected other key to cancel confirmation")
	}

	// Enter options screen
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(hackermanModel)
	if m.screen != screenOptions {
		t.Fatal("expected Enter to open screenOptions")
	}
	for i := 0; i < 8; i++ {
		next, _ = m.Update(tickMsg{})
		m = next.(hackermanModel)
	}
	if !strings.Contains(m.View(), "PCM_OVERRIDE") {
		t.Fatal("expected options view to show PCM_OVERRIDE")
	}

	// Back to devices with Esc
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(hackermanModel)
	if m.screen != screenDevices {
		t.Fatal("expected Esc to return to screenDevices")
	}

	// Compact 80x24 layout should render cleanly without right pane
	next, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(hackermanModel)
	for i := 0; i < 8; i++ {
		next, _ = m.Update(tickMsg{})
		m = next.(hackermanModel)
	}
	compactView := m.View()
	if strings.Contains(compactView, "SEC-02") {
		t.Error("compact 80x24 layout should not render split-pane SEC-02")
	}
	if !strings.Contains(compactView, "SEC-01") {
		t.Error("compact 80x24 layout should render SEC-01")
	}
}
