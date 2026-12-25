# Changelog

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
