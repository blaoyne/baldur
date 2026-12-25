# Dziennik zmian

## 4.4.0 · 25.12.2026
- Konta tylko do podglądu: Ustawienia → Dostęp → Konta tylko do podglądu. Widzą pulpit z nabrzeżem, monitoring z wykresami, listę pakietów, historię i wyniki pomiarów.
- Takie konto niczego nie uruchomi ani nie zmieni, nie widzi też logów, kluczy i adresów SSH. Pilnuje tego serwer, a nie sama strona.
- Każde konto ma własne hasło i może włączyć własny kod z aplikacji. Nowe hasło albo usunięcie konta od razu wylogowuje jego urządzenia.
- Pola hasła i kodu nie czyszczą się już same, gdy w trakcie wpisywania odświeży się stan maszyn.

## 4.3.4 · 25.12.2026
- Zmiana okresu na karcie maszyny pobiera same wykresy. Nie czekają już na listę backupów, poprzednie wykresy zostają w tym czasie widoczne, a okres raz obejrzany otwiera się od razu.
- Opcje kontenera otwierają się też przy notatce z kilku wierszy, a lista bridge'y nie jest już pusta.
- Opcje kontenera i hosta otwierają się dużo szybciej: z tokenem Baldur czyta je prosto z API Proxmoxa, a bez tokena pyta o wszystko równolegle.
- Pomiar łącza maszyny do Internetu na karcie maszyny, w osobnym oknie.
- Nabrzeże: chorągiewka na domu hosta pokazuje jego stan: zielona – w porządku, żółta – czekają aktualizacje albo restart, czerwona – host nie odpowiada albo ostatnie sprawdzenie się nie udało.
- Nabrzeże: retro LCD na szafie ze switchem pokazuje ping z hosta do Internetu.
- „Otwórz w Proxmoxie” w oknie opcji otwiera panel Proxmoxa od razu na tej maszynie.
- Kafelki Pakiety, Bezpieczeństwa i Czeka na restart są klikalne, gdy nie mają zera.
- Nabrzeże: piwnica Proxmox Backup Server to teraz kamienna podmurówka domu hosta; świecące okienka pokazują zajęte miejsce na kopie, a wszystkie podpisy są w jednej linii.
- Nabrzeże: księżyc w aktualnej fazie prześwituje też w pochmurne i śnieżne noce.

## 4.3.0 · 25.12.2026
- Nabrzeże: host Proxmox VE ma własny dom, największy, z piwnicą dla Proxmox Backup Server. Skrzynie na półce pokazują zajęte miejsce na kopie.
- Nabrzeże: szafa ze switchem, w której każda dioda to jedna maszyna, i linia WAN; kropki na drutach to ruch karty sieciowej hosta.
- Nabrzeże: w trakcie backupu paczki jadą z maszyny do piwnicy.
- Nabrzeże: przy wielu maszynach domki stoją w kolejnym rzędzie, zamiast się ściskać.
- Krótsza legenda pod nabrzeżem.
- Jaśniejsze niemieckie teksty w menu i w opisie układu.

## 4.2.0 · 25.12.2026
- Motywy całego interfejsu: Solarized, Gruvbox, Nord, Dracula, One i Monokai, osobno dla trybu ciemnego i jasnego. Przebieg, logi i terminal biorą kolory motywu, chyba że mają własne.
- Działy w Ustawieniach można zwijać, a każde urządzenie pamięta swoje.
- Menu zwija się kliknięciem w logo albo w puste miejsce paska.
- Monitoring: ikony przy sortowaniu i liczbie kolumn.
- Testy prędkości bez długich opisów; szczegóły pomiaru są w dymku na RTT.
- Miotła zamiast kosza przy sprzątaniu.
- Poprawiony szyk po niemiecku i hiszpańsku w wierszach, które kończą się wiekiem wyniku.

## 4.1.2 · 25.12.2026
- Przetłumaczone teksty, które w innych językach zostały po polsku: okno aktualizacji, tworzenie kontenera, podpinanie do zadania, opcje hosta.

## 4.1.1 · 25.12.2026
- Opcje kontenera i hosta otwierają się w osobnym oknie zamiast w karcie pośrodku strony.
- Język w Ustawieniach wybiera się flagą; nazwa jest w dymku.

## 4.1.0 · 25.12.2026
- Adresy usług (Ustawienia): Baldur otwiera je przed aktualizacją maszyny i po niej, i mówi, co przestało odpowiadać. Lista z czasem odpowiedzi jest w Monitoringu.
- Kończące się certyfikaty: ostrzeżenie na pulpicie od 21 dni przed końcem i w codziennym powiadomieniu.
- O programie → Sprawdź, czy jest nowa wersja: pyta GitHuba tylko po kliknięciu, pokazuje zmiany, pobiera paczkę, sprawdza jej sumę SHA-256 i instaluje po potwierdzeniu.
- Nowa grafika bez polskiego napisu, na stronie logowania i w „O programie”.

## 4.0.0 · 25.12.2026
- Pierwsze publiczne wydanie: kod źródłowy, dokumentacja po angielsku i polsku, automatyczne testy i budowanie.
- „Zgłoś błąd” otwiera formularz na GitHubie. Baldur kopiuje raport z ukrytymi danymi do schowka, a w odnośniku podaje tylko swoją wersję; sam niczego nie wysyła.
- Dziennik zmian jest po polsku albo po angielsku, zależnie od języka interfejsu.
- Na telefonie na dolnym pasku jest Monitoring zamiast Restartów; restarty są sekcją Monitoringu, tak jak na komputerze.
- Instalator jest po angielsku; polecenia na serwerze odpowiadają w języku serwera i mają angielskie nazwy: password, key, version, changelog, 2fa-off. Polskie nadal działają.
- Nowsza biblioteka SSH z tegorocznymi poprawkami bezpieczeństwa; budowanie na Go 1.26.
