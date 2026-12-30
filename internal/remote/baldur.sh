#!/bin/bash
# Baldur – część serwerowa. Wysyłana przez baldur.exe do /root/.baldur/baldur.sh na PVE i PBS.
#   baldur.sh list                         – (PVE) kontenery i maszyny wirtualne
#   baldur.sh run check|upgrade CEL…        – CEL: self | ct:ID   (upgrade to osobne zadanie na tej maszynie: jednostka
#                                            systemd „baldur-CEL”, log i kod wyjścia w /var/log/baldur; przeżywa zerwanie SSH)
#   baldur.sh attach ID [OD_LINII]          – podpięcie do zadania (trwającego albo zakończonego): cały przebieg od danej linii
#   baldur.sh running CEL                   – czy na tej maszynie trwa zadanie ("@= job ID")
#   baldur.sh run plan|install CEL…         – wybrane pakiety (PKGS="a b c"): plan na sucho / instalacja
#   baldur.sh run toolplan|tool CEL…        – narzędzie (TOOL=autoremove|clean|fix|journal|trim|progs|compose): plan na sucho / wykonanie
#   baldur.sh work check|upgrade|plan|install|toolplan|tool – sama ta maszyna (też wewnątrz kontenera)
#   baldur.sh reboot ct:ID                 – restart kontenera
#   baldur.sh snapclean                    – (PVE) usuwa snapshoty Baldura starsze niż 5 dni i ponad 3 na kontener
# Protokół: "@# id nazwa" maszyna, "@@ tekst" krok, "@= klucz wartość", "@p pakiet stara nowa",
#           "@r pakiet|wersja" pakiet, który aktualizacja usunie, "@n usługa" usługa używająca aktualizowanych plików, "@! błąd", "@: log", "@end kod"
SELF="$(readlink -f "$0")"
SNAP="${SNAP:-1}"
AUTOREMOVE="${AUTOREMOVE:-1}"

# tool_work – narzędzia serwisowe: najpierw plan (nic nie zmienia), potem wykonanie
tool_work() {
	local phase="$1" APT=(apt-get) root=1 out n
	export DEBIAN_FRONTEND=noninteractive LC_ALL=C
	local opt=(-y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold)
	echo "@= hostname $(hostname)"
	[ -r /etc/os-release ] && echo "@= os $(. /etc/os-release; echo "$PRETTY_NAME")"
	if [ "$(id -u)" != 0 ]; then
		root=0
		if sudo -n /usr/bin/apt-get --version >/dev/null 2>&1; then
			APT=(sudo -n /usr/bin/apt-get)
		elif [ "$TOOL" != journal ]; then
			echo "@! $(id -un) nie może uruchomić apt-get bez hasła – w Baldurze: Ustawienia → Przygotuj host"
			return 3
		fi
	fi
	case "$TOOL" in
	trim) # fstrim robi host (trim_ct), wewnątrz maszyny nie ma czego uruchomić
		echo "@= skipped tylko kontenery"
		return 0
		;;
	autoremove)
		out="$(apt-get -s -o Debug::NoLocking=1 autoremove --purge 2>&1)"
		printf '%s\n' "$out" | sed -nE 's/^(Remv|Purg) ([^ ]+) \[([^]]*)\].*/@p \2|\3||usunięcie/p'
		n=$(printf '%s\n' "$out" | grep -cE '^(Remv|Purg) ')
		echo "@= count $n"
		printf '%s\n' "$out" | sed -nE 's/^After this operation, (.*) disk space will be freed\./@= note zwolni \1/p'
		[ "$n" = 0 ] && echo "@= note nic do usunięcia ✓"
		if [ "$phase" = tool ] && [ "$n" -gt 0 ]; then
			echo "@@ Usuwanie $n niepotrzebnych pakietów (apt-get autoremove --purge)"
			"${APT[@]}" "${opt[@]}" autoremove --purge 2>&1 | sed -u 's/^/@: /'
			echo "@= upgraded $n"
			echo "@= note gotowe – usunięto $n"
		fi
		;;
	clean)
		n=$(du -sb /var/cache/apt/archives 2>/dev/null | awk '{print $1}')
		echo "@= free ${n:-0}"
		if [ "$phase" = tool ]; then
			echo "@@ Czyszczenie pobranych paczek (apt-get clean)"
			"${APT[@]}" clean 2>&1 | sed -u 's/^/@: /'
			echo "@: zwolniono $(( ${n:-0} / 1048576 )) MB"
			echo "@= note gotowe – zwolniono $(( ${n:-0} / 1048576 )) MB"
		fi
		;;
	fix)
		out="$(dpkg --audit 2>&1)"
		[ -n "$out" ] && printf '%s\n' "$out" | head -20 | sed 's/^/@w /'
		sim="$(apt-get -s -o Debug::NoLocking=1 -f install 2>&1)"
		printf '%s\n' "$sim" | grep '^Inst ' | sed -E 's/^Inst ([^ ]+) (\[([^]]*)\] )?\(([^ ]+) ?([^[)]*).*/@p \1|\3|\4|\5/'
		printf '%s\n' "$sim" | sed -nE 's/^(Remv|Purg) ([^ ]+) \[([^]]*)\].*/@p \2|\3||usunięcie/p'
		printf '%s\n' "$sim" | grep '^E: ' | head -3 | sed 's/^/@w /'
		n=$(printf '%s\n' "$sim" | grep -cE '^(Inst|Remv|Purg) ')
		echo "@= count $n"
		if [ -z "$out" ] && [ "$n" = 0 ] && ! printf '%s\n' "$sim" | grep -q '^E: '; then
			echo "@= note nic do naprawy ✓"
		fi
		if [ "$phase" = tool ]; then
			if [ $root = 1 ]; then
				echo "@@ Dokończenie przerwanych instalacji (dpkg --configure -a)"
				dpkg --configure -a 2>&1 | sed -u 's/^/@: /'
			else
				echo "@w dpkg --configure -a wymaga roota – robię tylko apt-get -f install"
			fi
			echo "@@ Naprawa zależności (apt-get -f install)"
			if ! "${APT[@]}" "${opt[@]}" -f install 2>&1 | sed -u 's/^/@: /'; then
				echo "@! apt-get -f install nie powiódł się"
				return 1
			fi
			echo "@= note gotowe"
		fi
		;;
	journal)
		if [ $root = 0 ] || ! command -v journalctl >/dev/null 2>&1; then
			echo "@= skipped wymaga roota i systemd"
			return 0
		fi
		out="$(journalctl --disk-usage 2>/dev/null | sed -nE 's/.* take up ([^ ]+) .*/\1/p')"
		echo "@= note dziennik zajmuje ${out:-?}"
		if [ "$phase" = tool ]; then
			echo "@@ Przycinanie dziennika do 200 MB (journalctl --vacuum-size=200M)"
			journalctl --vacuum-size=200M 2>&1 | sed -u 's/^/@: /'
			out="$(journalctl --disk-usage 2>/dev/null | sed -nE 's/.* take up ([^ ]+) .*/\1/p')"
			echo "@: teraz: $out"
			echo "@= note gotowe – dziennik zajmuje ${out:-?}"
		fi
		;;
	ohmyzsh)
		omz_work "$phase" "$root" || return $?
		;;
	progs)
		progs_work "$phase" || return $?
		;;
	compose)
		compose_work "$phase" "$root" || return $?
		;;
	*)
		echo "@! nieznane narzędzie: $TOOL"
		return 2
		;;
	esac
	return 0
}

