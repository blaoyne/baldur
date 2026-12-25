# Changelog

## 4.4.0 · 2026-12-25
- Read-only accounts: Settings → Access → Read-only accounts. They see the dashboard with the quay, monitoring with charts, the package list, the history and the speed test results.
- Such an account cannot run or change anything, and does not see logs, keys or SSH addresses. The server enforces this, not just the page.
- Every account has its own password and can turn on its own app code. A new password or deleting the account signs its devices out at once.
- Password and code fields no longer clear themselves when the machine status refreshes while you are typing.

## 4.3.4 · 2026-12-25
- Changing the period on the machine page loads only the charts. They no longer wait for the list of backups, the previous charts stay visible meanwhile, and a period you have already seen opens at once.
- Container options open for machines with a multi-line note, and the bridge list is no longer empty.
- Container and host options open much faster: with an API token they are read straight from the Proxmox API, without one the queries run in parallel.
- Speed test of a machine's Internet connection on the machine page, in its own window.
- Quay: the flag on the host house shows its state: green for fine, yellow for pending updates or a restart, red when the host does not respond or the last check failed.
- Quay: a retro LCD on the switch cabinet shows the ping from the host to the Internet.
- "Open in Proxmox" in the options window opens the Proxmox panel on that machine.
- The Packages, Security and Pending restart tiles can be clicked when they are not zero.
- Quay: the Proxmox Backup Server cellar is now the stone base of the host house; its lit windows show used backup space, and all labels are on one line.
- Quay: the moon, in its current phase, also shows through on cloudy and snowy nights.

## 4.3.0 · 2026-12-25
- Quay: the Proxmox VE host has its own house, the largest one, with a cellar for Proxmox Backup Server. Chests on the shelf show used backup space.
- Quay: a switch cabinet with one LED per machine and a WAN line; dots on the wires show traffic of the host's network card.
- Quay: during a backup, parcels travel from the machine to the cellar.
- Quay: with many machines the houses continue in another row instead of shrinking.
- Shorter legend under the quay.
- Clearer German texts in the menu and in the layout description.

## 4.2.0 · 2026-12-25
- Themes for the whole interface: Solarized, Gruvbox, Nord, Dracula, One and Monokai, chosen separately for dark and light mode. Output, logs and terminal follow the theme unless they have their own colours.
- Sections in Settings can be collapsed, and each device remembers which ones.
- The menu collapses with a click on the logo or on an empty part of the menu bar.
- Monitoring: icons for sorting and for the number of columns.
- Speed tests without the long descriptions; details of a measurement are in the tooltip on RTT.
- A broom instead of the bin for the cleanup tool.
- Fixed the word order in German and Spanish in lines that end with the age of a result.

## 4.1.2 · 2026-12-25
- Texts that stayed in Polish in the other languages are translated: the update window, creating a container, reattaching to a job, host options.

## 4.1.1 · 2026-12-25
- Container and host options open in their own window instead of a card in the middle of the page.
- Languages in Settings are chosen by flag; the name is in the tooltip.

## 4.1.0 · 2026-12-25
- Service addresses (Settings): Baldur opens them before and after updating a machine and tells you what stopped responding. The list with response times is in Monitoring.
- Expiring certificates: a warning on the dashboard from 21 days, and in the daily notification.
- About → Check for a new version: asks GitHub only when you click, shows what is new, downloads the package, verifies its SHA-256 and installs it after you confirm.
- New logo without Polish text, on the sign-in and About pages.

## 4.0.0 · 2026-12-25
- First public release: source code, documentation in English and Polish, automated tests and builds.
- “Report a bug” opens the form on GitHub. Baldur copies the masked report to the clipboard and puts only its version in the link; it sends nothing by itself.
- The changelog follows the interface language (Polish or English).
- On a phone, Monitoring replaces Reboots in the bottom bar; reboots are a section of Monitoring, as on a computer.
- The installer is in English; server commands follow the server's language and have English names: password, key, version, changelog, 2fa-off. The Polish names still work.
- Updated SSH library with this year's security fixes; built with Go 1.26.
