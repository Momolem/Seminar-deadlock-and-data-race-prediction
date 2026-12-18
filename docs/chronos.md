# Wie Chronos funktioniert und wo RELAY einzuordnen ist

> Zur Übersicht: [Chronos am Beispiel](../README.md#chronos-am-beispiel) · [Bezug zwischen Chronos und RELAY](../README.md#bezug-zwischen-chronos-und-relay) · [Grenzen von Chronos](../README.md#grenzen-von-chronos-false-positives-und-false-negatives)

## In Kürze

Chronos ist ein **statischer Data-Race-Detektor für Go**. Ohne das Programm auszuführen, verfolgt er den Code, der von `main` aus erreichbar ist, erfasst Speicherzugriffe zusammen mit den Locks, die bei jedem Zugriff gehalten werden, und meldet Paare von Zugriffen, die dieselbe Speicherstelle treffen können, nebenläufig laufen können, von denen mindestens einer ein Schreibzugriff ist und die keinen gemeinsamen Lock haben.

Eine Meldung ist ein **Kandidat zur Prüfung**, kein Beweis für ein Race. Fehlende Meldungen sind ebenso kein Beweis für Race-Freiheit: Chronos modelliert nur die Synchronisation, die es kennt (siehe [Grenzen](#grenzen)).

## Wie Chronos funktioniert

1. **Laden und SSA erzeugen.** `chronos --file main.go --mod path/to/module` lädt das Programm in Gos SSA-Form. Lock- und Unlock-Funktionen werden vorab identifiziert, und die Analyse beginnt bei `main`. Aus `--mod` wird der Modulname aus den letzten drei Pfadbestandteilen gebildet. Chronos analysiert aufgerufene Funktionen, deren Paketpfad diesen Namen enthält; Standardbibliothek und externe Pakete werden damit üblicherweise übersprungen.

2. **Code durchlaufen.** Chronos folgt direkten Aufrufen, Closures, Interface-Methoden (Implementierungen, die unter den geladenen Laufzeittypen gefunden werden) und `defer`s. Jede Funktion wird mit einem leeren Lockset analysiert, ihr Ergebnis beschreibt also nur, was innerhalb der Funktion passiert. Das Ergebnis wird gecacht und in jeden Aufrufer eingefügt. Eine `go`-Anweisung startet einen neuen Goroutine-Kontext, mit dem Chronos entscheidet, was nebenläufig laufen kann. Rekursion wird mit einem Aufrufstapel abgebrochen.

3. **Erkannte Zugriffe erfassen.** Die vom Analyzer unterstützten Lese- und Schreiboperationen werden mit Wert, Quellposition, Lockset und Goroutine-Kontext gespeichert. Dazu gehören unter anderem Loads, Stores, Feld- und Index-Operationen, Map-Operationen und einige Built-ins. Nur Aufrufe von `Lock` und `Unlock` auf `sync.Mutex` aktualisieren das Lockset. An einem Zusammenführungspunkt von Verzweigungen bleibt ein Lock nur dann "gehalten", wenn jeder Zweig ihn hält. Ein Lock, der in einem Zweig freigegeben wird, gilt als freigegeben (siehe den dokumentierten Schnittfehler unter [Grenzen](#grenzen)).

4. **Mögliche Aliase gruppieren.** Chronos führt eine Points-to-Analyse im Stil von Andersen (`golang.org/x/tools/go/pointer`) auf den Werten der Zugriffe aus. Zugriffe, deren Werte auf dieselbe Allokation zeigen können, werden zusammen gruppiert.

5. **Konflikte melden.** Innerhalb einer Gruppe werden zwei Zugriffe gemeldet, wenn mindestens einer ein Schreibzugriff ist, sie keinen gemeinsamen Lock haben, in verschiedenen Goroutinen liegen und ihre Vektoruhren zeigen, dass sie nebenläufig laufen können. Jede Meldung nennt beide Quellzeilen und den Aufrufpfad zu jedem Zugriff.

## Einordnung von RELAY

[RELAY](../relay.pdf) (Voung, Jhala, Lerner, FSE 2007) ist ein statischer Race-Detektor für C, der auf Linux 2.6.15 (etwa 4,5 Millionen Zeilen) skaliert. Seine Kernidee ist, **jede Funktion unabhängig von ihren Aufrufern zusammenzufassen**, sodass jede Funktion einmal analysiert und das Ergebnis wiederverwendet wird:

- Ein **relatives Lockset** `(L+, L−)` hält fest, welche Locks eine Funktion sicher erwirbt (`L+`, Must-Menge) und freigeben kann (`L−`, May-Menge), jeweils relativ zum Funktionseintritt.
- Ein **geschützter Zugriff** besteht aus einer Speicherstelle, ihrem relativen Lockset und der Angabe, ob es ein Lesen oder ein Schreiben ist.
- Eine **Zusammenfassung** enthält das relative Lockset einer Funktion und ihre geschützten Zugriffe. Zusammenfassungen werden bottom-up über den Aufrufgraphen berechnet und an jeder Aufrufstelle in den Aufrufer eingesetzt, nachdem die Formalparameter durch die tatsächlichen Argumente ersetzt wurden.
- **Warnungen** werden für Paare von Thread-Einstiegspunkten gemeldet, deren Zugriffe aliasen können, von denen mindestens einer ein Schreibzugriff ist und deren Must-Locksets disjunkt sind.

Chronos nutzt einige dieser Ideen, aber nicht den vollständigen Algorithmus:

| RELAY | In Chronos | Wo im Code |
| --- | --- | --- |
| Relatives Lockset `(L+, L−)` | `Lockset` mit `Locks` (Must-Menge) und `Unlocks` (May-Menge). Jede Funktion startet mit einem leeren Lockset, das Ergebnis ist also relativ zum Eintritt. | `domain/Lockset.go`, `ssaUtils/Functions.go` |
| Anwenden der Lock-Wirkung eines Aufgerufenen an der Aufrufstelle (`lockUpdate`) | `UpdateWithNewLockSet`, wenn der Zustand eines Aufrufs zum Aufrufer hinzugefügt wird | `domain/BlockState.go` (`AddFunctionCallState`) |
| Schnitt der Must-Menge und Vereinigung der May-Menge an Zusammenführungen | `MergeSiblingLockset` | `domain/Lockset.go` |
| Geschützter Zugriff `(lvalue, lockset, kind)` | `GuardedAccess` mit Wert, Lockset, Art (Lesen/Schreiben) und Goroutine-Kontext | `domain/GuardedAccess.go` |
| Funktionszusammenfassung, bei späteren Aufrufen wiederverwendet | `FunctionState`, pro Signatur gecacht, Kontext wird beim Wiederverwenden entfernt und neu gesetzt | `ssaUtils/Functions.go`, `domain/FunctionState.go` |
| Thread-Einstiegspunkte | Ein Goroutine-Kontext pro `go`-Anweisung | `ssaUtils/Functions.go` (`GetBlockSummary`) |
| `mayEqual` über einen Points-to-Graphen | Gruppierung der Zugriffswerte über Points-to | `pointerAnalysis/PointerAnalysis.go` |
| Meldung: May-Alias, ein Schreibzugriff, disjunkte Must-Locksets | `IsConflicting`: kein gemeinsamer Lock oder Goroutine, mindestens ein Schreibzugriff, nebenläufig möglich | `domain/GuardedAccess.go` |

### Wo Chronos von RELAY abweicht

- **Keine symbolische Substitution.** RELAY schreibt Zugriffe des Aufgerufenen in Form der tatsächlichen Argumente des Aufrufers um. Chronos behält die SSA-Werte des Aufgerufenen bei und löst Aliase erst am Ende auf, mit einer Points-to-Analyse über das geladene Programm. Bei einem Mutex in einem Strukturfeld identifiziert Chronos den Lock über die Quellposition der Felddeklaration; für andere Werte wird die SSA-Quellposition verwendet. Es bildet also keinen symbolischen Pfad wie `d->priv->lock`. Dadurch können Mutex-Felder desselben Typs in verschiedenen Objekten als derselbe Lock behandelt werden.
- **Top-down von `main`.** RELAY verarbeitet den Aufrufgraphen bottom-up und kann ihn parallelisieren. Chronos startet bei `main` und cacht jede Funktion beim ersten Aufruf. Der Cache ist ein Memo, keine Zusammenfassung, die in bottom-up Reihenfolge aufgebaut wird.
- **Andere Alias-Analyse.** RELAY verwendet die flussinsensitive, unifikationsbasierte Analyse nach Steensgaard, die nahezu linear ist. Chronos verwendet eine inklusionsbasierte Analyse im Stil von Andersen, die präziser, aber teurer ist.
- **Nebenläufigkeit über Vektoruhren.** RELAY vergleicht Paare von Thread-Einstiegspunkten. Chronos gibt jeder Goroutine eine Vektoruhr, die bei der `go`-Anweisung vom Elternteil kopiert wird.
- **Keine heuristischen Nachfilter.** RELAY nutzt heuristische Filter, um wahrscheinliche False Positives zu entfernen (siehe unten). Chronos hat keine vergleichbaren Qualitätsfilter nach der Analyse; es unterdrückt aber doppelte Meldungen und prüft unter anderem auf Zugriffe auf unterschiedliche Strukturfelder.
- **Weniger Vorfilterung.** RELAY behält nur Zugriffe, die von globalen Variablen oder Formalparametern erreichbar sind. Chronos behält Zugriffe auf lokale Allokationen und verlässt sich darauf, dass die Alias-Gruppierung nicht konfliktierende Zugriffe verwirft.

### Was das RELAY-Paper zeigt

- Relative Locksets und Zusammenfassungen machen die Analyse modular und skalierbar.
- Die Ergebnisse sind nicht vollständig sound. Das Paper nennt vier Quellen der Unsoundness: Inline-Assembler wird ignoriert, Zeigerarithmetik wird nur unvollständig behandelt, Funktionszeiger werden mit einer Alias-Analyse pro Datei aufgelöst, und die nachträglichen Filter können echte Races entfernen.
- Die Warnungen sind verrauscht: 5022 auf dem Linux-Kernel. Heuristische Filter reduzierten sie auf 161, davon waren 25 von 31 untersuchten echte Races. Die False-Positive-Kategorien des Papers sind Initialisierung, unwahrscheinliches Aliasing, Unsharing, rekursive Locks, nicht parallele Threads und bedingtes Locking.
- Die Analysezeit sank von 72 Stunden auf einem Rechner auf 5 Stunden, als die bottom-up-Arbeit parallelisiert wurde.

Chronos teilt das Design aus relativen Locksets und Zusammenfassungen. Nicht geteilt werden die symbolische Ausführung, der parallele bottom-up-Durchlauf und die Filter. RELAY ist ein lockbasierter C-Analyzer und modelliert keine Go-Channels oder `sync.WaitGroup`; Chronos unterstützt diese Synchronisationsregeln ebenfalls nicht.

## Grenzen

Diese stammen aus dem Code und aus unseren Tests ([Stresstests](Chronos-Stresstests.md), [Bewertung](Bewertung-FP-FN.md)):

- **Channel- und `sync.WaitGroup`-Synchronisation, `sync.Once`, Condition Variables und Atomics** werden nicht als Synchronisation modelliert. Das verursacht die False Positives in unseren Channel- und WaitGroup-Beispielen.
- **Nur `sync.Mutex` wird erkannt.** `sync.RWMutex` nicht.
- **Nicht aufgelöste Goroutine-Ziele.** Ein `go f()`, bei dem `f` aus einem Channel stammt, wird nicht aufgelöst, deshalb werden Races in `f` übersehen (`chan-missed`). Ein Closure-Literal wird verfolgt (`chan-control`).
- **Lock-Identität über Felddeklarationen.** Mutex-Felder werden anhand der Position ihrer Deklaration identifiziert, nicht anhand der konkreten Objektinstanz. Gleichnamige Felder desselben Typs können deshalb als gemeinsamer Lock gelten; dadurch kann ein Race fälschlich als geschützt eingestuft und übersehen werden.
- **Vektoruhren werden nicht zusammengeführt.** `VectorClock.MergeClocks` ist definiert, wird aber nie aufgerufen. Chronos übernimmt beim Start einer Goroutine zwar die Vektoruhr des Elternteils, fügt aber keine Ordnung aus späteren Synchronisationsereignissen wie `WaitGroup` oder Channels hinzu.
- **Fehler beim Lockset-Schnitt.** In `domain/Lockset.go` setzt `intersect` sein `found`-Flag zwischen den Iterationen nicht zurück. Nach dem ersten Treffer werden spätere Locks nicht mehr zuverlässig entfernt. Ein Lock, den ein Zweig nicht hält, kann so einen Merge überleben und echte Races verbergen. Beim Schnitt von `{1, 2, 3}` mit `{1}` hängt die Zahl der verbleibenden Schlüssel wegen der nicht festgelegten Map-Iterierungsreihenfolge davon ab, welcher Schlüssel zuerst durchlaufen wird.
- **Cache mit Signatur als Schlüssel.** `functionsCache` verwendet `*types.Signature` als Schlüssel, nicht die Funktion.
- **Abdeckung der Benchmarks.** Die README nennt 244 von 403 (60,5 %) der Go-Race-Testfälle.

## Zeiger in dieses Repository

- Einstiegspunkt und Pipeline: [`chronos/cmd/chronos/main.go`](../chronos/cmd/chronos/main.go), [`chronos/ssaUtils/Functions.go`](../chronos/ssaUtils/Functions.go), [`chronos/ssaUtils/CFG.go`](../chronos/ssaUtils/CFG.go)
- Locksets und Zugriffe: [`chronos/domain/Lockset.go`](../chronos/domain/Lockset.go), [`chronos/domain/BlockState.go`](../chronos/domain/BlockState.go), [`chronos/domain/GuardedAccess.go`](../chronos/domain/GuardedAccess.go), [`chronos/domain/FunctionState.go`](../chronos/domain/FunctionState.go)
- Alias-Analyse und Meldung: [`chronos/pointerAnalysis/PointerAnalysis.go`](../chronos/pointerAnalysis/PointerAnalysis.go), [`chronos/output/warnings.go`](../chronos/output/warnings.go)
- Unterstützte und nicht unterstützte Features: [`chronos/README.md`](../chronos/README.md)
- Unsere Testergebnisse: [Stresstests](Chronos-Stresstests.md), [Bewertung](Bewertung-FP-FN.md). RELAY-Analyse: [RELAY](RELAY-Analyse.md). Generierter Bericht: [`chronos-report.md`](../chronos-report.md)