# progs_work – brakujące programy (PKGS) bez pakietów zalecanych i bez pytań; APT i opt daje tool_work.
# Gdyby apt chciał przy tym coś usunąć, nic nie robi. Czego nie ma w repozytorium, to tylko zaznacza.
progs_work() {
	local phase="$1" p sim rem err n want=()
	case "$PKGS" in
	'' | *[!a-z0-9+.:\ -]*)
		echo "@! zła lista pakietów"
		return 2
		;;
	esac
	if [ "$phase" = tool ]; then
		echo "@@ Odświeżanie list pakietów (apt-get update)"
		"${APT[@]}" update </dev/null 2>&1 | sed -u 's/^/@: /'
	fi
	for p in $PKGS; do
		if [ -n "$(apt-cache policy "$p" 2>/dev/null | sed -nE 's/^ *Candidate: ([^(].*)/\1/p')" ]; then
			want+=("$p")
		else
			echo "@w $p: nie ma w repozytorium tej maszyny"
		fi
	done
	if [ ${#want[@]} = 0 ]; then
		echo "@= note nic do zainstalowania"
		return 0
	fi
	sim="$(apt-get -s -o Debug::NoLocking=1 --no-install-recommends install "${want[@]}" 2>&1)"
	printf '%s\n' "$sim" | grep '^Inst ' | sed -E 's/^Inst ([^ ]+) (\[([^]]*)\] )?\(([^ ]+) ?([^[)]*).*/@p \1|\3|\4|\5/'
	n=$(printf '%s\n' "$sim" | grep -c '^Inst ')
	echo "@= count $n"
	rem="$(printf '%s\n' "$sim" | sed -nE 's/^(Remv|Purg) ([^ ]+).*/\2/p' | sort -u | paste -sd' ' -)"
	if [ -n "$rem" ]; then
		echo "@! apt usunąłby przy tym: $rem – nic nie zmieniam"
		return 1
	fi
	err="$(printf '%s\n' "$sim" | sed -n 's/^E: /@! E: /p')"
	if [ -n "$err" ]; then
		printf '%s\n' "$err" | sed -n 1,3p
		return 1
	fi
	[ "$phase" = tool ] || return 0
	echo "@@ Instalacja: ${want[*]}"
	if ! (
		set -o pipefail
		"${APT[@]}" "${opt[@]}" --no-install-recommends install "${want[@]}" </dev/null 2>&1 | sed -u 's/^/@: /'
	); then
		echo "@! apt-get install nie powiódł się"
		return 1
	fi
	echo "@= upgraded $n"
	echo "@= note zainstalowane: ${want[*]}"
	return 0
}

# compose_work – polecenie „docker compose” (np. tam, gdzie stackami zarządzał Portainer, bo on ma własne).
# Najpierw pakiet z repozytorium tej maszyny; dopiero gdy go nie ma – plik z wydań Dockera, z sumą kontrolną.
# Kontenerów ani samego Dockera nie rusza.
compose_work() {
	local phase="$1" root="$2" p v arch dir=/usr/local/lib/docker/cli-plugins tmp rel
	if ! command -v docker >/dev/null 2>&1; then
		echo "@! na tej maszynie nie ma Dockera"
		return 1
	fi
	if docker compose version >/dev/null 2>&1; then
		echo "@= note docker compose już jest"
		return 0
	fi
	if [ "$phase" = tool ]; then
		echo "@@ Odświeżanie list pakietów (apt-get update)"
		"${APT[@]}" update </dev/null 2>&1 | sed -u 's/^/@: /'
	fi
	for p in docker-compose-plugin docker-compose-v2 docker-compose; do
		v="$(apt-cache policy "$p" 2>/dev/null | sed -nE 's/^ *Candidate: ([^(].*)/\1/p')"
		[ -n "$v" ] || continue
		dpkg --compare-versions "$v" ge 2 || continue # 1.x to stary, osobny program
		PKGS="$p"
		progs_work plan || return $?
		[ "$phase" = tool ] || return 0
		echo "@@ Instalacja: $p"
		if ! (
			set -o pipefail
			"${APT[@]}" "${opt[@]}" --no-install-recommends install "$p" </dev/null 2>&1 | sed -u 's/^/@: /'
		); then
			echo "@! apt-get install nie powiódł się"
			return 1
		fi
		docker compose version >/dev/null 2>&1 && {
			echo "@= note zainstalowane: $p"
			return 0
		}
	done
	[ "$phase" = tool ] || return 0
	if [ "$root" = 0 ]; then
		echo "@! w repozytorium nie ma docker compose, a zapis pliku wymaga roota"
		return 1
	fi
	case "$(uname -m)" in
	x86_64) arch=x86_64 ;;
	aarch64) arch=aarch64 ;;
	armv7l) arch=armv7 ;;
	*)
		echo "@! w repozytorium nie ma docker compose dla tej maszyny"
		return 1
		;;
	esac
	tmp="$(mktemp -d)" || return 1
	# najnowsze wydanie; starszy Docker może z nim nie rozmawiać, wtedy ostatnie z serii 2
	for rel in latest/download download/v2.40.3; do
		echo "@@ Pobieranie docker compose z github.com/docker/compose"
		if ! compose_get "https://github.com/docker/compose/releases/$rel/docker-compose-linux-$arch" "$tmp/c" ||
			! compose_get "https://github.com/docker/compose/releases/$rel/docker-compose-linux-$arch.sha256" "$tmp/s"; then
			echo "@w pobieranie nie powiodło się"
			continue
		fi
		if [ "$(sha256sum "$tmp/c" | cut -d' ' -f1)" != "$(cut -d' ' -f1 "$tmp/s")" ]; then
			echo "@w suma kontrolna się nie zgadza"
			continue
		fi
		mkdir -p "$dir" && install -m 755 "$tmp/c" "$dir/docker-compose"
		if docker compose ls >/dev/null 2>&1; then
			rm -rf "$tmp"
			echo "@: $(docker compose version 2>/dev/null)"
			echo "@= note zainstalowane: docker compose"
			return 0
		fi
		rm -f "$dir/docker-compose"
	done
	rm -rf "$tmp"
	echo "@! nie udało się zainstalować docker compose"
	return 1
}
compose_get() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 2 -m 300 -o "$2" "$1" 2>&1 | sed 's/^/@: /'
	elif command -v wget >/dev/null 2>&1; then
		wget -q -T 60 -O "$2" "$1" 2>&1 | sed 's/^/@: /'
	else
		echo "@w brak curl i wget"
	fi
	[ -s "$2" ]
}

