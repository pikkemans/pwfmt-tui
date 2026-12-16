package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette defines a hacker-movie FUI color grade.
type Palette struct {
	Name       string
	Primary    lipgloss.Color
	Secondary  lipgloss.Color
	Bright     lipgloss.Color
	Dim        lipgloss.Color
	Muted      lipgloss.Color
	Warn       lipgloss.Color
	Alert      lipgloss.Color
	SelectBg   lipgloss.Color
	BadgeBg    lipgloss.Color
	HeaderBg   lipgloss.Color
}

var palettes = []Palette{
	{
		Name:      "PHOSPHOR",
		Primary:   lipgloss.Color("#00FF66"),
		Secondary: lipgloss.Color("#00E5FF"),
		Bright:    lipgloss.Color("#E2FFEE"),
		Dim:       lipgloss.Color("#1E6B40"),
		Muted:     lipgloss.Color("#499B6B"),
		Warn:      lipgloss.Color("#FFB000"),
		Alert:     lipgloss.Color("#FF2A55"),
		SelectBg:  lipgloss.Color("#0D2B1B"),
		BadgeBg:   lipgloss.Color("#123A24"),
		HeaderBg:  lipgloss.Color("#081C11"),
	},
	{
		Name:      "CYBER_ICE",
		Primary:   lipgloss.Color("#00F0FF"),
		Secondary: lipgloss.Color("#9D7CFF"),
		Bright:    lipgloss.Color("#E8FCFF"),
		Dim:       lipgloss.Color("#19576E"),
		Muted:     lipgloss.Color("#4E9AB5"),
		Warn:      lipgloss.Color("#FFB800"),
		Alert:     lipgloss.Color("#FF2E63"),
		SelectBg:  lipgloss.Color("#0B2636"),
		BadgeBg:   lipgloss.Color("#10364D"),
		HeaderBg:  lipgloss.Color("#061621"),
	},
	{
		Name:      "AMBER_CRT",
		Primary:   lipgloss.Color("#FFB000"),
		Secondary: lipgloss.Color("#FF6A00"),
		Bright:    lipgloss.Color("#FFF3D1"),
		Dim:       lipgloss.Color("#6E4B00"),
		Muted:     lipgloss.Color("#A87920"),
		Warn:      lipgloss.Color("#FFE600"),
		Alert:     lipgloss.Color("#FF2A3C"),
		SelectBg:  lipgloss.Color("#2B1C06"),
		BadgeBg:   lipgloss.Color("#3D2808"),
		HeaderBg:  lipgloss.Color("#1A1104"),
	},
}

// Styles holds pre-built lipgloss styles for the active Palette.
type Styles struct {
	P           Palette
	Primary     lipgloss.Style
	PrimaryBold lipgloss.Style
	Secondary   lipgloss.Style
	Bright      lipgloss.Style
	Dim         lipgloss.Style
	Muted       lipgloss.Style
	Warn        lipgloss.Style
	WarnBanner  lipgloss.Style
	Alert       lipgloss.Style
	AlertBanner lipgloss.Style
	OkBanner    lipgloss.Style
	Pill        lipgloss.Style
	PillActive  lipgloss.Style
	PillWarn    lipgloss.Style
	SelectedRow lipgloss.Style
	PanelBorder lipgloss.Style
	HeaderBar   lipgloss.Style
}

