# Changelog

## 4.17.2 · 2026-12-30
### New and changed
- Docker, "Take over…": a stack from Portainer gets its own directory and is edited in Baldur from then on. The name, volumes and data stay the same. Before the change you see what will differ from now.
- Docker, "Take over…" for a container without a compose file: Baldur builds the compose file from its settings. The new container replaces the old one only when both have the same settings, and if it does not start, the old one comes back.
- Docker: a stopped container or a whole stopped stack can be removed. Volumes, data directories and compose files stay.
- Docker: the pencil next to a stack name renames the stack together with its directory. Volumes and data stay, and if the services do not start, the old name comes back.
- Job steps overlap like dominoes: the newer one on top of the older.
- Docker: when a machine lacks the docker compose command (common after Portainer), it can be installed right from the stack editor.
- Docker: machines can be collapsed. A collapsed one shows how many containers are down and how many have a newer image.
- Docker: the list loads in the background right after Baldur is opened.
### Fixes
- Downloading Docker images: one refreshed line with the number of layers instead of hundreds of "Extracting" lines.
- Changing and taking over a stack: the output is shown once, no longer repeated at the bottom of the screen.

## 4.16.3 · 2026-12-30
### New and changed
- Syslog server: Baldur collects entries from the router, switches, access points and other devices. It also understands the UniFi event format. "Logs" → "Syslog": live, with search, a device picker and a filter for warnings and errors. Off by default.
- New "Docker" screen: stacks and containers of all machines in one place, with search and filters for those that are down or have a newer image. A whole stack can be restarted, stopped and started.
- Edit docker-compose.yml and .env in the browser. Before saving you see the differences and which containers will be recreated. Baldur takes a snapshot, starts the stack and checks that the services are up. One button restores the previous files and images.
- Quayside: pointing at a house also shows the IP address of the machine.
- Machine status: symbols instead of words, in fixed columns. Debian and Ubuntu have their own signs, and PVE and PBS are no longer repeated in the tile.
- About: the changelog folds like an accordion and scrolls in its own box, while the top card shrinks to the logotype when you start reading and stays that way until its button expands it.
- Verifying many backups: one pill per machine instead of one per backup, with a backup count and a summary. Skipped backups take one line per machine in the short log.
- Backups of deleted machines: a new list on the Backups screen. A container can be restored under its old number, its backups verified, deleted one by one or all at once.
- A padlock next to every backup protects it from deletion, also by automatic pruning.
- Monitoring: sorting by name as well, and a second click reverses the order. The choice is remembered.
- Tags also for hosts outside Proxmox and for the backup server.
- New container: Baldur suggests a free number (VMID) that no old backups use either, and shows at once whether a typed number is taken. The IP address changes by itself to the first free one in the network.
- The host and container pages show in the header whether updates are waiting and whether the machine needs a restart. A new "Updates" tab has the package list and the update button.
- A temperature chart for every disk, for a day, a week and a month: "Disks", after opening a disk.
- Live Docker container logs: "Logs" next to every container, stopped ones too. The last 200, 1000 or 5000 lines, search, timestamps, copying and saving to a file.
- A host outside Proxmox can have its own name in Baldur: the pencil next to the name on its page.
- Deleting an LXC container: "Delete…" on the page of a stopped container, after typing its name. Baldur can make a last backup first; existing backups stay.
- Restoring a container from a backup: "Restore…" next to every backup. Either as a new container, off and disconnected from the network, or in place of the current one. In the second case Baldur makes a fresh backup first and will not overwrite a container that has a disk the backup does not cover. The restore finishes on the host even if the connection drops.
- A network card disconnected in Proxmox is marked on the container page and has a "Connect" button. Baldur will not connect it while another running container has the same address.
- Sign in with a fingerprint, face or device PIN (Windows Hello, Face ID, phone) instead of the password and app code, also before opening a terminal. Devices are added in Settings. It needs HTTPS and a domain name. The password keeps working.
- Monitoring in four groups: Proxmox, hosts outside Proxmox, virtual machines and LXC containers. Each can be collapsed. Hosts outside Proxmox show load, RAM and disk.
- Dashboard: clicking a host tile opens its page.
- Disks: a missing smartctl can be installed, and "Prepare host" started, right from the tab; the state is then read again by itself.
- The "Key login" window gives a ready command for servers that do not accept passwords.
- The font for the terminal and job output can be chosen in Settings: system, Fira Code, Hermit or Meslo.
- Docker image updates: Valhalla is skipped by default, like databases and Immich.
- A "Copy" button in the job output and in Logs.
- The changelog is split into new features and fixes.
- The "Birthday" setting is gone.
- A long list of services is shown in two columns.
- Host uptime keeps counting between readings, and the update button carries the machine name.