# omz_work – Oh My Zsh z motywem powerlevel10k dla użytkownika, którym Baldur się łączy (w kontenerach: root).
# Bez skryptów z sieci – klony repozytoriów i szablon .zshrc, jak robi oficjalny instalator.
# Ustawienia promptu (~/.p10k.zsh): z P10K (gzip+base64, Baldur bierze je z kontenera, który już je ma),
# a bez tego – gotowy wzór „rainbow” z powerlevel10k. Istniejącego ~/.p10k.zsh nie nadpisuje.
omz_work() {
	local phase="$1" root="$2" u home omz sim n=0 zsh have=1 p10k
	u="$(id -un)"
	home="$(getent passwd "$u" | cut -d: -f6)"
	home="${home:-/root}"
	omz="$home/.oh-my-zsh"
	p10k="$omz/custom/themes/powerlevel10k"
	sim="$(apt-get -s -o Debug::NoLocking=1 install zsh git ca-certificates 2>&1)"
	printf '%s\n' "$sim" | grep '^Inst ' | sed -E 's/^Inst ([^ ]+) (\[([^]]*)\] )?\(([^ ]+) ?([^[)]*).*/@p \1|\3|\4|\5/'
	n=$(printf '%s\n' "$sim" | grep -c '^Inst ')
	[ -d "$omz/.git" ] || have=0
	[ -d "$omz/custom/plugins/zsh-autosuggestions" ] && [ -d "$omz/custom/plugins/zsh-syntax-highlighting" ] || have=0
	[ -d "$p10k/.git" ] && [ -s "$home/.p10k.zsh" ] && grep -q '^ZSH_THEME="powerlevel10k/powerlevel10k"' "$home/.zshrc" 2>/dev/null || have=0
	zsh="$(command -v zsh || true)"
	[ -n "$zsh" ] && [ "$(getent passwd "$u" | cut -d: -f7)" = "$zsh" ] || have=0
	if [ $have = 1 ] && [ "$n" = 0 ]; then
		echo "@= count 0"
		echo "@= note już jest ✓ (z powerlevel10k)"
	else
		echo "@= count 1"
		if [ -d "$omz/.git" ]; then echo "@= note Oh My Zsh jest – uzupełni powerlevel10k, wtyczki i powłokę ($u)"; else echo "@= note zainstaluje Oh My Zsh z powerlevel10k dla $u"; fi
	fi
	[ "$phase" = tool ] || return 0
	[ $have = 1 ] && [ "$n" = 0 ] && return 0
	echo "@@ Instalacja zsh i git"
	if ! command -v zsh >/dev/null 2>&1 || ! command -v git >/dev/null 2>&1; then
		"${APT[@]}" update -q 2>&1 | sed -u 's/^/@: /'
		"${APT[@]}" "${opt[@]}" install zsh git ca-certificates 2>&1 | sed -u 's/^/@: /'
	fi
	zsh="$(command -v zsh || true)"
	if [ -z "$zsh" ] || ! command -v git >/dev/null 2>&1; then
		echo "@! nie udało się zainstalować zsh i git"
		return 1
	fi
	echo "@@ Oh My Zsh ($omz)"
	if [ -d "$omz/.git" ]; then
		git -C "$omz" pull --ff-only -q 2>&1 | sed -u 's/^/@: /'
	elif ! git clone -q --depth=1 https://github.com/ohmyzsh/ohmyzsh.git "$omz" 2>&1 | sed -u 's/^/@: /' || [ ! -d "$omz/.git" ]; then
		echo "@! nie udało się pobrać Oh My Zsh z github.com (czy maszyna ma dostęp do internetu?)"
		return 1
	fi
	for p in zsh-autosuggestions zsh-syntax-highlighting; do
		[ -d "$omz/custom/plugins/$p" ] || git clone -q --depth=1 "https://github.com/zsh-users/$p" "$omz/custom/plugins/$p" 2>&1 | sed -u 's/^/@: /'
	done
	echo "@@ powerlevel10k"
	if [ -d "$p10k/.git" ]; then
		git -C "$p10k" pull --ff-only -q 2>&1 | sed -u 's/^/@: /'
	elif ! git clone -q --depth=1 https://github.com/romkatv/powerlevel10k.git "$p10k" 2>&1 | sed -u 's/^/@: /' || [ ! -d "$p10k/.git" ]; then
		echo "@! nie udało się pobrać powerlevel10k z github.com"
		return 1
	fi
	if [ -s "$home/.p10k.zsh" ]; then
		echo "@: ~/.p10k.zsh już jest – zostaje"
	elif [ -n "${P10K:-}" ] && printf '%s' "$P10K" | base64 -d 2>/dev/null | gzip -dc > "$home/.p10k.zsh.$$" 2>/dev/null && [ -s "$home/.p10k.zsh.$$" ]; then
		mv -f "$home/.p10k.zsh.$$" "$home/.p10k.zsh"
		echo "@: ~/.p10k.zsh – te same ustawienia co na wzorcowej maszynie"
	else
		rm -f "$home/.p10k.zsh.$$"
		cp "$p10k/config/p10k-rainbow.zsh" "$home/.p10k.zsh"
		echo "@: ~/.p10k.zsh – gotowy wzór „rainbow” z powerlevel10k"
	fi
	if [ -f "$home/.zshrc" ]; then
		if grep -q '^ZSH_THEME=' "$home/.zshrc"; then
			if ! grep -q '^ZSH_THEME="powerlevel10k/powerlevel10k"' "$home/.zshrc"; then
				[ -f "$home/.zshrc.przed-baldurem" ] || cp "$home/.zshrc" "$home/.zshrc.przed-baldurem"
				sed -i 's|^ZSH_THEME=.*|ZSH_THEME="powerlevel10k/powerlevel10k"|' "$home/.zshrc"
				echo "@: ~/.zshrc: motyw powerlevel10k (poprzedni plik: ~/.zshrc.przed-baldurem)"
			fi
		else
			echo "@w ~/.zshrc nie jest od Oh My Zsh (brak ZSH_THEME) – motywu nie zmieniam"
		fi
	else
		sed -e "s|^export ZSH=.*|export ZSH=\"$omz\"|" -e 's/^plugins=(git)$/plugins=(git zsh-autosuggestions zsh-syntax-highlighting)/' \
			-e 's|^ZSH_THEME=.*|ZSH_THEME="powerlevel10k/powerlevel10k"|' \
			"$omz/templates/zshrc.zsh-template" > "$home/.zshrc"
		echo "@: utworzono ~/.zshrc (powerlevel10k, wtyczki: git, podpowiedzi, kolorowanie)"
	fi
	grep -q 'p10k.zsh' "$home/.zshrc" || printf '\n# powerlevel10k (Baldur)\n[[ ! -f ~/.p10k.zsh ]] || source ~/.p10k.zsh\n' >> "$home/.zshrc"
	if [ "$root" = 1 ]; then
		chsh -s "$zsh" "$u" && echo "@: domyślna powłoka $u: $zsh"
	else
		echo "@w zmień powłokę sam (wymaga hasła): chsh -s $zsh"
	fi
	echo "@= upgraded 1"
	echo "@= note gotowe"
}

# removals – z symulacji apt: pakiety, które operacja usunie ("nazwa|wersja", po jednym w linii)
removals() { sed -nE 's/^(Remv|Purg) ([^ ]+) \[([^]]*)\].*/\2|\3/p' | sort -u; }

# guard_meta – 0 (i komunikat), gdy wśród usuwanych jest metapakiet Proxmoxa: taka aktualizacja rozbiera hosta
guard_meta() {
	local bad
	bad="$(printf '%s\n' "$1" | cut -d'|' -f1 | sed 's/:.*//' | grep -xE 'proxmox-ve|proxmox-backup-server' | tr '\n' ' ')"
	[ -n "$bad" ] || return 1
	echo "@! aktualizacja usunęłaby ${bad% } – przerwane, nic nie zmieniono. Zwykle to źle ustawione repozytoria (brak repozytorium Proxmoxa albo pomieszane wydania Debiana): sprawdź /etc/apt/sources.list.d i uruchom apt-get dist-upgrade ręcznie, żeby zobaczyć, co koliduje"
	return 0
}

