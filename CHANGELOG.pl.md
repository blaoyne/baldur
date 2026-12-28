# Dziennik zmian

## 4.12.5 · 28.12.2026
- Poprawka: kopie z zadań utworzonych w Baldurze nie miały nazwy maszyny. Nowe zadania ją zapisują, a do istniejących dopisuje ją przycisk „Dodaj nazwy” na ekranie Kopie.
- Docker: kontener można uruchomić, zrestartować i zatrzymać z karty maszyny. Baldur sprawdza, czy naprawdę wstał, a gdy nie, pokazuje ostatnią linię jego logu.
- iPad: strona nie zjeżdża już pod menu, a domki na Nabrzeżu nie są ucięte z boku.
- Nabrzeże: wszystkie domki stoją w jednym rzędzie, dopóki się mieszczą. Następny rząd powstaje dopiero na węższym ekranie albo przy wielu maszynach, i wtedy rzędy są równo wypełnione. Dom hosta jest mniejszy.
- Maszyna wyłączona podczas sprawdzania nie jest już pokazywana jako aktualna. Można ją uruchomić z rozwiniętego wiersza, a po starcie widać, że działa i czeka na sprawdzenie.
- Trwająca kopia i inne zadania Proxmoxa wracają po odświeżeniu strony. Dopóki trwa kopia, przyciski zasilania maszyny są zablokowane, także gdy kopię uruchomiono gdzie indziej.
- Kopia z karty maszyny pokazuje procent i pasek postępu i daje się zatrzymać.
- „Zadania” na karcie maszyny: kliknięcie w wiersz otwiera przebieg.
- Kopia, która jeszcze powstaje, jest oznaczona jako „trwa” i nie da się jej wtedy usunąć ani zweryfikować. Przerwana ma napis „niedokończona”.
- Monitoring: zatrzymaną maszynę można otworzyć i uruchomić. Restart hosta Proxmoxa jest na jego karcie, a „Restarty” pokazują się tylko wtedy, gdy coś na nie czeka.
- Telefon: okienko z przebiegiem stoi nad dolnym menu i nie zasłania końca logu, pastylki pokazują nazwy maszyn, a wiersze na Pulpicie są niższe i otwierają kartę maszyny.
- Znaczniki: gdy trwa kopia, Baldur mówi o tym od razu, zamiast pokazywać błąd Proxmoxa.
- Karta maszyny pokazuje adres IP, VLAN, bramę, most i MAC każdej karty sieciowej, także przy DHCP. Kliknięcie w adres go kopiuje.
- Karta hosta, „Sieć”: przy każdej karcie fizycznej i moście widać, jakie maszyny na niej są, z VLAN-em, adresem i MAC-iem, a także szybkość łącza i wolne karty.
- Monitoring: „Adresy usług” są na samym dole i dają się zwinąć.
- Karta maszyny, hosta i serwera kopii na nowo: pasek wykresów (kliknięcie powiększa) i jeden panel z zakładkami. Czerwona kropka przy zakładce mówi, że coś wymaga uwagi.
- Serwer kopii ma własne wykresy: procesor, pamięć, sieć, dysk, obciążenie i zajętość magazynów.
- Stan dysków (S.M.A.R.T.) na hoście Proxmoxa, serwerze kopii i innych maszynach fizycznych: temperatura, zużycie, czas pracy, uszkodzone sektory. Powiadomienie przychodzi, gdy stan się pogorszy. Na hoście, do którego Baldur nie loguje się jako root, trzeba raz powtórzyć „Przygotuj host”.
- Aktualizacja obrazów Dockera z Baldura: najpierw migawka albo kopia, potem nowy obraz i sprawdzenie, czy usługa wstała. Może to robić także okno serwisowe. Bazy danych i Immich są domyślnie pominięte, a kontenerów bez pliku compose Baldur nie rusza.
- Wgrywanie plików: upuść plik na maszynę albo użyj „Wgraj plik” na jej karcie. Przed nadpisaniem Baldur pyta, a przerwane wgrywanie niczego nie zostawia.
- Znaczniki: kliknięcie na karcie maszyny zmienia nazwę i kolor, „+” dodaje następny. Kolory są wspólne z Proxmoxem.
- Kopie: „Zweryfikuj niesprawdzone” dla wszystkich kontenerów naraz.
- Nowy kontener: przepisy Immich, Jellyfin, MeTube, qBittorrent, iVentoy i Uptime Kuma, a po wpisaniu VLAN ID adres i brama ustawiają się same.
- Okienko z przebiegiem ma uchwyt do zmiany wysokości; dwuklik przywraca domyślną.
- iPad i inne tablety: strona mieści się w oknie przeglądarki, tabele i nagłówki nie są ucięte, a menu jest domyślnie zwinięte.
- Menu: Kopie są przed Siecią.
- Poprawka: „Zatrzymaj” przy zadaniach serwera kopii naprawdę je przerywa.
- Jedno okienko z przebiegiem: zadania Proxmoxa i serwera kopii otwierają się na dole, tak jak aktualizacje, z pastylką dla każdej kopii albo maszyny, skrótem kroków po polsku i pełnym logiem w oryginale. Dwa zadania naraz mają zakładki. Weryfikację, synchronizację i sprzątanie na serwerze kopii można stamtąd zatrzymać.
- Przycisk „Log” na pulpicie: przywraca przebieg ostatniego zadania, gdy okienko już się zamknęło, także po ponownym uruchomieniu Baldura.
- Kontenery Dockera i usługi: rozwinięta maszyna w Monitoringu i karta maszyny pokazują, co na niej działa, z portami i adresami z „Adresów usług”. Zatrzymane kontenery są na górze. Baldur czyta to dopiero po otwarciu maszyny.
- Terminal: „Narzędzia” sprawdzają, których przydatnych programów nie ma na maszynie, i instalują zaznaczone, bez pakietów zalecanych i tylko wtedy, gdy apt niczego przy tym nie usunie.
- Nabrzeże: można je zwinąć do wąskiego paska, legenda jest w (i), a klik w switch wyłącza i włącza ruchome kulki.
- Przycisk wstecz to sama strzałka.
- Telefon: Terminal, Dysk, Prędkość i Opcje mieszczą się w jednym rzędzie na karcie maszyny.

