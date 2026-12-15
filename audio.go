package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Device is a PipeWire ALSA sink or source.
type Device struct {
	NodeName    string // e.g. alsa_output.usb-AT_ATH-M50xSTS-USB-00.analog-stereo
	Description string
	Output      bool
	Card        int
	PCM         int
	IsDefault   bool
	Current     string  // sample spec as reported by the server, e.g. "s24le 2ch 96000Hz"
	Pinned      *Option // what our config file pins, nil = PipeWire default
	Options     []Option
}

// Option is one rate/bit-depth combination a device supports.
type Option struct {
	Rate   int
	Format string // PipeWire format name: S16LE, S24LE, S24_32LE, S32LE, F32LE
}

func (o Option) Bits() int {
	switch o.Format {
	case "S16LE":
		return 16
	case "S24LE", "S24_32LE":
		return 24
	default:
		return 32
	}
}

func (o Option) String() string {
	khz := strconv.FormatFloat(float64(o.Rate)/1000, 'f', -1, 64)
	s := fmt.Sprintf("%s kHz / %d-bit", khz, o.Bits())
	if o.Format == "F32LE" {
		s += " float"
	}
	return s
}

func (d Device) Direction() string {
	if d.Output {
		return "Output"
	}
	return "Input"
}

// alsaToPW maps ALSA sample formats (/proc/asound) to PipeWire audio.format names.
var alsaToPW = map[string]string{
	"S16_LE":   "S16LE",
	"S24_3LE":  "S24LE",
	"S24_LE":   "S24_32LE",
	"S32_LE":   "S32LE",
	"FLOAT_LE": "F32LE",
}

// ---------- discovery ----------

type pwObject struct {
	Type string `json:"type"`
	Info struct {
		Props map[string]any `json:"props"`
	} `json:"info"`
}

func propStr(p map[string]any, k string) string {
	switch v := p[k].(type) {
	case string:
		return v
	case float64:
		return strconv.Itoa(int(v))
	}
	return ""
}

func propInt(p map[string]any, k string) int {
	n, err := strconv.Atoi(propStr(p, k))
	if err != nil {
		return -1
	}
	return n
}

// ListDevices returns all ALSA sinks/sources known to PipeWire.
func ListDevices() ([]Device, error) {
	out, err := exec.Command("pw-dump").Output()
	if err != nil {
		return nil, fmt.Errorf("pw-dump: %w", err)
	}
	var objs []pwObject
	if err := json.Unmarshal(out, &objs); err != nil {
		return nil, fmt.Errorf("parse pw-dump: %w", err)
	}
	specs := currentSpecs()
	defSink := strings.TrimSpace(run("pactl", "get-default-sink"))
	defSource := strings.TrimSpace(run("pactl", "get-default-source"))
	pinned, _ := ReadConfig()

	var devs []Device
	for _, o := range objs {
		p := o.Info.Props
		if o.Type != "PipeWire:Interface:Node" || propStr(p, "device.api") != "alsa" {
			continue
		}
		cls := propStr(p, "media.class")
		if cls != "Audio/Sink" && cls != "Audio/Source" {
			continue
		}
		name := propStr(p, "node.name")
		d := Device{
			NodeName:    name,
			Description: propStr(p, "node.description"),
			Output:      cls == "Audio/Sink",
			Card:        propInt(p, "api.alsa.pcm.card"),
			PCM:         propInt(p, "alsa.device"),
			Current:     specs[name],
		}
		d.IsDefault = name == defSink || name == defSource
		if opt, ok := pinned[d.ruleKey()]; ok {
			d.Pinned = &opt
		}
		d.Options = cardOptions(d.Card, d.PCM, d.Output)
		devs = append(devs, d)
	}
	sort.SliceStable(devs, func(i, j int) bool {
		if devs[i].IsDefault != devs[j].IsDefault {
			return devs[i].IsDefault
		}
		if devs[i].Card != devs[j].Card {
			return devs[i].Card < devs[j].Card
		}
		return devs[i].Output && !devs[j].Output
	})
	return devs, nil
}

// ruleKey is the exact node name; several sinks on one card share a prefix,
// so matching on anything shorter would pin them all at once.
func (d Device) ruleKey() string { return d.NodeName }

// currentSpecs maps node name -> "s24le 2ch 96000Hz" using pactl.
func currentSpecs() map[string]string {
	m := map[string]string{}
	for _, kind := range []string{"sinks", "sources"} {
		sc := bufio.NewScanner(strings.NewReader(run("pactl", "list", "short", kind)))
		for sc.Scan() {
			f := strings.Split(sc.Text(), "\t")
			if len(f) >= 4 {
				m[f[1]] = f[3]
			}
		}
	}
	return m
}

func run(name string, args ...string) string {
	out, _ := exec.Command(name, args...).Output()
	return string(out)
}