# will_restart – które działające usługi używają plików z pakietów do aktualizacji ("@n usługa") i czy przyda się restart
# całej maszyny ("@= willboot jądro|system"). Procesy z kontenerów (LXC, Docker) się nie liczą. Tylko root widzi cudze procesy.
will_restart() {
	local names="$1" files units P="${BALDUR_PROC:-/proc}"
	if printf '%s\n' "$names" | grep -qE '^(linux-image|proxmox-kernel|pve-kernel)-'; then
		echo "@= willboot jądro"
	fi
	[ "$(id -u)" = 0 ] || return 0
	files="$(mktemp)"
	printf '%s\n' "$names" | while read -r p; do
		cat "/var/lib/dpkg/info/$p.list" "/var/lib/dpkg/info/$p":*.list 2>/dev/null
	done | grep -E '\.so|/s?bin/|/lib(exec)?/' | sed 's#^/usr/#/#; s#^#F #' | sort -u >"$files"
	units="$({
		cat "$files"
		grep -HE '^(0::|[0-9]+:name=systemd:)' "$P"/[0-9]*/cgroup 2>/dev/null | sed -nE 's#^.*/([0-9]+)/cgroup:[^:]*:[^:]*:(/.*)$#C \1 \2#p'
		grep -HE '^[^ ]+ ..x' "$P"/[0-9]*/maps 2>/dev/null | sed -nE 's#^.*/([0-9]+)/maps:[^/]*(/.*)$#M \1 \2#p' | grep -v ' (deleted)$' | sed 's# /usr/# /#' | sort -u
	} | awk '
		$1 == "F" { f[$2] = 1; next }
		$1 == "C" { u = ""; if (match($3, "^/system\\.slice/([^/]+/)*[^/]+\\.service")) { u = substr($3, 1, RLENGTH); sub(".*/", "", u) } else if ($3 == "/init.scope" && $2 == 1) u = "system"
			c[$2] = u; next }
		$1 == "M" && ($3 in f) && c[$2] != "" { print c[$2] }' | sort -u)"
	rm -f "$files"
	if printf '%s\n' "$units" | grep -qx system; then echo "@= willboot system"; fi
	printf '%s\n' "$units" | grep -vx system | grep . | sed 's/\.service$//; s/^/@n /'
	return 0
}

work() {
	local mode="$1"
	case "$mode" in toolplan | tool)
		tool_work "$mode"
		return $?
		;;
	esac
	export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a APT_LISTCHANGES_FRONTEND=none LC_ALL=C
	set -o pipefail
	local opt=(-y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold)
	local action=(dist-upgrade)
	if [ "$mode" = plan ] || [ "$mode" = install ]; then
		case "$PKGS" in
		'' | *[!a-z0-9+.:\ -]*)
			echo "@= hostname $(hostname)"
			echo "@! zła lista pakietów"
			return 2
			;;
		esac
		# shellcheck disable=SC2206
		action=(install --only-upgrade $PKGS)
	fi
	if [ "$mode" = plan ]; then
		# plan na sucho z list z ostatniego sprawdzenia – bez sieci, bez blokady, bez sudo
		echo "@= hostname $(hostname)"
		local out
		out="$(apt-get -s -o Debug::NoLocking=1 "${opt[@]}" "${action[@]}" 2>&1)"
		printf '%s\n' "$out" | grep '^Inst ' | sed -E 's/^Inst ([^ ]+) (\[([^]]*)\] )?\(([^ ]+) ?([^[)]*).*/@p \1|\3|\4|\5/; s/ *$//'
		local rem
		rem="$(printf '%s\n' "$out" | removals)"
		[ -n "$rem" ] && printf '%s\n' "$rem" | sed 's/^/@r /'
		printf '%s\n' "$out" | grep '^E: ' | head -3 | sed 's/^/@! /'
		echo "@= count $(printf '%s\n' "$out" | grep -c '^Inst ')"
		guard_meta "$rem" && return 1
		return 0
	fi
	local APT=(apt-get)
	if [ "$(id -u)" != 0 ]; then
		# zwykły użytkownik (np. admin na nas1): apt-get przez sudo bez hasła (reguła z „Przygotuj host” w Ustawieniach)
		if sudo -n /usr/bin/apt-get --version >/dev/null 2>&1; then
			APT=(sudo -n /usr/bin/apt-get)
		else
			echo "@= hostname $(hostname)"
			echo "@! $(id -un) nie może uruchomić apt-get bez hasła – w Baldurze: Ustawienia → Przygotuj host"
			return 3
		fi
	fi
	echo "@= hostname $(hostname)"
	[ -r /etc/os-release ] && echo "@= os $(. /etc/os-release; echo "$PRETTY_NAME")"
	if command -v pveversion >/dev/null 2>&1; then
		echo "@= product PVE $(pveversion | sed -n 's#^pve-manager/\([^/ ]*\).*#\1#p')"
	elif command -v proxmox-backup-manager >/dev/null 2>&1; then
		echo "@= product PBS $(proxmox-backup-manager versions 2>/dev/null | awk '/^proxmox-backup-server/{print $2; exit}')"
	fi
	if ! command -v apt-get >/dev/null 2>&1; then
		echo "@! brak apt-get – to nie Debian/Ubuntu, pomijam"
		return 2
	fi

	echo "@@ Odświeżanie list pakietów (apt-get update)"
	# na żywo (Baldur pokazuje, z czym się łączy) i z limitem czasu – bez internetu apt potrafi wisieć bardzo długo
	local upd tmpf rc
	tmpf="$(mktemp)"
	timeout 600 "${APT[@]}" -o Acquire::http::Timeout=20 -o Acquire::https::Timeout=20 -o Acquire::Retries=1 update 2>&1 | tee "$tmpf" | sed -u 's/^/@: /'
	rc=${PIPESTATUS[0]}
	upd="$(cat "$tmpf")"; rm -f "$tmpf"
	if [ "$rc" = 124 ]; then
		echo "@! apt-get update trwał ponad 10 minut – czy ta maszyna ma dostęp do internetu (serwery pakietów)?"
		return 1
	fi
	if [ $rc -ne 0 ] || printf '%s' "$upd" | grep -q '^E: '; then
		printf '%s\n' "$upd" | grep -E '^(E|W): ' | head -3 | sed 's/^/@! /'
		echo "@! apt-get update nie powiódł się"
		return 1
	fi
	printf '%s\n' "$upd" | grep -E '^W: .*(401|403|Unauthorized|not signed|NO_PUBKEY)' | head -2 | sed 's/^/@w /'

	local sim simall rem nrem=0
	simall="$("${APT[@]}" -s "${opt[@]}" "${action[@]}" 2>/dev/null)"
	sim="$(printf '%s\n' "$simall" | grep '^Inst ')"
	rem="$(printf '%s\n' "$simall" | removals)"
	local count=0 sec=0
	if [ -n "$sim" ]; then
		count=$(printf '%s\n' "$sim" | wc -l)
		sec=$(printf '%s\n' "$sim" | grep -ci 'security' || true)
		# Inst pakiet [stara] (nowa repo [arch])
		# @p nazwa|stara|nowa|repozytorium
		printf '%s\n' "$sim" | sed -E 's/^Inst ([^ ]+) (\[([^]]*)\] )?\(([^ ]+) ?([^[)]*).*/@p \1|\3|\4|\5/; s/ *$//'
	fi
	if [ -n "$rem" ]; then
		nrem=$(printf '%s\n' "$rem" | wc -l)
		printf '%s\n' "$rem" | sed 's/^/@r /'
	fi
	echo "@= count $count"
	echo "@= security $sec"
	[ "$mode" = check ] && [ "$count" -gt 0 ] && will_restart "$(printf '%s\n' "$sim" | awk '{print $2}')"
	guard_meta "$rem" && return 1

	if [ "$mode" = upgrade ] || [ "$mode" = install ]; then
		if [ "$count" -gt 0 ] || [ "$nrem" -gt 0 ]; then
			[ "$nrem" -gt 0 ] && echo "@w usunie $nrem: $(printf '%s\n' "$rem" | cut -d'|' -f1 | tr '\n' ' ')"
			if [ "$mode" = install ]; then
				echo "@@ Instalacja $count pakietów (apt-get install --only-upgrade)"
			else
				echo "@@ Instalacja $count aktualizacji (apt-get dist-upgrade)"
			fi
			if ! "${APT[@]}" "${opt[@]}" "${action[@]}" 2>&1 | sed -u 's/^/@: /'; then
				echo "@! apt-get ${action[0]} nie powiódł się"
				return 1
			fi
		fi
		if [ "$mode" = upgrade ] && [ "$AUTOREMOVE" = 1 ]; then
			echo "@@ Sprzątanie (autoremove --purge, autoclean)"
			"${APT[@]}" "${opt[@]}" autoremove --purge 2>&1 | sed -u 's/^/@: /'
			"${APT[@]}" "${opt[@]}" autoclean 2>&1 | sed -u 's/^/@: /'
		fi
		echo "@= upgraded $count"
	fi

	# czy potrzebny restart
	if [ -f /var/run/reboot-required ]; then
		echo "@= reboot pakiety"
	fi
	if command -v pveversion >/dev/null 2>&1 || command -v proxmox-backup-manager >/dev/null 2>&1; then
		local run newest
		run="$(uname -r)"
		newest="$(ls /boot/vmlinuz-* 2>/dev/null | sed 's#.*/vmlinuz-##' | sort -V | tail -1)"
		if [ -n "$newest" ] && [ "$newest" != "$run" ]; then
			echo "@= reboot kernel $run → $newest"
		fi
	fi
	return 0
}