## 4.10.2 · 26.12.2026
- Sprawdzanie aktualizacji jest dużo szybsze: trzy kontenery naraz i jedno wejście do kontenera zamiast kilku. Krócej trwa też początek aktualizacji i narzędzi.
- Kolejka od początku pokazuje wszystkie maszyny.
- Migawki: przy dłuższym opisie przyciski zostają w jednym wierszu.
- Aktualizacja kontenera, którego dysk leży na magazynie bez migawek (katalog, NFS): Baldur nie próbuje robić migawki i nie pokazuje ostrzeżenia, tylko odnotowuje to w przebiegu.

## 4.10.0 · 26.12.2026
- Karta hosta: magazyny są pod wykresami i pokazują zajętość w wybranym okresie (do roku wstecz). Kliknięcie otwiera duży wykres z listą kontenerów, które w tym czasie urosły. „Informacje” stoją obok ostatnich zadań.
- Dysk hosta: kafelek puli LVM-thin (np. local-lvm), a po kliknięciu mapa dysków maszyn: ile zajmują, ile mają przydzielone, ile biorą migawki i czy został dysk bez maszyny.
- Narzędzia: „Odzyskaj miejsce” oddaje hostowi miejsce po plikach skasowanych w kontenerach (pct fstrim). Najpierw pokazuje, ile da się odzyskać, a na końcu, ile naprawdę przybyło.
- Okno serwisowe: w wybranych godzinach Baldur sam aktualizuje wskazane kontenery i inne hosty, a rano wysyła raport. Hosta Proxmox VE i serwera kopii nie rusza, niczego nie restartuje i pomija maszyny, na których aktualizacja usunęłaby pakiety.
- Nowsze obrazy Dockera: przy sprawdzaniu aktualizacji Baldur pyta rejestry, czy pod tym samym znacznikiem jest nowszy obraz, i pokazuje polecenie do jego pobrania. Sam niczego nie pobiera; można to wyłączyć w Ustawieniach.
- Nowy kontener z przepisu: Pocket ID, Stirling-PDF, Karakeep i Syncthing. ntfy ma od razu przycisk logowania.
- Przebieg zadania: maszyny zawsze w jednym rzędzie, skończone zachodzą na siebie, a najechanie je rozsuwa. „Skrót” pokazuje kroki całego zadania bez linii apt.
- Mapa dysku: wąskie kafelki już się nie nakładają, dymek pojawia się od razu, kafelki dysków pokazują bieżącą zajętość, a nieaktualna mapa to zgłasza.
- Rozmiary dysków i kopii liczone po 1000, jak w widoku magazynów Proxmoxa.
- Karta maszyny: „Wyłącz” czerwony, „Restart” fioletowy, „Zatrzymaj” purpurowy; wszystkie przyciski wyraźniej reagują na kursor.
- Poprawka: wyłączenie powiadomień o kopiach jest pamiętane po restarcie Baldura.
- Telefon: przejrzane wszystkie ekrany i okna. Ostatnie zadania, kopie, serwer kopii i pakiety nie rozjeżdżają się i nie są ucięte, pola formularzy mieszczą się w kartach, a przyciski są w zasięgu.
- Ostatnie zadania: polskie nazwy także dla wgrania pliku, utworzenia, usunięcia i odtworzenia maszyny.
- Kopie na węższych ekranach komputera: „Zrób kopię” i „Log” nie są już ucięte.