func makeStyles(p Palette) Styles {
	return Styles{
		P:           p,
		Primary:     lipgloss.NewStyle().Foreground(p.Primary),
		PrimaryBold: lipgloss.NewStyle().Foreground(p.Primary).Bold(true),
		Secondary:   lipgloss.NewStyle().Foreground(p.Secondary),
		Bright:      lipgloss.NewStyle().Foreground(p.Bright).Bold(true),
		Dim:         lipgloss.NewStyle().Foreground(p.Dim),
		Muted:       lipgloss.NewStyle().Foreground(p.Muted),
		Warn:        lipgloss.NewStyle().Foreground(p.Warn).Bold(true),
		WarnBanner:  lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(p.Warn).Bold(true).Padding(0, 1),
		Alert:       lipgloss.NewStyle().Foreground(p.Alert).Bold(true),
		AlertBanner: lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(p.Alert).Bold(true).Padding(0, 1),
		OkBanner:    lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(p.Primary).Bold(true).Padding(0, 1),
		Pill:        lipgloss.NewStyle().Foreground(p.Primary).Background(p.BadgeBg).Padding(0, 1),
		PillActive:  lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(p.Primary).Bold(true).Padding(0, 1),
		PillWarn:    lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(p.Warn).Bold(true).Padding(0, 1),
		SelectedRow: lipgloss.NewStyle().Background(p.SelectBg),
		PanelBorder: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Dim),
		HeaderBar:   lipgloss.NewStyle().Background(p.HeaderBg).Foreground(p.Primary),
	}
}

// ---------- glitch / cipher text reveal ----------

const glitchAlphabet = "0123456789ABCDEF#$%&@+=*░▒▓"

// scrambleText performs a hacker-movie decryption reveal from left to right.
// progress is in [0.0, 1.0]. At >= 1.0 the original string is returned intact.
func scrambleText(s string, progress float64, frame int) string {
	if progress >= 1.0 || s == "" {
		return s
	}
	if progress < 0 {
		progress = 0
	}
	runes := []rune(s)
	n := len(runes)
	locked := int(math.Floor(progress * float64(n)))
	out := make([]rune, n)
	glyphs := []rune(glitchAlphabet)
	for i, r := range runes {
		if r == ' ' || r == '\n' || i < locked {
			out[i] = r
			continue
		}
		idx := (i*7 + frame*5 + int(r)) % len(glyphs)
		if idx < 0 {
			idx = -idx
		}
		out[i] = glyphs[idx]
	}
	return string(out)
}

// ---------- signal math helpers ----------

var (
	rateSpecRe = regexp.MustCompile(`(\d+)\s*Hz`)
	bitsSpecRe = regexp.MustCompile(`[suSfF](16|24|32)`)
	chSpecRe   = regexp.MustCompile(`(\d+)ch`)
)

func parseRateFromSpec(spec string) int {
	if m := rateSpecRe.FindStringSubmatch(spec); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
			return v
		}
	}
	return 48000
}

func parseBitsFromSpec(spec string) int {
	if m := bitsSpecRe.FindStringSubmatch(spec); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
			return v
		}
	}
	return 24
}

func parseChannelsFromSpec(spec string) int {
	if m := chSpecRe.FindStringSubmatch(spec); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
			return v
		}
	}
	return 2
}

func calcBandwidthMbps(rate, bits, ch int) string {
	if rate <= 0 {
		rate = 48000
	}
	if bits <= 0 {
		bits = 16
	}
	if ch <= 0 {
		ch = 2
	}
	mbps := float64(rate*bits*ch) / 1_000_000.0
	return fmt.Sprintf("%.2f Mbps", mbps)
}

func nyquistKHz(rate int) string {
	if rate <= 0 {
		rate = 48000
	}
	return fmt.Sprintf("%.1f kHz", float64(rate)/2000.0)
}

// ---------- Braille CRT Oscilloscope ----------

// brailleBit maps (subX in 0..1, subY in 0..3) to the Unicode Braille dot bit.
var brailleBit = [2][4]rune{
	{0x01, 0x02, 0x04, 0x40},
	{0x08, 0x10, 0x20, 0x80},
}