### Fixes
- Monitoring: on narrower screens the bars of hosts stuck out of the tile.
- Phone: the buttons next to a backup covered the verification result.
- New container: the tiles stand in columns, without empty spaces between them.
- New container: the address of a stopped container could be shown as free.
- A running update could be reported as interrupted while it was replacing systemd, and Baldur then allowed a second one to start. It now checks whether the job process is really alive.
- SATA disks had no reading on machines with newer smartctl (7.5). USB disks are labelled USB, wear is also read from Transcend disks, and an implausible amount of written data is hidden.
- The host page showed "undefined" and "up to date" when the last check had failed.
- After a restart of the backup server the charts showed negative speeds and a false drop in storage usage.
- "Add names" on the Backups screen ended with an error.
- The (i) icon next to collapsed sections no longer lies on its side.
- Full-screen job output made the page longer instead of scrolling, so you had to look for the end yourself.
- Logs: a machine entered by IP address had a cut-off address in the filter.
- The "Docker" list left out containers without a healthcheck, stopped ones too.
- An image built locally is no longer reported as not checked.

## 4.12.5 · 2026-12-28
### New and changed
- Docker: containers can be started, restarted and stopped from the machine page. Baldur checks that the container really came up, and shows the last line of its log if it did not.
- Quayside: all houses stand in one row as long as they fit. Another row only appears on a narrower screen or with many machines, and then the rows are evenly filled. The host house is smaller.
- A backup started from the machine page shows a percentage and a progress bar, and can be stopped.
- "Tasks" on the machine page: click a row to open its log.
- Monitoring: a stopped machine can be opened and started. Restarting the Proxmox host is on its own page, and "Restarts" only shows up when something is waiting for one.
- The machine page shows the IP address, VLAN, gateway, bridge and MAC of every network card, also with DHCP. A click on the address copies it.
- Host page, "Network": for every physical card and bridge you can see which machines use it, with VLAN, address and MAC, plus link speed and unused cards.
- Monitoring: "Service addresses" moved to the very bottom and can be collapsed.
- Machine, host and backup server pages redone: a strip of charts (a click enlarges one) and one panel with tabs. A red dot on a tab means something needs attention.
- The backup server has its own charts: CPU, memory, network, disk, load and storage usage.
- Disk health (S.M.A.R.T.) on the Proxmox host, the backup server and other physical machines: temperature, wear, power-on time, bad sectors. You get a notification when a disk gets worse. On hosts where Baldur does not log in as root, run "Prepare host" once more.
- Docker images can be updated from Baldur: first a snapshot or a backup, then the new image and a check that the service came up. The service window can do it too. Databases and Immich are skipped by default, and containers without a compose file are left alone.
- File upload: drop a file on a machine or use "Upload file" on its page. Baldur asks before overwriting, and an interrupted upload leaves nothing behind.
- Tags: a click on the machine page changes the name and color, "+" adds another one. Colors are shared with Proxmox.
- Backups: "Verify unchecked" for all containers at once.
- New container: recipes for Immich, Jellyfin, MeTube, qBittorrent, iVentoy and Uptime Kuma; entering a VLAN ID fills in the address and gateway.
- The output window has a grip for changing its height; a double-click restores the default.
- Menu: Backups come before Network.
- One output window for everything: tasks of Proxmox and the backup server now open at the bottom, just like updates, with a pill for every backup or machine, a readable summary of the steps and the full original log. Two jobs at once get tabs. Verification, synchronization and clean-up on the backup server can be stopped from there.
- "Log" button on the dashboard: brings back the output of the last job after it closed, also after a Baldur restart.
- Docker containers and services: an expanded machine in Monitoring and the machine page show what runs there, with ports and the addresses from "Service addresses". Stopped containers come first. Read only when a machine is opened.
- Terminal: "Tools" checks which handy programs are missing on the machine and installs the ticked ones, without recommended packages and only if apt would not remove anything.
- Quay: can be collapsed to a narrow strip; the legend moved to (i); a click on the switch turns the moving dots off and on.
- The back button is just an arrow.
- Phone: Terminal, Disk, Speed and Options fit in one row on the machine page.