## 4.8.1 · 26.12.2026
- Nowy kontener: VLAN ID, tagi, serwery DNS i domena wyszukiwania, kolejność startu, wyłączenie zapory Proxmoxa na karcie i druga karta sieciowa.
- Kopie: weryfikować da się tylko kopie jeszcze niesprawdzone albo z błędem; „Zweryfikuj niesprawdzone” robi to dla całej maszyny naraz.
- Przebieg zadania: przełączniki nad logiem są zapamiętywane, przewijanie na bieżąco nie wyłącza się samo przy szybkim wypisywaniu, a „Cały przebieg” nazywa się teraz „Wszystkie maszyny”.
- Opcje kontenera: VLAN ID przy każdej karcie sieciowej.
- Migawki sprzed aktualizacji: zostają 3 ostatnie na kontener, najwyżej 5 dni (wcześniej tylko najnowsza). „Cofnij do…” jest w szczegółach maszyny na pulpicie i w oknie zakończonej aktualizacji.
- Przed aktualizacją widać, które usługi używają wymienianych plików i czy potem przyda się restart maszyny.
- Powiadomienie i wpis w „Wymagają uwagi”, gdy kopia maszyny spóźnia się ponad 12 godzin względem harmonogramu.
- Serwer kopii: „Edytuj…” zmienia harmonogram synchronizacji, weryfikacji, usuwania starych kopii i zwalniania miejsca albo go wyłącza.
- Mapa dysku: lokalna część magazynu kopii (także S3) liczy się jako kopie zapasowe, a nie pamięć podręczna.
- Weryfikacja kopii i „Uruchom” przy zadaniach serwera kopii pokazują log uruchomionego zadania (był błąd „serwer kopii nie podał stanu zadania”).