// renderOscilloscope renders a high-resolution dual-trace Braille oscilloscope.
func renderOscilloscope(width, height, frame, rate, bits int, isOutput, busy bool, st Styles) string {
	if width < 8 || height < 2 {
		return ""
	}
	pixW := width * 2
	pixH := height * 4

	gridA := make([][]rune, height)
	gridB := make([][]rune, height)
	for y := 0; y < height; y++ {
		gridA[y] = make([]rune, width)
		gridB[y] = make([]rune, width)
	}

	// Scale wave density smoothly with sample rate (44.1k .. 192k).
	rateFactor := math.Log2(math.Max(float64(rate), 22050)/22050.0) * 0.65
	if rateFactor < 0.6 {
		rateFactor = 0.6
	}
	bitDepthGain := 0.72
	if bits >= 24 {
		bitDepthGain = 0.86
	}
	if bits >= 32 {
		bitDepthGain = 0.94
	}

	t := float64(frame) * 0.22
	if !isOutput {
		t = -t * 0.85
	}
	if busy {
		t *= 2.4
	}

	midY := float64(pixH-1) / 2.0
	amp := midY * bitDepthGain

	plot := func(g [][]rune, x, y int) {
		if x < 0 || x >= pixW || y < 0 || y >= pixH {
			return
		}
		g[y/4][x/2] |= brailleBit[x%2][y%4]
	}

	prevYA, prevYB := -1, -1
	for x := 0; x < pixW; x++ {
		nx := float64(x) / float64(pixW) * math.Pi * 2.0 * (1.8 + rateFactor)
		var valA, valB float64
		if busy {
			// High-energy phase-lock sweep during daemon restart / verify.
			env := 0.55 + 0.45*math.Sin(float64(x)*0.12-t*1.5)
			valA = math.Sin(nx*2.2+t*1.8) * env
			valB = math.Cos(nx*1.3-t*1.4) * (0.7 * env)
		} else {
			// Primary carrier + harmonic overtones.
			mod := 0.75 + 0.25*math.Sin(t*0.35+float64(x)*0.04)
			valA = (0.68*math.Sin(nx+t) + 0.24*math.Sin(nx*2.5-t*1.4) + 0.08*math.Cos(nx*4.1+t*0.7)) * mod
			valB = (0.55*math.Cos(nx*0.85-t*0.8) + 0.25*math.Sin(nx*1.9+t*1.1)) * 0.72
		}

		yA := int(math.Round(midY - valA*amp))
		yB := int(math.Round(midY - valB*amp))

		plot(gridA, x, yA)
		plot(gridB, x, yB)
		// Connect vertical jumps for continuous trace
		if prevYA >= 0 {
			lo, hi := prevYA, yA
			if lo > hi {
				lo, hi = hi, lo
			}
			for yy := lo; yy <= hi; yy++ {
				plot(gridA, x, yy)
			}
		}
		if prevYB >= 0 {
			lo, hi := prevYB, yB
			if lo > hi {
				lo, hi = hi, lo
			}
			for yy := lo; yy <= hi; yy++ {
				plot(gridB, x, yy)
			}
		}
		prevYA, prevYB = yA, yB
	}

	var lines []string
	centerRow := height / 2
	for y := 0; y < height; y++ {
		var row strings.Builder
		for x := 0; x < width; x++ {
			a := gridA[y][x]
			b := gridB[y][x]
			switch {
			case a != 0 && b != 0:
				ch := string(rune(0x2800 | a | b))
				if busy {
					row.WriteString(st.Warn.Render(ch))
				} else {
					row.WriteString(st.Bright.Render(ch))
				}
			case a != 0:
				ch := string(rune(0x2800 | a))
				if busy {
					row.WriteString(st.Warn.Render(ch))
				} else {
					row.WriteString(st.Primary.Render(ch))
				}
			case b != 0:
				ch := string(rune(0x2800 | b))
				row.WriteString(st.Secondary.Render(ch))
			default:
				if y == centerRow && x%4 == 0 {
					row.WriteString(st.Dim.Render("·"))
				} else {
					row.WriteString(" ")
				}
			}
		}
		lines = append(lines, row.String())
	}
	return strings.Join(lines, "\n")
}

// ---------- FFT Spectrum Analyzer ----------