### Fixes
- Backups from jobs created in Baldur had no machine name. New jobs now store it, and "Add names" on the Backups screen adds it to existing ones.
- iPad: the page no longer slides under the menu, and the houses on the Quayside are no longer cut off.
- A machine that was off during the check is no longer shown as up to date. It can be started from the expanded row, and once running it is shown as waiting for a check.
- A running backup and other Proxmox tasks come back after the page is reloaded. While a backup runs, the power buttons of that machine are locked, also when the backup was started elsewhere.
- A backup still being written is marked as running and cannot be deleted or verified. An interrupted one is marked as incomplete.
- Phone: the job panel sits above the bottom menu and no longer hides the end of the log, the pills show machine names, and Dashboard rows are lower and open the machine page.
- Tags: while a backup runs, Baldur says so at once instead of showing a Proxmox error.
- iPad and other tablets: the page fits the browser window, tables and headers are no longer cut off, and the menu starts collapsed.
- "Stop" on backup server tasks now really stops them.

## 4.10.2 · 2026-12-26
### New and changed
- Checking for updates is much faster: three containers at a time and a single entry into each container instead of several. Updates and tools start sooner too.
- The queue lists all machines from the start.

### Fixes
- Snapshots: buttons stay in one row next to a longer description.
- Updating a container whose disk is on a storage without snapshots (directory, NFS): Baldur no longer tries to take one or shows a warning, it just notes it in the job output.

## 4.10.0 · 2026-12-26
### New and changed
- Host page: storages moved below the charts and show usage over the chosen period (up to a year back). A click opens a large chart with the containers that grew in that time. "Information" sits next to the recent tasks.
- Host disk: a tile for the LVM-thin pool (e.g. local-lvm) that opens a map of machine disks: used and allocated space, space taken by snapshots, and disks left without a machine.
- Tools: "Reclaim space" returns space left by deleted files in containers to the host (pct fstrim). It first shows how much can be reclaimed and at the end how much was really gained.
- Service window: at chosen times Baldur updates the selected containers and other hosts on its own and sends a report in the morning. It never touches the Proxmox VE host or the backup server, never restarts anything, and skips machines where the update would remove packages.
- Newer Docker images: when checking for updates, Baldur asks the registries whether there is a newer image under the same tag and shows the command to get it. It downloads nothing itself; this can be turned off in Settings.
- New container from a recipe: Pocket ID, Stirling-PDF, Karakeep and Syncthing. ntfy now has its sign-in button.
- Job output: machines always in one row, finished ones overlap and spread apart under the cursor. "Summary" shows the steps of the whole job without apt lines.
- Disk and backup sizes use powers of 1000, like the Proxmox storage view.
- Machine page: "Shut down" is red, "Restart" violet, "Stop" purple; all buttons react more clearly to the cursor.
- Recent tasks: readable names also for file upload and for creating, removing and restoring a machine.

### Fixes
- Disk map: narrow tiles no longer overlap, the tooltip appears at once, the disk tiles show current usage, and an outdated map says so.
- Turning off backup notifications is now remembered after a Baldur restart.
- Phone: every screen and window reviewed. Recent tasks, backups, backup server and packages no longer scramble or get cut off, form fields fit their cards, and buttons are within reach.
- Backups on narrower computer screens: "Back up" and "Log" are no longer cut off.

## 4.8.1 · 2026-12-26
### New and changed
- New container: VLAN ID, tags, DNS servers and search domain, start order, turning off the Proxmox firewall on the card, and a second network card.
- Backups: only backups that are unverified or failed can be verified; "Verify unverified" does it for the whole machine at once.
- Job output: the switches above the log are remembered, following no longer turns itself off when lines come fast, and "Full output" is now called "All machines".
- Container options: VLAN ID for every network card.
- Snapshots from before an update: the last 3 per container are kept, for up to 5 days (previously only the newest). "Roll back to…" is in the machine details on the dashboard and in the window of a finished update.
- Before an update you can see which services use the files being replaced and whether a machine restart is advisable afterwards.
- A notification and a "Need attention" entry when a machine's backup is more than 12 hours behind schedule.
- Backup server: "Edit…" changes the schedule of sync, verification, pruning and garbage collection, or turns it off.

### Fixes
- Disk map: the local part of a backup datastore (S3 too) counts as backups, not as cache.
- Backup verification and "Run" on backup server jobs show the log of the started task (it used to fail with "the backup server did not report the task status").