## 4.7.4 · 26.12.2026
- Znaczniki maszyn w kolorach Proxmoxa, widoczne od razu w Monitoringu i w nagłówku karty maszyny.
- Kopie: kliknięcie maszyny rozwija listę jej kopii, z weryfikacją i usuwaniem.
- Karta maszyny: weryfikacja i usuwanie kopii oraz usuwanie migawek jako ikony (usuwanie na czerwono); krótsze oznaczenia „zweryfikowany” i „chroniony”.
- Sieć: wykres opóźnienia łącza (godzina, doba, tydzień) z przerwami w dostępie do Internetu. Host robi ping raz na minutę.
- Nowy kontener z przepisu: ntfy, Paperless-ngx, Forgejo, Healthchecks, changedetection.io albo sam Docker. Baldur tworzy kontener, instaluje usługę, sprawdza, czy odpowiada, i pokazuje adres z hasłem. Polecenia można obejrzeć przed startem.
- Przepis ntfy może od razu ustawić kanał powiadomień Baldura (osobne konto, które może tylko wysyłać).
- Kopie: lista spraw, z których bierze się licznik w menu, z przyciskiem „Widziałem”; harmonogramy serwera kopii opisane słowami.
- Karta maszyny: „Zweryfikuj” przy każdej kopii sprawdza ją na serwerze kopii.
- Opcje kontenera: adres, brama i bridge także dla kolejnych kart sieciowych (net1 i dalsze), z ostrzeżeniem, gdy bramę ma więcej niż jedna karta.
- Terminal: prawy przycisk na zaznaczeniu kopiuje je i odznacza, a wkleja tylko wtedy, gdy nic nie jest zaznaczone.
- Serwer kopii: gdy magazyn na udziale sieciowym straci plik blokady (ESTALE) i każda kopia kończy się „connection reset”, Baldur mówi to wprost, dolicza do spraw wymagających uwagi i powiadomień oraz daje przycisk „Przeładuj usługę kopii”.
- Okno kopii na pełnym ekranie nie jest już ucięte z lewej i prawej strony w układzie zwartym.
- Karta maszyny: przy każdej kopii jest „Usuń” z potwierdzeniem (data i rozmiar). Kopii oznaczonych w Proxmoxie jako chronione usunąć się nie da.
- Terminal: zaznaczenie myszą od razu trafia do schowka, prawy przycisk bez zaznaczenia wkleja, a w nagłówku jest przycisk „Kopiuj” (zaznaczenie albo cały terminal).
- Karta hosta: tabela „Zadania backupu” pokazuje harmonogram po ludzku, nazwy maszyn zamiast numerów i czytelne „ile trzymać” (wcześniej „[object Object]”).
- Karta maszyny: gdy Proxmox nie pozwala zrobić maszynie migawki, Baldur mówi to od razu zamiast pokazywać przycisk, który kończy się błędem.
- Kopie → Serwer kopii: przy każdym zadaniu jest „Uruchom”. Weryfikację, synchronizację, usuwanie starych kopii i zwalnianie miejsca można puścić od ręki, a log otwiera się od razu.
- Nabrzeże: domki są mniejsze o mniej więcej jedną trzecią, więc na ekranach FullHD i 2K nie stoją już ściśnięte.
- Motywy: jasnych jest teraz tyle co ciemnych. Doszły Latte, Nord Light, Forest Light (zielonkawy) i Tokyo Light (przyciemniony, na pochmurne dni), a żółty Gruvbox Light zniknął. Kto go miał, wraca do motywu Baldur jasny.
- Nabrzeże: na bardzo szerokich ekranach linia ze słupa nie kończy się w powietrzu, tylko biegnie po kolejnych słupach do krawędzi.
- Monitoring: przyciski układu w kolejności Kafle, 4×, 3×, 2×, Wiersze.
- Monitoring, układ Wiersze: gdy maszyna nie ma któregoś wykresu (np. dysku przy maszynie wirtualnej), pozostałe dzielą jego miejsce.
- Kopie: nowa zakładka „Serwer kopii” ze stanem Proxmox Backup Server: synchronizacja, weryfikacja, usuwanie starych kopii, zwalnianie miejsca, magazyny z prognozą miejsca, ostatnie zadania z logami i termin ważności certyfikatu. Przez to samo SSH co aktualizacje.
- Kopie: uruchomiona kopia ma to samo okno przebiegu co aktualizacja: maszyny po kolei, output na żywo, zwijanie do belki z jednym wierszem i pełny ekran. Okno pojawia się też dla kopii uruchomionej przez Proxmoxa z harmonogramu.
- Kopie: trwającą kopię można przerwać (po potwierdzeniu), a „Uruchom teraz” i „Zrób kopię” czekają, aż się skończy.
- Kopie: zadania można tworzyć i usuwać. Usunięcie zadania nie rusza kopii, które już zrobiło.
- Powiadomienia: nieudana kopia, maszyna w żadnym zadaniu, nieudane zadanie serwera kopii, kończący się certyfikat albo miejsce na serwerze kopii. Baldur sprawdza to co pół godziny, to samo zgłasza raz i przypomina po trzech dniach. Wyłącznik jest w Ustawieniach.
- Przy „Kopie” w menu jest licznik spraw wymagających uwagi.
- Kopie: przebieg maszyny, której już nie ma, jest opisany jako „usunięta”, a przerwana kopia nie liczy się jako błąd.
- Konto tylko do podglądu nie widzi już adresów usług (domen), tylko ich liczbę i stan. Widzi zakładkę „Serwer kopii” bez logów i szczegółów błędów.
- Kopie: „Uruchom teraz” działa też z tokenem bez prawa Datastore.Allocate na magazynie. Kopia rusza wtedy bez usuwania starych kopii, a Baldur o tym mówi.
- Kopie: harmonogram z Proxmoxa czyta się po ludzku, np. „1., 3. wtorek miesiąca 07:05” zamiast „tue *-*-1..7,15..21 07:05:00”. W edycji doszły „Dni miesiąca” i „Tygodnie miesiąca”.
- Nowy ekran Kopie: zadania kopii z Proxmoxa, ostatnia kopia każdej maszyny i ostatnie przebiegi. Ostrzega, gdy kopia jest spóźniona albo maszyna nie jest w żadnym zadaniu.
- Kopie: ostatnie przebiegi mają nagłówki kolumn i przycisk Log, dla trwającej kopii na żywo.
- Kopie: „spóźniona” liczy się według harmonogramu maszyny (zadanie raz na dwa tygodnie nie świeci się po 36 h), a niedokończona kopia nie liczy się jako ostatnia.
- Zadanie kopii można edytować (kiedy, które maszyny, magazyn, ile trzymać), włączyć, wyłączyć i uruchomić od ręki.
- Pulpit: po rozwinięciu wiersza widać znaczniki kontenera z Proxmoxa, a nagłówek „Ostatnio apt” stoi nad swoją kolumną.
- Zadanie na pełnym ekranie: pastylka bieżącego kroku jest nad listą maszyn i nie przesuwa już ekranu.
- Pasek postępu sprawdzania nie skacze już do 100% i z powrotem, a w okienku i na pełnym ekranie ma ten sam kolor.
- Podpowiedzi schowane w ikonach (i): dymek po najechaniu, na telefonie po dotknięciu. Ostrzeżenia i stan zostają widoczne.
- Narzędzia: przyciski „Sprawdź na sucho” i „wykonaj” w nagłówku kafla Maszyny.
- Formularz nowego kontenera otwiera się kilka razy szybciej: Baldur pyta Proxmoxa o wszystko naraz, a nie po kolei.
- Sieć: rozwinięcie „Poprzednie” w jednym kaflu nie rozciąga już drugiego.
- Czarna ramka nie zostaje po kliknięciu myszą na pozycji menu ani na „Poprzednie”. Pojawia się tylko przy chodzeniu klawiszem Tab.
- Logi wypełniają całą wysokość okna: lista i treść logu przewijają się osobno, a nagłówek logu z filtrami zostaje na miejscu.
- Logi: lista pogrupowana dniami, co drugi wiersz ciemniejszy, a „tool” nazywa się teraz „narzędzie”.
- O programie: oba kafle mają tę samą szerokość i stoją na środku.
- Przełącznik motywu w menu: najpierw Jasny, potem Ciemny.
- Stopka na dole ekranów i na stronie logowania.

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