# Każde „pct” to start Perla (na wolnym procesorze ok. 2 s), więc nazwa i stan idą bez niego, gdy się da.
ct_name() {
	local n
	n="$(awk '/^\[/{exit} /^hostname:/{print $2; exit}' "${BALDUR_PVE_ETC:-/etc/pve}/lxc/$1.conf" 2>/dev/null)"
	[ -n "$n" ] || n="$(pct config "$1" 2>/dev/null | awk '/^hostname:/{print $2}')"
	echo "$n"
}
ct_running() {
	case "$(lxc-info -n "$1" -sH 2>/dev/null)" in
	RUNNING | FROZEN) return 0 ;; # zamrożony na chwilę przez kopię
	STOPPED) return 1 ;;
	esac
	[ "$(pct status "$1" 2>/dev/null | awk '{print $2}')" = running ]
}

# snapshoty Baldura jednego kontenera, od najnowszego (z pliku konfiguracji – bez uruchamiania pct)
snap_list() {
	sed -n 's/^\[\(baldur[0-9]\{12\}\)\]$/\1/p' "${BALDUR_PVE_ETC:-/etc/pve}/lxc/$1.conf" 2>/dev/null | sort -r
}

# snap_prune – zostają najwyżej 3 najnowsze i nie starsze niż 5 dni; cudzych snapshotów nie rusza
snap_prune() {
	local id="$1" cut n=0 old
	cut="$(date -d '5 days ago' +%Y%m%d%H%M)"
	for old in $(snap_list "$id"); do
		n=$((n + 1))
		if [ "$n" -gt 3 ] || [ "${old#baldur}" -lt "$cut" ]; then
			if pct delsnapshot "$id" "$old" >/dev/null 2>&1; then
				echo "@: CT $id: usunięto stary snapshot $old"
			else
				echo "@: CT $id: nie udało się usunąć snapshotu $old"
			fi
		fi
	done
}

# ct_nosnap ID – magazyn, przez który Proxmox nie zrobi migawki kontenera (katalog, NFS, CIFS: dysk w pliku .raw); puste, gdy się da
ct_nosnap() {
	local etc="${BALDUR_PVE_ETC:-/etc/pve}" s t
	for s in $(awk '/^\[/{exit} /^(rootfs|mp[0-9]+): [^\/]/{split($2, a, ":"); print a[1]}' "$etc/lxc/$1.conf" 2>/dev/null); do
		t="$(awk -v s="$s" '/^[a-z]+:/ && $2 == s {sub(":", "", $1); print $1; exit}' "$etc/storage.cfg" 2>/dev/null)"
		case "$t" in dir | nfs | cifs | lvm) echo "$s"; return ;; esac
	done
}

ct_snapshot() {
	local id="$1" name no
	no="$(ct_nosnap "$id")"
	if [ -n "$no" ]; then
		echo "@: bez migawki: dysk leży na magazynie $no, a Proxmox nie robi na nim migawek kontenerów"
		return
	fi
	name="baldur$(date +%Y%m%d%H%M)"
	echo "@@ Snapshot przed aktualizacją ($name)"
	if out="$(pct snapshot "$id" "$name" --description 'Baldur: przed aktualizacją' 2>&1)"; then
		snap_prune "$id"
		echo "@= snapshot $name"
	else
		printf '%s\n' "$out" | sed 's/^/@: /'
		echo "@w migawka się nie udała (powód w przebiegu zadania) – aktualizuję bez niej"
	fi
}

# ---------------------------------------------------------------- odzyskiwanie miejsca (fstrim)
# Dysk kontenera na LVM-thin albo w pliku .raw rośnie przy zapisie, ale po skasowaniu plików sam nie maleje.

gb() { awk -v b="$1" 'BEGIN{if (b >= 1e10) printf "%.0f GB", b/1e9; else if (b >= 1e9) printf "%.1f GB", b/1e9; else printf "%.0f MB", b/1e6}'; }

# vol_alloc ŚCIEŻKA – ile dysk naprawdę zajmuje na hoście (bajty); puste, gdy magazyn nie jest „cienki”
vol_alloc() {
	if [ -b "$1" ]; then
		LC_ALL=C lvs --noheadings --units b --nosuffix --separator '|' -o lv_size,data_percent "$1" 2>/dev/null |
			awk -F'|' '$2 != "" {printf "%.0f\n", $1 * $2 / 100}'
	elif [ -f "$1" ]; then
		stat -c '%b %B' "$1" 2>/dev/null | awk '{printf "%.0f\n", $1 * $2}'
	fi
}

# trim_vols ID – dyski kontenera: „punkt|ścieżka na hoście” (bez katalogów podpiętych z hosta)
trim_vols() {
	local key vol opts mp p
	while read -r key vol; do
		opts=",${vol#*,}"
		vol="${vol%%,*}"
		case "$vol" in /* | '') continue ;; esac
		mp=/
		[ "$key" != rootfs: ] && mp="$(printf '%s' "$opts" | sed -nE 's/.*,mp=([^,]+).*/\1/p')"
		p="$(pvesm path "$vol" 2>/dev/null)"
		[ -n "$p" ] && [ -n "$mp" ] && printf '%s|%s\n' "$mp" "$p"
	done < <(pct config "$1" 2>/dev/null | grep -E '^(rootfs|mp[0-9]+): ')
}

trim_ct() {
	local mode="$1" id="$2" mp p al us n=0 free=0 before=0 after=0 rc vols
	vols="$(trim_vols "$id")"
	while IFS='|' read -r mp p; do
		[ -n "$p" ] || continue
		al="$(vol_alloc "$p")"
		[ -n "$al" ] || continue
		us="$(timeout 20 pct exec "$id" -- df -Pk "$mp" </dev/null 2>/dev/null | awk 'NR==2{printf "%.0f\n", $3 * 1024}')"
		[ -n "$us" ] || continue
		n=$((n + 1))
		before=$((before + al))
		echo "@: $mp: w kontenerze $(gb "$us"), na hoście $(gb "$al")"
		# system plików sam zajmuje trochę więcej niż pliki – mała różnica to nie jest miejsce do odzyskania
		[ $((al - us)) -gt $((1000000000 + us / 50)) ] && free=$((free + al - us))
	done <<<"$vols"
	if [ "$n" = 0 ]; then
		echo "@= skipped magazyn dysku nie pozwala odzyskać miejsca"
		return 0
	fi
	echo "@= free $free"
	[ "$mode" = tool ] || return 0
	echo "@@ Oddawanie pustego miejsca hostowi (pct fstrim $id)"
	pct fstrim "$id" </dev/null 2>&1 | sed -u 's/^/@: /'
	rc=${PIPESTATUS[0]}
	if [ "$rc" != 0 ]; then
		echo "@! fstrim się nie udał (kod $rc)"
		return 1
	fi
	echo "@: „trimmed” to całe puste miejsce, także nigdy nieużywane; ile przybyło na hoście, jest niżej"
	sync
	sleep "${BALDUR_TRIM_WAIT:-3}" # LVM-thin podaje nową zajętość z małym opóźnieniem
	while IFS='|' read -r mp p; do
		al="$(vol_alloc "$p")"
		after=$((after + ${al:-0}))
	done <<<"$vols"
	free=$((before - after))
	[ "$free" -gt 0 ] || free=0
	echo "@= trimmed $free"
	grep -q '^\[' "${BALDUR_PVE_ETC:-/etc/pve}/lxc/$id.conf" 2>/dev/null && echo "@: Kontener ma migawki: część miejsca zwolni się dopiero po ich usunięciu."
	echo "@= note gotowe – odzyskane $(gb "$free")"
}

