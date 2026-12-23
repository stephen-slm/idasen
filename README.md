# IDÅSEN Desk CLI

![License][license-badge] ![Go][go-version-badge] ![Release][release-version-badge]

Control an IKEA IDÅSEN standing desk over Bluetooth Low Energy. Run `desk` on a computer within Bluetooth range, such as a Raspberry Pi, and use SSH if you want to control it from another device. Disconnect the IKEA phone app first; the desk accepts one Bluetooth connection at a time.

## Install

Download a Linux archive for your architecture from the [releases page](https://github.com/stephen-slm/idasen/releases), extract it, and put `desk` on your `PATH`. Linux and Raspberry Pi OS need a Bluetooth LE adapter, a running BlueZ service, and permission to use that adapter. If the desk is not listed, put it in pairing mode and make sure no other device is connected.

To build from source with [Go 1.27.5](https://go.dev/dl/):

```sh
git clone https://github.com/stephen-slm/idasen.git
cd idasen
make build
./bin/desk --help
```

Linux is the primary target. On macOS, building requires the Xcode Command Line Tools and running requires Bluetooth permission for the terminal. Device addresses are platform-specific, so run `configure` again if you move the CLI to another host. Windows is not tested.

## Set up

```sh
desk configure
desk height
```

Select the desk by name or address and press Enter to save it. Press Esc or `q` to quit without saving. By default, the CLI reads `./.desk.yml` relative to the current working directory, not the executable. Use the same `--config` path for setup and later commands, especially when connecting over SSH:

```sh
desk --config "$HOME/.desk.yml" configure
desk --config "$HOME/.desk.yml" sit
```

The configuration file has four keys:

```yaml
connection_address: "AA:BB:CC:DD:EE:FF" # Example Linux address; set by configure
local_name: "IDASEN"                   # Set by configure
sit_height: 0.74
stand_height: 1.12
```

Heights are in metres. Edit the two preset heights to make them permanent; movement commands accept values from `0.62` to `1.27` inclusive.

## Commands

| Command | What it does |
| --- | --- |
| `desk configure` | Scan for Bluetooth devices and save the selected desk. |
| `desk height` | Read and log the current height in metres. |
| `desk sit --sit-height 0.76` | Move to the sitting preset, or use a one-time override. |
| `desk stand --stand-height 1.10` | Move to the standing preset, or use a one-time override. |
| `desk position 1.05` | Move to an exact target height, subject to the desk’s positioning tolerance. |
| `desk toggle` | Move to the preset farther from the current height. Accepts both preset overrides. |
| `desk monitor` | Log height changes until interrupted. |

Run `desk help <command>` for command options. Use `--verbose` for diagnostics and Ctrl+C to cancel monitoring or movement. Keep the desk’s path clear while moving it remotely.

<details>
<summary>Command demos</summary>

<img src="./assets/desk_configure.gif" width="600" alt="Selecting the desk in the configuration screen">
<img src="./assets/desk_stand.gif" width="600" alt="Moving to the standing preset">
<img src="./assets/desk_sit.gif" width="600" alt="Moving to the sitting preset">
<img src="./assets/desk_monitor.gif" width="600" alt="Monitoring changes in desk height">

</details>

## Development

`make test` runs the hardware-free tests with the race detector; `make lint` runs the pinned golangci-lint version.

[license-badge]: https://img.shields.io/github/license/stephen-slm/idasen?style=flat-square
[go-version-badge]: https://img.shields.io/github/go-mod/go-version/stephen-slm/idasen?style=flat-square
[release-version-badge]: https://img.shields.io/github/v/release/stephen-slm/idasen?style=flat-square
