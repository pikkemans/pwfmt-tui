package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Backend abstracts PipeWire operations so the TUI can run live on Linux
// or in interactive simulation mode (--demo) on any OS.
type Backend interface {
	ListDevices() ([]Device, error)
	GraphFollow() bool
	AllowedRates() string
	Apply(d Device, opt *Option) (string, error)
	SetGraphFollow(on bool) (string, error)
	IsDemo() bool
}

// liveBackend talks to the real PipeWire / WirePlumber stack via audio.go.
type liveBackend struct{}

func (liveBackend) ListDevices() ([]Device, error)          { return ListDevices() }
func (liveBackend) GraphFollow() bool                       { return GraphFollow() }
func (liveBackend) AllowedRates() string                    { return AllowedRates() }
func (liveBackend) Apply(d Device, opt *Option) (string, error) { return Apply(d, opt) }
func (liveBackend) SetGraphFollow(on bool) (string, error)  { return SetGraphFollow(on) }
func (liveBackend) IsDemo() bool                            { return false }

// demoBackend simulates realistic PipeWire ALSA devices for visual previewing.
type demoBackend struct {
	mu    sync.Mutex
	graph bool
	devs  []Device
}

func newDemoBackend() *demoBackend {
	pinDAC := Option{Rate: 96000, Format: "S24LE"}
	pinMic := Option{Rate: 48000, Format: "S24LE"}

	hiResOpts := []Option{
		{44100, "S16LE"}, {44100, "S24LE"}, {44100, "S32LE"},
		{48000, "S16LE"}, {48000, "S24LE"}, {48000, "S32LE"},
		{88200, "S24LE"}, {88200, "S32LE"},
		{96000, "S24LE"}, {96000, "S32LE"},
		{176400, "S32LE"},
		{192000, "S32LE"},
	}
	usbHeadsetOpts := []Option{
		{44100, "S16LE"}, {44100, "S24LE"},
		{48000, "S16LE"}, {48000, "S24LE"},
		{96000, "S24LE"},
	}
	micOpts := []Option{
		{44100, "S16LE"},
		{48000, "S16LE"}, {48000, "S24LE"},
		{96000, "S24LE"},
	}
	hdaOpts := []Option{
		{44100, "S16LE"}, {48000, "S16LE"},
		{48000, "S24LE"}, {96000, "S24LE"},
		{192000, "S32LE"},
	}

	return &demoBackend{
		graph: true,
		devs: []Device{
			{
				NodeName:    "alsa_output.usb-RME_Babyface_Pro_FS_24098112-00.pro-output-0",
				Description: "RME Babyface Pro FS Reference DAC",
				Output:      true,
				Card:        2,
				PCM:         0,
				IsDefault:   true,
				Current:     "s24le 2ch 96000Hz",
				Pinned:      &pinDAC,
				Options:     hiResOpts,
			},
			{
				NodeName:    "alsa_input.usb-AT_ATH-M50xSTS-USB-00.mono-fallback",
				Description: "ATH-M50xSTS-USB Broadcast Mic",
				Output:      false,
				Card:        1,
				PCM:         0,
				IsDefault:   true,
				Current:     "s24le 1ch 48000Hz",
				Pinned:      &pinMic,
				Options:     micOpts,
			},
			{
				NodeName:    "alsa_output.usb-AT_ATH-M50xSTS-USB-00.analog-stereo",
				Description: "ATH-M50xSTS-USB Headset Output",
				Output:      true,
				Card:        1,
				PCM:         0,
				IsDefault:   false,
				Current:     "s16le 2ch 48000Hz",
				Pinned:      nil,
				Options:     usbHeadsetOpts,
			},
			{
				NodeName:    "alsa_output.pci-0000_0e_00.4.analog-stereo",
				Description: "Starship/Matisse HD Audio Controller",
				Output:      true,
				Card:        0,
				PCM:         0,
				IsDefault:   false,
				Current:     "s32le 2ch 48000Hz",
				Pinned:      nil,
				Options:     hdaOpts,
			},
			{
				NodeName:    "alsa_input.usb-RME_Babyface_Pro_FS_24098112-00.pro-input-0",
				Description: "RME Babyface Pro FS Line/XLR In",
				Output:      false,
				Card:        2,
				PCM:         0,
				IsDefault:   false,
				Current:     "s32le 2ch 96000Hz",
				Pinned:      nil,
				Options:     hiResOpts,
			},
		},
	}
}

func (b *demoBackend) IsDemo() bool { return true }

func (b *demoBackend) ListDevices() ([]Device, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Device, len(b.devs))
	for i, d := range b.devs {
		cp := d
		if d.Pinned != nil {
			o := *d.Pinned
			cp.Pinned = &o
		}
		out[i] = cp
	}
	return out, nil
}

func (b *demoBackend) GraphFollow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.graph
}

func (b *demoBackend) AllowedRates() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.graph {
		return "[ 48000 ]"
	}
	set := map[int]bool{48000: true}
	for _, d := range b.devs {
		if d.Pinned != nil {
			set[d.Pinned.Rate] = true
		}
	}
	rates := make([]int, 0, len(set))
	for r := range set {
		rates = append(rates, r)
	}
	sort.Ints(rates)
	strs := make([]string, len(rates))
	for i, r := range rates {
		strs[i] = strconv.Itoa(r)
	}
	return "[ " + strings.Join(strs, " ") + " ]"
}

func (b *demoBackend) Apply(d Device, opt *Option) (string, error) {
	time.Sleep(850 * time.Millisecond)
	b.mu.Lock()
	defer b.mu.Unlock()

	for i := range b.devs {
		if b.devs[i].NodeName == d.NodeName {
			ch := parseChannelsFromSpec(b.devs[i].Current)
			if opt == nil {
				b.devs[i].Pinned = nil
				b.devs[i].Current = fmt.Sprintf("s16le %dch 48000Hz", ch)
				return "hardware running at 48000 Hz, S16_LE (default restored)", nil
			}
			o := *opt
			b.devs[i].Pinned = &o
			b.devs[i].Current = fmt.Sprintf("%s %dch %dHz", strings.ToLower(o.Format), ch, o.Rate)
			alsaFmt := strings.Replace(o.Format, "LE", "_LE", 1)
			res := fmt.Sprintf("hardware running at %d Hz, %s", o.Rate, alsaFmt)
			if b.graph {
				b.mu.Unlock()
				ar := b.AllowedRates()
				b.mu.Lock()
				res += "; graph allowed-rates " + ar
			}
			return res, nil
		}
	}
	return "", fmt.Errorf("device %s not found", d.NodeName)
}

func (b *demoBackend) SetGraphFollow(on bool) (string, error) {
	time.Sleep(900 * time.Millisecond)
	b.mu.Lock()
	b.graph = on
	b.mu.Unlock()
	return "graph allowed-rates " + b.AllowedRates(), nil
}
