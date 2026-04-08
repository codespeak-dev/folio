# Folio

> **Vibe-coded showcase project.** This repository exists to demonstrate vibe-coding and CodeSpeak. The entire codebase was produced through natural-language prompting — no reading the generated code, no directing architectural or implementation decisions. The code is what it is.

---

Folio is a dual-pane terminal file manager built with Go and [Bubbletea](https://github.com/charmbracelet/bubbletea). Think FAR Manager but in a TUI.

Features: file browsing, copy/move/delete, archive support (zip, tar, 7z, rar, and more), and an integrated terminal emulator.

## Build

Requires Go 1.25+.

```bash
go build
```

## Run

```bash
./folio
```