## 4.7.4 · 2026-12-26
### New and changed
- Machine tags in the Proxmox colors, visible right away in Monitoring and in the machine page header.
- Backups: clicking a machine expands the list of its backups, with verifying and deleting.
- Machine page: verifying and deleting backups and deleting snapshots are now icons (deleting in red); shorter "verified" and "protected" marks.
- Network: Internet latency chart (hour, day, week) with outages marked. The host pings once a minute.
- New container from a recipe: ntfy, Paperless-ngx, Forgejo, Healthchecks, changedetection.io or just Docker. Baldur creates the container, installs the service, checks that it responds and shows the address with the password. The commands can be viewed before starting.
- The ntfy recipe can set up the Baldur notification channel right away (a separate account that can only send).
- Backups: a list of the items behind the counter in the menu, with a "Seen" button; backup server schedules described in words.
- Machine page: "Verify" next to each backup checks it on the backup server.
- Container options: address, gateway and bridge for further network interfaces too (net1 and up), with a warning when more than one interface has a gateway.
- Terminal: the right button on a selection copies and clears it, and pastes only when nothing is selected.
- Backup server: when a datastore on a network share loses its lock file (ESTALE) and every backup ends with “connection reset”, Baldur says so plainly, counts it among the things that need attention and in notifications, and offers a “Reload the backup service” button.
- Machine card: every backup has a “Delete” button with a confirmation (date and size). Backups marked as protected in Proxmox cannot be deleted.
- Terminal: a mouse selection goes straight to the clipboard, the right button pastes when nothing is selected, and the header has a “Copy” button (the selection or the whole terminal).
- Backups → Backup server: every job has a “Start” button. Verification, sync, removal of old backups and freeing space can be run on demand, and the log opens right away.
- Quayside: houses are about a third smaller, so they no longer stand crammed together on Full HD and 2K screens.
- Themes: there are now as many light ones as dark ones. Latte, Nord Light, Forest Light (greenish) and Tokyo Light (dimmed, for overcast days) were added, and the yellow Gruvbox Light is gone. Whoever used it goes back to the Baldur light theme.
- Monitoring: layout buttons in the order Tiles, 4×, 3×, 2×, Rows.
- Backups: a new “Backup server” tab with the state of Proxmox Backup Server: sync, verification, removal of old backups, freeing space, datastores with a space forecast, recent tasks with logs and the certificate expiry date. Over the same SSH as updates.
- Backups: a running backup has the same progress window as an update: machines one by one, live output, collapsing to a one-line bar and full screen. The window also appears for a backup started by Proxmox on schedule.
- Backups: a running backup can be stopped (after confirmation), and “Run now” and “Back up” wait until it finishes.
- Backups: jobs can be created and deleted. Deleting a job does not touch the backups it has already made.
- Notifications: a failed backup, a machine in no job, a failed backup server job, an expiring certificate or the backup server running out of space. Baldur checks this every half hour, reports the same thing once and reminds after three days. The switch is in Settings.
- “Backups” in the menu has a counter of things that need attention.
- A read-only account no longer sees service addresses (domains), only their number and state. It sees the “Backup server” tab without logs and error details.
- Backups: the Proxmox schedule reads like plain language, e.g. “1., 3. Tuesday of the month 07:05” instead of “tue *-*-1..7,15..21 07:05:00”. Editing gained “Days of the month” and “Weeks of the month”.
- New Backups screen: backup jobs from Proxmox, the last backup of every machine and recent runs. It warns when a backup is overdue or a machine is in no job.
- Backups: recent runs have column headers and a Log button, live for a running backup.
- A backup job can be edited (when, which machines, storage, how many to keep), enabled, disabled and run on demand.
- Dashboard: an expanded row shows the container's Proxmox tags, and the “Last apt” header sits above its column.
- Hints are tucked into (i) icons: a bubble on hover, on a phone on tap. Warnings and status stay visible.
- Tools: the dry run and run buttons are in the header of the Machines card.
- The new container form opens several times faster: Baldur asks Proxmox for everything at once instead of one by one.
- Logs fill the whole window height: the list and the log text scroll separately, and the log header with its filters stays in place.
- Logs: the list is grouped by day, every other row is darker, and all entries now have a translated name.
- About: both cards have the same width and are centred.
- Theme switch in the menu: Light first, then Dark.
- Footer at the bottom of the screens and on the sign-in page.

### Fixes
- The backup window in full screen is no longer cut off on the left and right in the compact layout.
- Host card: the “Backup jobs” table shows the schedule in plain language, machine names instead of numbers and a readable retention (previously “[object Object]”).
- Machine card: when Proxmox does not allow a snapshot of the machine, Baldur says so right away instead of showing a button that ends in an error.
- Quayside: on very wide screens the line from the pole no longer ends in mid-air; it runs along further poles to the edge.
- Monitoring, Rows layout: when a machine lacks a chart (e.g. the disk of a virtual machine), the others share its space.
- Backups: a run of a machine that no longer exists is marked “deleted”, and a stopped backup does not count as an error.
- Backups: “Run now” also works with a token without the Datastore.Allocate right on the storage. The backup then starts without removing old backups, and Baldur says so.
- Backups: “overdue” follows the machine's schedule (a fortnightly job is not flagged after 36 h), and an unfinished backup does not count as the last one.
- Job in full screen: the current step pill is above the machine list and no longer shifts the screen.
- The check progress bar no longer jumps to 100% and back, and has the same colour in the small window and in full screen.
- Network: opening “Previous” in one card no longer stretches the other one.
- The black frame no longer stays on a menu item or on “Previous” after a mouse click. It appears only when moving with the Tab key.