// cardOptions parses /proc/asound/cardN/streamM (USB audio) for supported
// rate/format pairs. Non-USB cards fall back to a generic list.
func cardOptions(card, pcm int, output bool) []Option {
	data, err := os.ReadFile(fmt.Sprintf("/proc/asound/card%d/stream%d", card, pcm))
	if err != nil {
		return fallbackOptions()
	}
	section := "Capture:"
	if output {
		section = "Playback:"
	}
	seen := map[Option]bool{}
	var opts []Option
	in := false
	var formats []string
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t == "Playback:" || t == "Capture:" {
			in = t == section
			continue
		}
		if !in {
			continue
		}
		switch {
		case strings.HasPrefix(t, "Format:"):
			formats = strings.Fields(strings.TrimPrefix(t, "Format:"))
		case strings.HasPrefix(t, "Rates:"):
			for _, r := range strings.Split(strings.TrimPrefix(t, "Rates:"), ",") {
				rate, err := strconv.Atoi(strings.TrimSpace(r))
				if err != nil {
					continue // e.g. "continuous"
				}
				for _, f := range formats {
					pw, ok := alsaToPW[f]
					if !ok {
						continue
					}
					o := Option{rate, pw}
					if !seen[o] {
						seen[o] = true
						opts = append(opts, o)
					}
				}
			}
		}
	}
	if len(opts) == 0 {
		return fallbackOptions()
	}
	sort.Slice(opts, func(i, j int) bool {
		if opts[i].Rate != opts[j].Rate {
			return opts[i].Rate < opts[j].Rate
		}
		return opts[i].Bits() < opts[j].Bits()
	})
	return opts
}

func fallbackOptions() []Option {
	var o []Option
	for _, r := range []int{44100, 48000, 88200, 96000, 176400, 192000} {
		for _, f := range []string{"S16LE", "S24LE", "S32LE"} {
			o = append(o, Option{r, f})
		}
	}
	return o
}

// ---------- config ----------

// appName is the base name of every drop-in file the tool owns.
const appName = "pwfmt-tui"

const confFile = "51-" + appName + ".conf"

func configHome() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return dir
}

// configPath is the WirePlumber drop-in holding the per-device pins.
func configPath() string {
	return filepath.Join(configHome(), "wireplumber", "wireplumber.conf.d", confFile)
}

// graphConfigPath is the PipeWire drop-in holding default.clock.allowed-rates.
// Its existence is the "graph rate follows device" toggle.
func graphConfigPath() string {
	return filepath.Join(configHome(), "pipewire", "pipewire.conf.d", confFile)
}

// GraphFollow reports whether the graph-rate toggle is on.
func GraphFollow() bool {
	_, err := os.Stat(graphConfigPath())
	return err == nil
}

// graphRates is 48000 plus every pinned rate, sorted and deduplicated.
func graphRates(pins map[string]Option) []int {
	set := map[int]bool{48000: true}
	for _, o := range pins {
		set[o.Rate] = true
	}
	rates := make([]int, 0, len(set))
	for r := range set {
		rates = append(rates, r)
	}
	sort.Ints(rates)
	return rates
}