do_ct() {
	local mode="$1" id="$2" name rc lim=()
	name="$(ct_name "$id")"
	echo "@# ct$id ${name:-?}"
	if ! ct_running "$id"; then
		echo "@= skipped zatrzymany"
		return 0
	fi
	if [ "$TOOL" = trim ]; then
		case "$mode" in toolplan | tool)
			trim_ct "$mode" "$id"
			return $?
			;;
		esac
	fi
	case "$mode" in
	upgrade | install)
		if ! timeout 20 pct exec "$id" -- test -x /usr/bin/apt-get </dev/null >/dev/null 2>&1; then
			echo "@= skipped brak apt"
			return 0
		fi
		[ "$SNAP" = 1 ] && ct_snapshot "$id"
		;;
	check | plan) lim=(timeout 900) ;;
	esac
	# jedno wejście do kontenera: skrypt idzie przez stdin, uruchamia się i sprząta po sobie
	"${lim[@]}" pct exec "$id" -- env AUTOREMOVE="$AUTOREMOVE" PKGS="$PKGS" TOOL="$TOOL" P10K="${P10K:-}" sh -c 'test -x /usr/bin/apt-get || exit 97
f=/tmp/baldur.sh; { rm -f "$f"; cat >"$f"; } 2>/dev/null; [ -s "$f" ] || exit 98
bash "$f" work "$1" </dev/null; r=$?; rm -f "$f"; exit $r' sh "$mode" <"$SELF"
	rc=$?
	case "$rc" in
	97)
		echo "@= skipped brak apt"
		return 0
		;;
	98) echo "@! nie udało się skopiować skryptu do kontenera" ;;
	124) echo "@! kontener nie skończył w 15 minut" ;;
	255) echo "@! nie udało się wejść do kontenera (pct exec)" ;;
	esac
	return $rc
}

run_inner() {
	local mode="$1"; shift
	local fails=0 targets=() ex=" " exn=" " auto=0
	for a in "$@"; do
		case "$a" in
		x:*) ex="$ex${a#x:} " ;;
		xn:*) exn="$exn${a#xn:} " ;;
		auto) auto=1 ;;
		*) targets+=("$a") ;;
		esac
	done
	if [ "$auto" = 1 ] && command -v pct >/dev/null 2>&1; then
		local cts=()
		while read -r id st name; do
			echo "@ct $id $st $name"
			case "$ex" in *" $id "*) continue ;; esac
			case "$exn" in *" $name "*) continue ;; esac
			cts+=("ct:$id")
		done < <(pct list 2>/dev/null | awk 'NR>1{print $1, $2, $NF}')
		command -v qm >/dev/null 2>&1 && qm list 2>/dev/null | awk 'NR>1{print "@vm", $1, $3, $2}'
		targets=("${cts[@]}" "${targets[@]}")
	fi
	for t in "${targets[@]}"; do
		case "$t" in
		self)
			echo "@# self $(hostname)"
			work "$mode" || fails=$((fails + 1))
			;;
		ct:*)
			do_ct "$mode" "${t#ct:}" || fails=$((fails + 1))
			;;
		esac
		echo "@done"
	done
	echo "@end $fails"
	[ "$fails" = 0 ]
}

# ---------------------------------------------------------------- zadania na hoście
# Aktualizacja (instalacja, narzędzie) to osobne zadanie na tej maszynie: jednostka systemd „baldur-CEL” (systemd-run),
# a bez roota albo systemd – proces odłączony przez setsid. Pliki w katalogu zadań:
#   ID.log – cały przebieg, ID.rc – kod wyjścia (jest = skończone), ID.meta – tryb, cele, początek, jak uruchomione.
jobdir() {
	if [ -n "${BALDUR_JOBDIR:-}" ]; then echo "$BALDUR_JOBDIR"; elif [ "$(id -u)" = 0 ]; then echo /var/log/baldur; else echo "$HOME/.baldur/logi"; fi
}
slug() { printf '%s' "$1" | tr -cd 'a-z0-9'; }

# proc_start PID – chwila startu procesu (pole 22 z /proc/PID/stat); odróżnia zadanie od innego procesu z tym samym PID-em
proc_start() {
	local s
	s="$(cat "/proc/$1/stat" 2>/dev/null)" || return 1
	[ -n "$s" ] || return 1
	# shellcheck disable=SC2086
	set -- ${s##*) }
	echo "${20}"
}

# job_proc ID – czy proces zadania żyje. Nie pyta systemd, bo ten milknie, gdy aktualizacja podmienia właśnie jego.
job_proc() {
	local p f
	p="$(sed -n 's/^proc=//p' "$(jobdir)/$1.meta" 2>/dev/null | tail -n 1)"
	[ -n "$p" ] && [ "$(proc_start "${p%% *}")" = "${p#* }" ] && return 0
	# zadanie sprzed tej wersji (bez zapisanego PID-u) albo sam jego podproces: szukamy „job ID” w argumentach
	while read -r f; do
		grep -qszxF job "$f" && return 0
	done < <(printf '%s\n' "$1" | grep -lszxF -f - /proc/[0-9]*/cmdline 2>/dev/null)
	return 1
}

job_alive() {
	local d how st
	d="$(jobdir)"
	[ -e "$d/$1.rc" ] && return 1
	job_proc "$1" && return 0
	how="$(sed -n 's/^how=//p' "$d/$1.meta" 2>/dev/null)"
	case "$how" in
	unit:*) timeout 5 systemctl is-active --quiet "${how#unit:}" 2>/dev/null && timeout 5 systemctl show -p Description --value "${how#unit:}" 2>/dev/null | grep -qF "Baldur $1:" ;;
	pid:*) return 1 ;;
	*)
		# jeszcze startuje (sposób uruchomienia dopisywany jest chwilę po starcie)
		st="$(sed -n 's/^start=//p' "$d/$1.meta" 2>/dev/null)"
		[ -n "$st" ] && [ $(($(date +%s) - st)) -lt 20 ]
		;;
	esac
}

# job_gone – zadanie skończone (jest kod wyjścia) albo na pewno martwe: pięć sprawdzeń z rzędu bez śladu życia
job_gone() {
	local i
	for i in 1 2 3 4 5; do
		job_alive "$1" && return 1
		[ -e "$(jobdir)/$1.rc" ] && return 0
		sleep 1
	done
	return 0
}

# job_close – zadanie zniknęło bez kodu wyjścia (restart hosta, zabity proces): dopisz to do logu
job_close() {
	local base
	base="$(jobdir)/$1"
	[ -e "$base.rc" ] && return 0
	{
		echo "@! zadanie zostało przerwane, zanim się skończyło (restart hosta albo zatrzymana jednostka) – sprawdź stan pakietów narzędziem Naprawa"
		echo "@done"
		echo "@end 1"
	} >> "$base.log"
	echo 137 > "$base.rc"
	job_unlock "$1"
}

