# Chronos einrichten und erste Tests

> Zur Übersicht: [Beispiel mutex-race](../README.md#ein-bug-als-einstieg-mutex-race)

Dieser Artikel dokumentiert die Inbetriebnahme von Chronos, einem statischen Race-Detektor für Go. Er beschreibt, welche Hürden bei der Einrichtung auftreten, und prüft die Funktionsfähigkeit anhand zweier Programme.

## Hürden bei der Einrichtung

- Chronos läuft nur mit Go 1.15.
- Die Analyse arbeitet nur korrekt, wenn die Ordnerstruktur dem Schema `{VCS}/{Firma}/{Modul}` entspricht. Die Testprogramme liegen deshalb unter `src/github.com/seminar/`.

## Testläufe

### Programm ohne Race: `mutex`

Das Programm [mutex/main.go](../src/github.com/seminar/mutex/main.go) verwendet `sync.Mutex` korrekt. Chronos meldet:

```
No data races found
```

### Referenzbeispiel aus der Chronos-Dokumentation: `race`

Das Programm [race/main.go](../src/github.com/seminar/race/main.go) enthält zwei unsynchronisierte Schreibzugriffe auf `a.X`. Chronos meldet:

```
Potential race condition:
Access1:
        a.X = 2
        ^
/workspaces/Seminar/src/github.com/seminar/race/main.go:7:6 ->
/workspaces/Seminar/src/github.com/seminar/race/main.go:12:4

Access2:
        a.X = 1
        ^
/workspaces/Seminar/src/github.com/seminar/race/main.go:7:6 ->
/workspaces/Seminar/src/github.com/seminar/race/main.go:11:3 ->
/workspaces/Seminar/src/github.com/seminar/race/main.go:10:5
```

Chronos erkennt das Race und gibt für beide Zugriffe den Aufrufpfad an. Damit ist die Einrichtung funktionsfähig. Die Ausgabe des Referenzbeispiels dient als Kontrolle dafür, dass die Analyse tatsächlich läuft und nicht nur leer meldet.

## Einordnung

Die beiden Testläufe zeigen, dass die Einrichtung für diese einfachen Fälle funktioniert; sie belegen keine allgemeine Korrektheit des Analyzers. Die Ergebnisse für die im Bericht enthaltenen weiteren Testprogramme sind in [chronos-report.md](../chronos-report.md) festgehalten. Die Stresstests mit Channels und WaitGroups werden im Artikel [Stresstests: Grenzen von Chronos](Chronos-Stresstests.md) behandelt.