## 4.4.0 · 2026-12-25
### New and changed
- Read-only accounts: Settings → Access → Read-only accounts. They see the dashboard with the quay, monitoring with charts, the package list, the history and the speed test results.
- Such an account cannot run or change anything, and does not see logs, keys or SSH addresses. The server enforces this, not just the page.
- Every account has its own password and can turn on its own app code. A new password or deleting the account signs its devices out at once.

### Fixes
- Password and code fields no longer clear themselves when the machine status refreshes while you are typing.

## 4.3.4 · 2026-12-25
### New and changed
- Changing the period on the machine page loads only the charts. They no longer wait for the list of backups, the previous charts stay visible meanwhile, and a period you have already seen opens at once.
- Container and host options open much faster: with an API token they are read straight from the Proxmox API, without one the queries run in parallel.
- Speed test of a machine's Internet connection on the machine page, in its own window.
- Quay: the flag on the host house shows its state: green for fine, yellow for pending updates or a restart, red when the host does not respond or the last check failed.
- Quay: a retro LCD on the switch cabinet shows the ping from the host to the Internet.
- "Open in Proxmox" in the options window opens the Proxmox panel on that machine.
- The Packages, Security and Pending restart tiles can be clicked when they are not zero.
- Quay: the Proxmox Backup Server cellar is now the stone base of the host house; its lit windows show used backup space, and all labels are on one line.
- Quay: the moon, in its current phase, also shows through on cloudy and snowy nights.

### Fixes
- Container options open for machines with a multi-line note, and the bridge list is no longer empty.

## 4.3.0 · 2026-12-25
### New and changed
- Quay: the Proxmox VE host has its own house, the largest one, with a cellar for Proxmox Backup Server. Chests on the shelf show used backup space.
- Quay: a switch cabinet with one LED per machine and a WAN line; dots on the wires show traffic of the host's network card.
- Quay: during a backup, parcels travel from the machine to the cellar.
- Quay: with many machines the houses continue in another row instead of shrinking.
- Shorter legend under the quay.
- Clearer German texts in the menu and in the layout description.

## 4.2.0 · 2026-12-25
### New and changed
- Themes for the whole interface: Solarized, Gruvbox, Nord, Dracula, One and Monokai, chosen separately for dark and light mode. Output, logs and terminal follow the theme unless they have their own colours.
- Sections in Settings can be collapsed, and each device remembers which ones.
- The menu collapses with a click on the logo or on an empty part of the menu bar.
- Monitoring: icons for sorting and for the number of columns.
- Speed tests without the long descriptions; details of a measurement are in the tooltip on RTT.
- A broom instead of the bin for the cleanup tool.

### Fixes
- Fixed the word order in German and Spanish in lines that end with the age of a result.

## 4.1.2 · 2026-12-25
### Fixes
- Texts that stayed in Polish in the other languages are translated: the update window, creating a container, reattaching to a job, host options.

## 4.1.1 · 2026-12-25
### New and changed
- Container and host options open in their own window instead of a card in the middle of the page.
- Languages in Settings are chosen by flag; the name is in the tooltip.

## 4.1.0 · 2026-12-25
### New and changed
- Service addresses (Settings): Baldur opens them before and after updating a machine and tells you what stopped responding. The list with response times is in Monitoring.
- Expiring certificates: a warning on the dashboard from 21 days, and in the daily notification.
- About → Check for a new version: asks GitHub only when you click, shows what is new, downloads the package, verifies its SHA-256 and installs it after you confirm.
- New logo without Polish text, on the sign-in and About pages.

## 4.0.0 · 2026-12-25
### New and changed
- First public release: source code, documentation in English and Polish, automated tests and builds.
- “Report a bug” opens the form on GitHub. Baldur copies the masked report to the clipboard and puts only its version in the link; it sends nothing by itself.
- The changelog follows the interface language (Polish or English).
- On a phone, Monitoring replaces Reboots in the bottom bar; reboots are a section of Monitoring, as on a computer.
- The installer is in English; server commands follow the server's language and have English names: password, key, version, changelog, 2fa-off. The Polish names still work.
- Updated SSH library with this year's security fixes; built with Go 1.26.
