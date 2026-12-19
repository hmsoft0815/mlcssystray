# Changelog

## 0.1.7 - 2026-12-19

- Redesign the About dialog, with links to the product page and the source code.
- Fix the About menu item, which only worked once per start of the agent.
- Say only once in the menu that there are no sessions.

## 0.1.6 - 2026-12-19

- Show where a session comes from: the IP address and, where reverse DNS knows it, the computer name, in the menu, under "Recently ended" and in the notification. Remote Desktop sessions show the address and name the client reports; WSL sessions show the host that `who` lists.

## 0.1.5 - 2026-12-19

- Show the session start time in the new-session notification, so a notification that Windows delivers late (after the screen was off) is recognizable as old.
- List the last three ended sessions with start and end time under "Recently ended" in the tray menu.

## 0.1.4 - 2026-12-16

- Add `--version` to report the version of the executable.
- Build with Go 1.26.12 and update libraries, fixing known vulnerabilities in the Go standard library and `golang.org/x/sys`.
- Link to the new MLC Terminal website.

## 0.1.3 - 2026-09-26

- Embed the application icon and version details in the executable.
- Offer to start the agent right after installation.
- Show the installer in German on German Windows.

## 0.1.2 - 2026-09-26

- Add per-user x64 and ARM64 installers with optional sign-in startup.
- Prevent duplicate tray instances within a Windows session.

## 0.1.1 - 2026-09-26

- Add a README hero image and a link to MLC Terminal.
- Bump the application version to 0.1.1.