var specBlocks = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// renderSpectrum renders a compact multi-band animated audio spectrum.
func renderSpectrum(width, height, frame, rate int, busy bool, st Styles) string {
	if width < 6 || height < 1 {
		return ""
	}
	t := float64(frame) * 0.28
	rateBias := math.Min(1.0, float64(rate)/192000.0)

	levels := make([]float64, width)
	for x := 0; x < width; x++ {
		pos := float64(x) / float64(width)
		// Natural audio roll-off across frequency bands, wider with higher sample rates.
		rolloff := 1.0 - pos*(0.65-0.30*rateBias)
		v := 0.45 +
			0.30*math.Sin(t*1.1+float64(x)*0.55) +
			0.18*math.Cos(t*1.9-float64(x)*0.93) +
			0.12*math.Sin(t*0.6+float64(x)*1.7)
		if busy {
			// Scanning sweep bar during apply/verify
			sweep := math.Mod(float64(frame)*1.4, float64(width))
			dist := math.Abs(float64(x) - sweep)
			v = math.Max(0.18, 1.0-dist*0.18)
		}
		v = math.Max(0.05, math.Min(1.0, v*rolloff))
		levels[x] = v
	}

	var rows []string
	for row := height - 1; row >= 0; row-- {
		var sb strings.Builder
		for x := 0; x < width; x++ {
			scaled := levels[x] * float64(height)
			cellVal := scaled - float64(row)
			idx := 0
			if cellVal >= 1.0 {
				idx = len(specBlocks) - 1
			} else if cellVal > 0 {
				idx = int(math.Round(cellVal * float64(len(specBlocks)-1)))
			}
			ch := string(specBlocks[idx])
			switch {
			case idx == 0:
				sb.WriteString(" ")
			case busy:
				sb.WriteString(st.Warn.Render(ch))
			case row == height-1 && idx >= 5:
				sb.WriteString(st.Secondary.Render(ch))
			case row >= height/2:
				sb.WriteString(st.Primary.Render(ch))
			default:
				sb.WriteString(st.Dim.Render(ch))
			}
		}
		rows = append(rows, sb.String())
	}
	return strings.Join(rows, "\n")
}

// renderMiniSpectrum renders a 1-line animated spectrum strip for compact headers.
func renderMiniSpectrum(width, frame, rate int, busy bool, st Styles) string {
	return renderSpectrum(width, 1, frame, rate, busy, st)
}

// ---------- Hex Bus Telemetry ----------

func renderHexBus(lines, frame int, nodeName string, rate, bits int, st Styles) string {
	if lines <= 0 {
		return ""
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(nodeName))
	base := h.Sum32()

	tags := []string{"PCM_SYNC", "CLK_LOCK", "DMA_RING", "ALSA_IRQ", "PW_GRAPH", "BUF_XFER"}
	var out []string
	for i := 0; i < lines; i++ {
		step := uint32(frame/3 + i)
		addr := (base&0xFFFF0000 | ((base + step*0x14) & 0xFFFF))
		b0 := byte((rate >> 8) ^ int(step*13))
		b1 := byte(rate & 0xFF)
		b2 := byte(bits)
		b3 := byte((base >> (i * 3)) ^ step*29)
		tag := tags[(int(step)+i)%len(tags)]
		line := fmt.Sprintf("0x%08X  %02X %02X %02X %02X  [%s]", addr, b0, b1, b2, b3, tag)
		if i == lines-1 {
			out = append(out, st.Muted.Render(line))
		} else {
			out = append(out, st.Dim.Render(line))
		}
	}
	return strings.Join(out, "\n")
}

// ---------- Animated Progress / Lock Bar ----------

func renderCyberBar(width, frame int, st Styles, warn bool) string {
	if width < 10 {
		width = 10
	}
	pos := frame % (width * 2)
	if pos >= width {
		pos = width*2 - pos - 1
	}
	var sb strings.Builder
	sb.WriteString(st.Dim.Render("["))
	for i := 0; i < width-2; i++ {
		dist := i - pos
		if dist < 0 {
			dist = -dist
		}
		switch {
		case dist == 0:
			if warn {
				sb.WriteString(st.Warn.Render("█"))
			} else {
				sb.WriteString(st.Bright.Render("█"))
			}
		case dist <= 2:
			if warn {
				sb.WriteString(st.Warn.Render("▓"))
			} else {
				sb.WriteString(st.Primary.Render("▓"))
			}
		case dist <= 4:
			sb.WriteString(st.Secondary.Render("▒"))
		default:
			sb.WriteString(st.Dim.Render("░"))
		}
	}
	sb.WriteString(st.Dim.Render("]"))
	return sb.String()
}

