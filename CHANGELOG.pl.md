# Dziennik zmian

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