// writeGraphConfig writes (on) or removes (off) the PipeWire drop-in.
// It reports whether the file content changed.
func writeGraphConfig(on bool, pins map[string]Option) (bool, error) {
	p := graphConfigPath()
	old, readErr := os.ReadFile(p)
	if !on {
		if os.IsNotExist(readErr) {
			return false, nil
		}
		return true, os.Remove(p)
	}
	strs := []string{}
	for _, r := range graphRates(pins) {
		strs = append(strs, strconv.Itoa(r))
	}
	content := "# Managed by " + appName + ". Changes here are overwritten.\n" +
		"context.properties = {\n    default.clock.allowed-rates = [ " + strings.Join(strs, " ") + " ]\n}\n"
	if readErr == nil && string(old) == content {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(p, []byte(content), 0o644)
}

// AllowedRates returns clock.allowed-rates as the running server reports it.
func AllowedRates() string {
	out := run("pw-metadata", "-n", "settings", "0", "clock.allowed-rates")
	if m := regexp.MustCompile(`value:'([^']*)'`).FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return "unknown"
}

var ruleRe = regexp.MustCompile(`node\.name = "(.+?)".*?audio\.rate = (\d+), audio\.format = "(\w+)"`)

// ReadConfig returns the pinned option per node prefix from our own file.
func ReadConfig() (map[string]Option, error) {
	m := map[string]Option{}
	data, err := os.ReadFile(configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return m, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if s := ruleRe.FindStringSubmatch(line); s != nil {
			rate, _ := strconv.Atoi(s[2])
			m[s[1]] = Option{rate, s[3]}
		}
	}
	return m, nil
}

// WriteConfig regenerates the whole drop-in. An empty map removes the file.
func WriteConfig(m map[string]Option) error {
	p := configPath()
	if len(m) == 0 {
		err := os.Remove(p)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Managed by " + appName + ". Changes here are overwritten.\nmonitor.alsa.rules = [\n")
	for _, k := range keys {
		o := m[k]
		fmt.Fprintf(&b, "  { matches = [ { node.name = \"%s\" } ] actions = { update-props = { audio.rate = %d, audio.format = \"%s\", audio.allowed-rates = [ %d ] } } }\n",
			k, o.Rate, o.Format, o.Rate)
	}
	b.WriteString("]\n")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(b.String()), 0o644)
}

// ---------- apply ----------

// Apply pins (or with opt == nil, unpins) the device's format, restarts
// WirePlumber and returns a human-readable verification result.
func Apply(d Device, opt *Option) (string, error) {
	m, err := ReadConfig()
	if err != nil {
		return "", err
	}
	if opt == nil {
		delete(m, d.ruleKey())
	} else {
		m[d.ruleKey()] = *opt
	}
	if err := WriteConfig(m); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	graphChanged := false
	if GraphFollow() {
		if graphChanged, err = writeGraphConfig(true, m); err != nil {
			return "", fmt.Errorf("write graph config: %w", err)
		}
	}
	if err := restart(graphChanged); err != nil {
		return "", err
	}
	spec, err := waitForNode(d.NodeName)
	if err != nil {
		return "", err
	}
	res := Verify(d, spec)
	if graphChanged {
		res += "; graph allowed-rates " + AllowedRates()
	}
	return res, nil
}

// SetGraphFollow turns the graph-rate toggle on or off, restarts PipeWire and
// reports the allowed rates the server now uses.
func SetGraphFollow(on bool) (string, error) {
	pins, err := ReadConfig()
	if err != nil {
		return "", err
	}
	if _, err := writeGraphConfig(on, pins); err != nil {
		return "", fmt.Errorf("write graph config: %w", err)
	}
	if err := restart(true); err != nil {
		return "", err
	}
	// Wait for any ALSA sink to be back before reading settings.
	for i := 0; i < 50; i++ {
		time.Sleep(200 * time.Millisecond)
		if strings.Contains(run("pactl", "list", "short", "sinks"), "alsa_output") {
			break
		}
	}
	return "graph allowed-rates " + AllowedRates(), nil
}

// restart restarts WirePlumber, or the whole PipeWire stack when the
// PipeWire config itself changed.
func restart(pipewire bool) error {
	units := []string{"wireplumber.service"}
	if pipewire {
		units = []string{"pipewire.service", "pipewire-pulse.service", "wireplumber.service"}
	}
	args := append([]string{"--user", "restart"}, units...)
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("restart %s: %v: %s", strings.Join(units, " "), err, out)
	}
	return nil
}

// waitForNode waits until the node is visible again after a restart and
// returns its sample spec.
func waitForNode(name string) (string, error) {
	for i := 0; i < 50; i++ {
		time.Sleep(200 * time.Millisecond)
		if s, ok := currentSpecs()[name]; ok {
			return s, nil
		}
	}
	return "", fmt.Errorf("device %s did not reappear after restart", name)
}

// Verify briefly opens a silent stream so the hardware is configured, then
// reads the negotiated parameters from /proc.
func Verify(d Device, spec string) string {
	if d.Card < 0 || d.PCM < 0 {
		return "server reports " + spec
	}
	dir := "c"
	args := []string{"--record", "--raw", "--target", d.NodeName, "--format", "s16", "-"}
	if d.Output {
		dir = "p"
		args = []string{"--playback", "--raw", "--target", d.NodeName, "--format", "s16", "--volume", "0", "-"}
	}
	hwPath := fmt.Sprintf("/proc/asound/card%d/pcm%d%s/sub0/hw_params", d.Card, d.PCM, dir)

	cmd := exec.Command("pw-cat", args...)
	if d.Output {
		if f, err := os.Open("/dev/zero"); err == nil {
			defer f.Close()
			cmd.Stdin = f
		}
	}
	if err := cmd.Start(); err != nil {
		return "server reports " + spec
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	for i := 0; i < 15; i++ {
		time.Sleep(200 * time.Millisecond)
		data, err := os.ReadFile(hwPath)
		if err != nil || strings.HasPrefix(string(data), "closed") {
			continue
		}
		var format, rate string
		for _, l := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(l, "format: "); ok {
				format = v
			}
			if v, ok := strings.CutPrefix(l, "rate: "); ok {
				rate = strings.Fields(v)[0]
			}
		}
		return fmt.Sprintf("hardware running at %s Hz, %s", rate, format)
	}
	return "server reports " + spec + " (device busy or idle; could not read hardware params)"
}