// ---------- Cinematic Boot Sequence ----------

const bootFrames = 56

var bootLogo = []string{
	`██████╗ ██╗    ██╗███████╗███╗   ███╗████████╗`,
	`██╔══██╗██║    ██║██╔════╝████╗ ████║╚══██╔══╝`,
	`██████╔╝██║ █╗ ██║█████╗  ██╔████╔██║   ██║   `,
	`██╔═══╝ ██║███╗██║██╔══╝  ██║╚██╔╝██║   ██║   `,
	`██║     ╚███╔███╔╝██║     ██║ ╚═╝ ██║   ██║   `,
	`╚═╝      ╚══╝╚══╝ ╚═╝     ╚═╝     ╚═╝   ╚═╝   `,
}

var bootSteps = []struct {
	atFrame int
	label   string
}{
	{10, "MOUNTING PIPEWIRE_IPC SOCKET ........... [ OK ]"},
	{19, "PROBING /PROC/ASOUND KERNEL PCM NODES .. [ OK ]"},
	{28, "READING WIREPLUMBER 51-PWFMT-TUI.CONF .. [ OK ]"},
	{37, "CALIBRATING MASTER CLOCK TELEMETRY ..... [ OK ]"},
	{45, "ENGAGING TACTICAL AUDIO MATRIX ......... [LIVE]"},
}

func renderBootScreen(w, h, frame int, demo bool, st Styles) string {
	// Reach 100% around frame 50, then hold briefly so the completed state is legible.
	progress := float64(frame) / float64(bootFrames-6)
	if progress > 1 {
		progress = 1
	}

	var b strings.Builder

	// Logo (skip tall logo if terminal is very short)
	if h >= 18 && w >= 52 {
		for i, line := range bootLogo {
			lineProg := math.Min(1.0, float64(frame-i*2)/10.0)
			if lineProg < 0 {
				lineProg = 0
			}
			decoded := scrambleText(line, lineProg, frame+i)
			if i%2 == 0 {
				b.WriteString(st.PrimaryBold.Render(decoded) + "\n")
			} else {
				b.WriteString(st.Primary.Render(decoded) + "\n")
			}
		}
		b.WriteString("\n")
	}

	sub := "PIPEWIRE AUDIO FORMAT INTERCEPT // KERNEL PCM CONTROL"
	if demo {
		sub += " [SIMULATION]"
	}
	subProg := math.Min(1.0, float64(frame-4)/14.0)
	b.WriteString(st.Secondary.Render(scrambleText(sub, subProg, frame)) + "\n\n")

	for _, step := range bootSteps {
		if frame >= step.atFrame {
			stepProg := math.Min(1.0, float64(frame-step.atFrame)/7.0)
			txt := scrambleText(step.label, stepProg, frame)
			if stepProg >= 1.0 {
				b.WriteString(st.Primary.Render("▸ ") + st.Bright.Render(txt) + "\n")
			} else {
				b.WriteString(st.Dim.Render("▸ ") + st.Muted.Render(txt) + "\n")
			}
		} else {
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	barW := 44
	if w > 0 && w-10 < barW {
		barW = w - 10
	}
	if barW < 12 {
		barW = 12
	}
	filled := int(math.Round(progress * float64(barW)))
	bar := st.Primary.Render(strings.Repeat("█", filled)) + st.Dim.Render(strings.Repeat("░", barW-filled))
	pct := fmt.Sprintf(" %3d%%", int(progress*100))
	b.WriteString(st.Dim.Render("[") + bar + st.Dim.Render("]") + st.Secondary.Render(pct) + "\n\n")
	b.WriteString(st.Dim.Render("PRESS ANY KEY TO BYPASS HANDSHAKE"))

	box := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(st.P.Dim).
		Padding(1, 3).
		Render(b.String())

	if w > 0 && h > 0 {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}
	return box
}

// ---------- Utility helpers ----------

func truncateStr(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}
