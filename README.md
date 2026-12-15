# pwfmt-tui

A small terminal UI to set the **sample rate** and **bit depth** of your audio devices on Linux with PipeWire, for both outputs and inputs (e.g. a USB headset and its microphone).

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Bubbles](https://github.com/charmbracelet/bubbles).

![pwfmt-tui demo: picking a device, choosing a sample rate and bit depth, and the verified result](docs/demo.gif)

## Features

- Lists all ALSA outputs and inputs, with your default devices on top (★)
- Offers only the rate / bit-depth combinations your hardware actually supports
- Settings survive reboots
- After applying, checks what the hardware is really running at
- Optional: let PipeWire's mixing rate follow your device rate, so audio is not resampled

## Requirements

- PipeWire with WirePlumber 0.5+, managed by systemd user units
- `pw-dump`, `pw-cat`, `pw-metadata` and `pactl` (normally installed with PipeWire)
- Go 1.24+ to build from source

## Install

Download a binary from the [latest release](https://github.com/pikkemans/pwfmt-tui/releases/latest) (Linux x86_64 and arm64), unpack it and put `pwfmt-tui` somewhere on your `PATH`:

```sh
tar -xzf pwfmt-tui_*_linux_amd64.tar.gz
install -m 755 pwfmt-tui_*_linux_amd64/pwfmt-tui ~/.local/bin/
```

Or with Go:

```sh
go install github.com/pikkemans/pwfmt-tui@latest
```

Or from a clone:

```sh
go build -o pwfmt-tui .
```

## Usage

```sh
pwfmt-tui          # interactive
pwfmt-tui --list   # print devices, current formats and supported options
```

| Key     | Action                                     |
|---------|--------------------------------------------|
| `enter` | open a device / apply the selected format  |
| `esc`   | back                                       |
| `g` `g` | toggle "graph rate follows device"         |
| `r`     | refresh                                    |
| `q`     | quit                                       |

Pick **Default** to remove your setting for a device.

> **Note:** applying a change restarts WirePlumber (or PipeWire, for the `g` toggle), so all audio drops out for about a second.

## How it works

Device settings are written as `audio.rate` / `audio.format` rules to
`~/.config/wireplumber/wireplumber.conf.d/51-pwfmt-tui.conf`. The `g` toggle writes
`default.clock.allowed-rates` to `~/.config/pipewire/pipewire.conf.d/51-pwfmt-tui.conf`.
Remove these files to undo everything.