job_unlock() {
	local l
	for l in "$(jobdir)"/.lock-*; do
		[ -d "$l" ] && [ "$(cat "$l/id" 2>/dev/null)" = "$1" ] && rm -rf "$l"
	done
}

# job_running CEL – ID trwającego zadania dla tej maszyny (i kod 0), albo nic
job_running() {
	local l id
	l="$(jobdir)/.lock-$(slug "$1")"
	[ -d "$l" ] || return 1
	id="$(cat "$l/id" 2>/dev/null)"
	if [ -n "$id" ] && ! job_gone "$id"; then
		echo "$id"
		return 0
	fi
	[ -n "$id" ] && job_close "$id"
	rm -rf "$l"
	return 1
}

job_follow() {
	local base from tp
	base="$(jobdir)/$1"
	from="${2:-1}"
	case "$from" in '' | *[!0-9]*) from=1 ;; esac
	if [ ! -e "$base.log" ]; then
		echo "@! na hoście nie ma już logu zadania $1"
		echo "@end 1"
		return 1
	fi
	tail -n "+$from" -f "$base.log" 2>/dev/null &
	tp=$!
	until job_gone "$1"; do sleep 1; done
	[ -e "$base.rc" ] || job_close "$1"
	sleep 0.6
	kill "$tp" 2>/dev/null
	wait "$tp" 2>/dev/null
	return 0
}

job_start() {
	local mode="$1" d id base unit t other how first="" n=0
	shift
	d="$(jobdir)"
	mkdir -p "$d"
	for t in "$@"; do
		case "$t" in self | ct:*) ;; *) continue ;; esac
		[ -n "$first" ] || first="$t"
		n=$((n + 1))
		if other="$(job_running "$t")"; then
			if [ "$t" = self ]; then echo "@# self $(hostname)"; else echo "@# ct${t#ct:} $(ct_name "${t#ct:}")"; fi
			echo "@= busy $other"
			echo "@! na tej maszynie trwa już zadanie Baldura ($other) – drugie nie ruszy, dopóki tamto się nie skończy"
			echo "@done"
			echo "@end 1"
			return 1
		fi
	done
	unit="baldur-$(slug "$first")"
	[ "$n" = 1 ] || unit="baldur-kolejka"
	id="$(date +%Y%m%d-%H%M%S)-$(slug "$first")"
	base="$d/$id"
	for t in "$@"; do
		case "$t" in self | ct:*) mkdir -p "$d/.lock-$(slug "$t")" && echo "$id" > "$d/.lock-$(slug "$t")/id" ;; esac
	done
	(
		umask 077
		for v in SNAP AUTOREMOVE PKGS TOOL P10K; do printf 'export %s=%q\n' "$v" "${!v}"; done > "$base.env"
	)
	: > "$base.log"
	printf 'mode=%s\ntargets=%s\nstart=%s\n' "$mode" "$*" "$(date +%s)" > "$base.meta"
	how=""
	if [ "$(id -u)" = 0 ] && [ -d /run/systemd/system ] && command -v systemd-run >/dev/null 2>&1; then
		if systemd-run --quiet --collect --unit="$unit" --description="Baldur $id: $mode $*" \
			--setenv=HOME="${HOME:-/root}" --setenv=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
			/bin/bash "$SELF" job "$id" "$mode" "$@" 2> "$base.err"; then
			how="unit:$unit"
		else
			echo "@w systemd-run odmówił ($(head -1 "$base.err" 2>/dev/null)) – uruchamiam jako proces odłączony od SSH"
		fi
		rm -f "$base.err"
	fi
	if [ -z "$how" ]; then
		setsid bash "$SELF" job "$id" "$mode" "$@" > /dev/null 2>&1 < /dev/null &
		how="pid:$!"
	fi
	echo "how=$how" >> "$base.meta"
	echo "@= log $(hostname):$base.log"
	echo "@= job $id $how"
	job_follow "$id" 1
	# zostaje 20 ostatnich zadań
	ls -1t "$d"/*.log 2>/dev/null | tail -n +21 | while read -r f; do rm -f "$f" "${f%.log}.rc" "${f%.log}.meta" "${f%.log}.env"; done
	return 0
}

case "$1" in
list)
	echo "@= hostname $(hostname)"
	if command -v pct >/dev/null 2>&1; then
		pct list 2>/dev/null | awk 'NR>1{print "@ct", $1, $2, $NF}'
	fi
	if command -v qm >/dev/null 2>&1; then
		qm list 2>/dev/null | awk 'NR>1{print "@vm", $1, $3, $2}'
	fi
	echo "@end 0"
	;;
run)
	shift
	mode="$1"
	shift
	case "$mode" in upgrade | install | tool)
		# osobne zadanie na tej maszynie: zerwane SSH ani restart Baldura go nie przerwie; my tylko czytamy jego log
		job_start "$mode" "$@"
		exit 0
		;;
	esac
	run_inner "$mode" "$@"
	;;
job)
	# wnętrze zadania (uruchamia je job_start przez systemd-run albo setsid)
	id="$2"
	mode="$3"
	shift 3
	base="$(jobdir)/$id"
	echo "proc=$$ $(proc_start $$)" >> "$base.meta"
	if [ -r "$base.env" ]; then
		# shellcheck disable=SC1090
		. "$base.env"
		rm -f "$base.env"
	fi
	SNAP="${SNAP:-1}"
	AUTOREMOVE="${AUTOREMOVE:-1}"
	run_inner "$mode" "$@" >> "$base.log" 2>&1 < /dev/null
	rc=$?
	echo "$rc" > "$base.rc.tmp" && mv -f "$base.rc.tmp" "$base.rc"
	job_unlock "$id"
	exit "$rc"
	;;
attach)
	job_follow "$2" "${3:-1}"
	;;
running)
	if id="$(job_running "$2")"; then echo "@= job $id"; fi
	echo "@end 0"
	;;
work)
	work "$2"
	;;
status)
	# szybki stan bez sieci (do pulpitu Baldura): system, zasoby, aktualizacje z ostatniej listy pakietów
	echo "@= hostname $(hostname)"
	[ -r /etc/os-release ] && echo "@= os $(. /etc/os-release; echo "$PRETTY_NAME")"
	if command -v pveversion >/dev/null 2>&1; then
		echo "@= product PVE $(pveversion | sed -n 's#^pve-manager/\([^/ ]*\).*#\1#p')"
	elif command -v proxmox-backup-manager >/dev/null 2>&1; then
		echo "@= product PBS $(proxmox-backup-manager versions 2>/dev/null | awk '/^proxmox-backup-server/{print $2; exit}')"
	fi
	read -r up _ < /proc/uptime; echo "@= uptime ${up%.*}"
	echo "@= load $(cut -d' ' -f1-3 /proc/loadavg)"
	echo "@= cpus $(nproc)"
	awk '/^MemTotal:/{t=$2}/^MemAvailable:/{a=$2}END{print "@= mem", t*1024, a*1024}' /proc/meminfo
	df -B1 -P / 2>/dev/null | awk 'NR==2{print "@= disk", $3, $2}'
	[ -f /var/run/reboot-required ] && echo "@= reboot pakiety"
	la=$(stat -c %Y /var/log/apt/history.log 2>/dev/null); [ -n "$la" ] && echo "@= lastapt $la"
	# temperatury: czujniki hwmon (procesor, dyski NVMe/SATA, płyta); bez nich – strefy thermal
	nt=0
	for h in /sys/class/hwmon/hwmon*; do
		[ -r "$h/name" ] || continue
		chip=$(cat "$h/name" 2>/dev/null)
		for f in "$h"/temp*_input; do
			[ -r "$f" ] || continue
			v=$(cat "$f" 2>/dev/null) || continue
			b=${f%_input}; lab=""; crit=""
			[ -r "${b}_label" ] && lab=$(cat "${b}_label" 2>/dev/null)
			[ -r "${b}_crit" ] && crit=$(cat "${b}_crit" 2>/dev/null)
			[ -z "$crit" ] && [ -r "${b}_max" ] && crit=$(cat "${b}_max" 2>/dev/null)
			echo "@tmp $chip|${lab:-${b##*/}}|$v|$crit"
			nt=$((nt + 1))
		done
	done
	if [ "$nt" = 0 ]; then
		for z in /sys/class/thermal/thermal_zone*; do
			[ -r "$z/temp" ] || continue
			echo "@tmp $(cat "$z/type" 2>/dev/null)|${z##*/}|$(cat "$z/temp" 2>/dev/null)|"
		done
	fi
	if command -v proxmox-backup-manager >/dev/null 2>&1; then
		# zadania PBS w toku (kopie, synchronizacja) – ostrzeżenie przed restartem
		rt=$(proxmox-backup-manager task list --output-format json 2>/dev/null | grep -o '"upid"' | wc -l)
		echo "@= pbstasks ${rt:-0}"
	fi
	if command -v pveversion >/dev/null 2>&1 || command -v proxmox-backup-manager >/dev/null 2>&1; then
		run="$(uname -r)"; newest="$(ls /boot/vmlinuz-* 2>/dev/null | sed 's#.*/vmlinuz-##' | sort -V | tail -1)"
		[ -n "$newest" ] && [ "$newest" != "$run" ] && echo "@= reboot kernel $run → $newest"
	fi
	if command -v apt-get >/dev/null 2>&1; then
		sim="$(apt-get -s -o Debug::NoLocking=1 dist-upgrade 2>/dev/null | grep '^Inst ')"
		n=0; sec=0
		[ -n "$sim" ] && n=$(printf '%s\n' "$sim" | wc -l) && sec=$(printf '%s\n' "$sim" | grep -ci security || true)
		echo "@= pending $n"; echo "@= security $sec"
		st=$(stat -c %Y /var/lib/apt/lists/partial /var/lib/apt/lists/*_InRelease 2>/dev/null | sort -n | tail -1)
		[ -n "$st" ] && echo "@= aptage $(( $(date +%s) - st ))"
	fi
	if command -v pvesh >/dev/null 2>&1; then
		echo "@res $(pvesh get /cluster/resources --type vm --output-format json 2>/dev/null | tr -d '\n')"
		# jedno „pct list” (każde pct/qm to start Perla, ~0,5 s)
		cts="$(pct list 2>/dev/null | awk 'NR>1{print $1, $2}')"
		etc="${BALDUR_PVE_ETC:-/etc/pve}"
		if [ -d "$etc/lxc" ]; then
			# „start przy rozruchu” prosto z plików konfiguracji – bez pct/qm config dla każdej maszyny
			for f in "$etc"/lxc/*.conf "$etc"/qemu-server/*.conf; do
				[ -f "$f" ] || continue
				id=${f##*/}; id=${id%.conf}
				echo "@onboot $id $(sed -n '/^\[/q; s/^onboot: *//p' "$f")"
			done
		else
			for id in $(printf '%s\n' "$cts" | awk '{print $1}'); do
				echo "@onboot $id $(pct config "$id" 2>/dev/null | awk '/^onboot:/{print $2}')"
			done
			for id in $(qm list 2>/dev/null | awk 'NR>1{print $1}'); do
				echo "@onboot $id $(qm config "$id" 2>/dev/null | awk '/^onboot:/{print $2}')"
			done
		fi
		for f in "$etc"/lxc/*.conf; do
			[ -f "$f" ] || continue
			id=${f##*/}; id=${id%.conf}
			for s in $(snap_list "$id"); do echo "@snap $id $s"; done
		done
		pvesm status 2>/dev/null | awk 'NR>1 && $3=="active"{print "@stor", $1, $2, $4*1024, $5*1024}'
		# kontenery równolegle – całość trwa tyle, co najwolniejszy, a nie suma
		ctd=$(mktemp -d)
		while read -r id st; do
			[ "$st" = running ] || continue
			(timeout 12 pct exec "$id" -- sh -c '
				[ -x /usr/bin/apt-get ] || exit 2
				sim=$(apt-get -s -o Debug::NoLocking=1 dist-upgrade 2>/dev/null | grep "^Inst ")
				c=0; s=0
				[ -n "$sim" ] && c=$(printf "%s\n" "$sim" | wc -l) && s=$(printf "%s\n" "$sim" | grep -ci security)
				r=0; [ -f /var/run/reboot-required ] && r=1
				la=$(stat -c %Y /var/log/apt/history.log 2>/dev/null)
				echo "${c:-0} $r ${s:-0} ${la:-0}"
			' </dev/null 2>/dev/null >"$ctd/$id") &
		done <<<"$cts"
		wait
		for f in "$ctd"/*; do
			[ -s "$f" ] && echo "@ctup ${f##*/} $(cat "$f")"
		done
		rm -rf "$ctd"
	fi
	if [ -r /etc/proxmox-backup/datastore.cfg ]; then
		awk '/^datastore:/{n=$2} /^[ \t]+path /{print n, $2}' /etc/proxmox-backup/datastore.cfg | while read -r n p; do
			[ -d "$p" ] && df -B1 -P "$p" 2>/dev/null | awk -v n="$n" 'NR==2{print "@ds", n, $3, $2}'
		done
	fi
	echo "@end 0"
	;;
