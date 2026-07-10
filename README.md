<p align="center">
  <img width="256" height="256" src="./assets/nixosmanager-logo.png" />
</p>
<h1 align="center">nixosmanager, NixOS manager CLI</h1>

## About

This project is a Go-based NixOS manager with a Bubble Tea TUI and Kong CLI parsing. Hosts are loaded dynamically from `hosts.conf`, so you can add new machines without recompiling.

## hosts.conf

Create a `hosts.conf` file in the same directory as the binary or in `NIXOS_DIR` with entries in the form:

```text
m2utm="MacBook M2 - UTM"
dell="Dell Inspiron 1456"
macbook2011="MacBook Pro 13in (2011)"
```

- The value before `=` is the host key used for NixOS flake builds.
- The string after `=` is the label shown in the TUI menu.
- Blank lines and lines starting with `#` are ignored.

## Running

### TUI mode

Run without arguments:

```bash
go run main.go
```

Use the arrow keys or `k`/`j` to navigate.

### CLI mode

The CLI currently supports the `flake` command:

```bash
go run main.go flake [host]
```

If `host` is omitted, the TUI host selector is shown.

## Features

- Dynamic host configuration via `hosts.conf`
- Host selection via Bubble Tea list UI
- Branch selection via Bubble Tea list UI
- Common NixOS actions such as `build`, `update`, `dry-run`, `rollback`, `check`, and branch listing

## Notes

If `hosts.conf` is not found, the app falls back to these default hosts:

```text
m2utm
dell
macbook2011
```
