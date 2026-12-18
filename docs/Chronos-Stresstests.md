# Stresstests: Grenzen von Chronos

> Zur Übersicht: [Beispiel mutex-race](../README.md#ein-bug-als-einstieg-mutex-race) · [Grenzen von Chronos](../README.md#grenzen-von-chronos-false-positives-und-false-negatives)

Chronos verfolgt geschützte Speicherzugriffe, um Races zu finden. Dieser Artikel prüft anhand minimaler Go-Programme, wo dieses Verfahren an seine Grenzen stößt. Die Testprogramme liegen in `src/github.com/seminar/` und lassen sich mit [test-src.sh](../test-src.sh) reproduzieren. Das Ergebnis wird in [chronos-report.md](../chronos-report.md) festgehalten.

Die Aufgabe nennt zwei Fälle: ein Race mit `sync.Mutex` und ein Race mit Channels oder `sync.WaitGroup`. Zusätzlich wurden Kontrollprogramme ohne Race geschrieben, damit sich die Ergebnisse einordnen lassen.

## Test 1: Race mit `sync.Mutex`

Programm: [mutex-race/main.go](../src/github.com/seminar/mutex-race/main.go)

`Increment` hält den Mutex, `Reset` nicht. Damit ist der Inkrement-Zugriff geschützt, der Reset-Zugriff aber nicht; die beiden konkurrierenden Zugriffe auf `c.value` sind nicht gemeinsam synchronisiert.

Chronos meldet:

```
Potential race condition:
 Access1:
        c.value++
 Access2:
        c.value = 0 // BUG: missing c.mu.Lock()
```

**Bewertung:** Chronos erkennt das Race. Die beiden Zugriffe werden über unterschiedliche Aufrufpfade erreicht. Die saubere Vergleichsvariante ohne Race steht im Artikel [Chronos einrichten und erste Tests](Chronos-Einrichtung.md).

## Test 2: Race neben einem Channel

Programm: [chan-race/main.go](../src/github.com/seminar/chan-race/main.go)

Der Empfang `<-done` ordnet `x = 1` vor dem Lesen in `main`. Die Zuweisung `x = 2` ist dagegen nach dem Senden nicht mit dem Lesen synchronisiert. Es handelt sich also um ein echtes Race neben einem Channel, der einen Teil des Programms synchronisiert.

Chronos meldet beide Schreibzugriffe gegen das Lesen:

```
Potential race condition:
 Access1:
        x = 1
 Access2:
        println(x)
=========================
Potential race condition:
 Access1:
        x = 2 // BUG: not synchronized with the read in main
 Access2:
        println(x)
```

**Bewertung:** Das echte Race wird gefunden. Zusätzlich wird aber der geordnete Zugriff `x = 1` gemeldet, weil Chronos Channels nicht als Synchronisation modelliert. Das Werkzeug kann geordnete und ungeordnete Zugriffe nicht unterscheiden: Jedes Paar von Zugriffen aus verschiedenen Goroutinen auf `x` wird gemeldet.

## Test 3: Kein Race mit `sync.WaitGroup`

Programm: [waitgroup-sync/main.go](../src/github.com/seminar/waitgroup-sync/main.go)

Dieses Programm ist absichtlich race-frei. `wg.Done()` und `wg.Wait()` ordnen `x = 1` vor `println(x)`. Meldet Chronos dennoch ein Race, zeigt das, dass auch `WaitGroup` nicht als Synchronisation behandelt wird.

Chronos meldet:

```
Potential race condition:
 Access1:
        x = 1
 Access2:
        println(x)
```

**Bewertung:** Falsch-positiver Befund. Die dokumentierte Einschränkung gilt für WaitGroups genauso wie für Channels: Nur Mutexe zählen als Synchronisation.

## Zusätzliche Programme

- [chan-sync/main.go](../src/github.com/seminar/chan-sync/main.go): Dasselbe Experiment mit einem Channel statt einer WaitGroup. Sende- und Empfangsoperation ordnen den Schreibzugriff vor dem Lesen. Chronos meldet trotzdem ein Race. Die Ausgabe hat dieselbe Form wie im WaitGroup-Fall.
- [chan-control/main.go](../src/github.com/seminar/chan-control/main.go): Kontrollversion zu `chan-missed`. Das Race ist dasselbe, aber die Goroutine ist ein Closure-Literal. Chronos verfolgt das und meldet das Race. Der Fehlbefund im nächsten Punkt liegt damit am `go`-Statement und nicht am Muster des Races.
- [chan-missed/main.go](../src/github.com/seminar/chan-missed/main.go): Ein echtes Race, das Chronos **übersieht**. Die Goroutine ist ein Funktionswert, der aus einem Channel empfangen und mit `go f()` gestartet wird. Chronos verfolgt `go` nur bei bekannten Funktionen und Literalen, daher wird der Schreibzugriff in `f` nicht erfasst.

  ```
  No data races found
  ```

- [helper-race/main.go](../src/github.com/seminar/helper-race/main.go): Ein Race, dessen Schreibzugriff in einer Hilfsmethode liegt, die aus zwei Goroutinen aufgerufen wird. Eine Goroutine hält den Lock, die andere nicht. Chronos folgt dem Aufruf und meldet das Race. Die Behandlung von Zusammenfassungen über den Aufrufgraphen funktioniert also für diese Form.

## Ergebnis

1. Chronos findet einfache Races auf geschützten Speicherzugriffen, auch über Methoden- und Hilfsfunktionsaufrufe.
2. Die Grenze liegt genau dort, wo die Aufgabe hinweist: **Channels und WaitGroups sind für Chronos nicht sichtbar.** Das führt bei korrekt synchronisierten Programmen zu falsch-positiven Befunden (`chan-sync`, `waitgroup-sync`). In Kombination mit der eingeschränkten Behandlung von `go`-Statements entstehen außerdem falsch-negative Befunde (`chan-missed`).
3. In `chan-race` treten beide Effekte gleichzeitig auf. Das Werkzeug meldet das richtige Race, aber auch den geordneten Zugriff. Ein statischer Detektor, der Happens-before-Beziehungen über Channels ignoriert, kann beides nicht trennen.

Eine Einordnung dieser Befunde im Gesamtzusammenhang steht im Artikel [Bewertung: False Positives, False Negatives und Einordnung](Bewertung-FP-FN.md).