snapclean)
	# snapshoty Baldura po terminie – także tych kontenerów, których dawno nie aktualizował
	for f in "${BALDUR_PVE_ETC:-/etc/pve}"/lxc/*.conf; do
		[ -f "$f" ] || continue
		id=${f##*/}
		snap_prune "${id%.conf}"
	done
	echo "@end 0"
	;;
prepare)
	u="$(id -un)"
	if [ "$u" = root ]; then echo "@= prepared root"; echo "@end 0"; exit 0; fi
	f="$(mktemp)"
	printf '%s\n' "# Baldur: aktualizacje bez hasła – apt-get i sam odczyt stanu dysków" \
		"Defaults:$u env_keep += \"DEBIAN_FRONTEND NEEDRESTART_MODE APT_LISTCHANGES_FRONTEND\"" \
		"$u ALL=(root) NOPASSWD: /usr/bin/apt-get, /usr/sbin/smartctl -j -a -n standby /dev/sd[a-z], /usr/sbin/smartctl -j -a -n standby /dev/nvme[0-9]n[0-9]" > "$f"
	echo "Baldur dopisze regułę sudo (/etc/sudoers.d/baldur):"
	sed 's/^/    /' "$f"
	echo "sudo zapyta o hasło użytkownika $u:"
	if sudo visudo -cf "$f" >/dev/null && sudo install -m 440 -o root -g root "$f" /etc/sudoers.d/baldur; then
		rm -f "$f"; echo "Gotowe ✓"; exit 0
	fi
	rm -f "$f"; echo "Nie udało się."; exit 1
	;;
reboot)
	id="${2#ct:}"
	echo "@# ct$id $(ct_name "$id")"
	echo "@@ Restart kontenera"
	pct reboot "$id" 2>&1 | sed 's/^/@: /'
	echo "@end $?"
	;;
*)
	echo "@! nieznane polecenie: $1"
	exit 2
	;;
esac
