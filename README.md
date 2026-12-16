# Chronos & RELAY

Diese Ausarbeitung beantwortet die Aufgabenstellung des Seminars "Deadlock and data race prediction". Der Wortlaut der Aufgabe steht in [Aufgabenstellung.md](Aufgabenstellung.md). Die vertiefenden Artikel sind in den Abschnitten verlinkt.

## Einstieg

- Nebenläufige Programme sind schwer zu testen
- Ein Data Race tritt nur bei bestimmter Reihenfolge auf
- Der Test läuft grün, der Fehler kommt erst in der Produktion

- Heute: **Chronos** (statisches Race-Tool für Go)
- Ein Beispiel, Schritt für Schritt durchgespielt
- Wo Chronos sich irrt
- Vergleich mit dem RELAY-Paper (große C-Programme)

## Dynamic vs. Static

| Dynamisch | Statisch |
| --- | --- |
| Beobachtet einen konkreten Programmlauf | Analysiert den Code ohne ihn auszuführen |
| Findet nur Races, die im Test tatsächlich auftreten | Kann auch nicht ausgeführte Abläufe untersuchen |
| Verpasst ungetestete Abläufe | Muss approximieren und liefert daher mögliche Fehlmeldungen |

**Trade-off:** Laufzeitabdeckung gegen Analyse-Ungenauigkeit.

## Beispiel: `mutex-race`
```go
type Counter struct {
	mu    sync.Mutex
	value int
}

func (c *Counter) Increment() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value++
}

func (c *Counter) Reset() {
	c.value = 0 // BUG: missing c.mu.Lock()
}

func main() {
	c := &Counter{}
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		c.Increment()
	}()

	go func() {
		defer wg.Done()
		c.Reset()
	}()

	wg.Wait()
}
```

Die Einrichtung des Werkzeugs wird im Artikel [Chronos einrichten und erste Tests](docs/Chronos-Einrichtung.md) beschrieben, die Stresstests im Artikel [Stresstests: Grenzen von Chronos](docs/Chronos-Stresstests.md).

## Was ist ein Data Race?

Zwei Goroutines (nebenläufige Go-Ausführungen) greifen auf dieselbe
Speicherstelle zu, und:

- mindestens ein Zugriff ist ein **Schreibzugriff**
- die Zugriffe sind **nicht ausreichend synchronisiert**

## Locksets: Relevanz für Data Races

Ein **Lockset** ist die Menge der Locks, die beim Speicherzugriff gehalten
werden.

- `Increment`: write `c.value` mit Lockset `{c.mu}` (G1)
- `Reset`: write `c.value` mit Lockset `{}` (G2)

Ein Race ist nur möglich, wenn alle vier Bedingungen gelten:

| Bedingung | Im Beispiel |
| --- | --- |
| Gleiche Speicherstelle (Aliasing) | `c.value` in beiden Goroutines |
| Mindestens ein Schreibzugriff | `c.value++` und `c.value = 0` |
| Nebenläufig: keine Reihenfolge zwischen den Zugriffen | G1 und G2 sind nicht geordnet |
| Kein gemeinsamer Lock: Schnitt der Locksets leer | `{c.mu} ∩ {} = ∅` |

> Disjunkte Locksets sind ein **Hinweis auf ein mögliches Race**, kein Beweis.
> Ein gemeinsamer Lock auf beiden Seiten schützt dagegen den Zugriff.

Die Erfassung der Locksets durch Chronos wird in [docs/chronos.md](docs/chronos.md#how-chronos-works) (Schritt 3 der Analysepipeline) beschrieben.

## Chronos am Beispiel

Chronos ist ein **statischer Race-Detektor für Go**, geschrieben in Go.

```mermaid
flowchart TD
    A[Go-Programm] --> B[In SSA-Zwischenform umwandeln]
    B --> C[Erreichbare Funktionen und Goroutine-Starts verfolgen]
    C --> D[Speicherzugriffe und Locksets erfassen]
    D --> E[Mögliche Aliase bestimmen]
    E --> F[Konflikte vergleichen]
    F --> G[Mögliche Race-Kandidaten melden]
```

Am Beispiel von vorhin:

1. **SSA:** Der Code wird in SSA-Form überführt, Kontrollfluss und Aufrufe sind explizit.
2. **Verfolgen:** Chronos startet bei `main` und erkennt die beiden `go`-Starts als Goroutinen G1 und G2.
3. **Zugriffe und Locksets:** G1 schreibt `c.value` mit `{c.mu}`, G2 schreibt `c.value` mit `{}`.
4. **Aliase:** Eine Points-to-Analyse zeigt, dass beide Zugriffe dasselbe `Counter`-Objekt betreffen.
5. **Konflikte:** Vektoruhren zeigen, dass G1 und G2 nicht geordnet sind. Der Lockset-Schnitt ist leer, also wird gemeldet.

Der Ablauf der Analyse wird in [docs/chronos.md](docs/chronos.md#how-chronos-works) systematisch dargestellt. Die Problematik der Alias-Bestimmung und die Überapproximation der Andersen-Analyse werden in [Aliasproblem](Aliasproblem.md) sowie in [Aliasing: Wie die Andersen-Analyse einen Fehlalarm erzeugt](docs/Aliasing-Ueberapproximation.md) vertieft.

```go
func (c *Counter) Increment() {
	c.mu.Lock()           // [3] Lock: Lockset {} → {c.mu}
	defer c.mu.Unlock()   // [3] Unlock: {c.mu} → {}
	c.value++             // [3] write c.value, Lockset {c.mu}           (G1)
}

func (c *Counter) Reset() {
	c.value = 0           // [3] write c.value, Lockset {}               (G2)  <- BUG
}

func main() {
	c := &Counter{}       // [4] Aliase: beide Zugriffe betreffen dieses Objekt
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {           // [2] go-Start: Goroutine G1 → Increment
		defer wg.Done()
		c.Increment()
	}()
	
	go func() {           // [2] go-Start: Goroutine G2 → Reset
		defer wg.Done()
		c.Reset()
	}()
	
	wg.Wait()             // [5] Chronos modelliert WaitGroup nicht: keine Ordnung G1/G2
}
```
Die Ausgabe für dieses Programm (gekürzt):

```
Potential race condition:
 Access1:
        c.value++
 Access2:
        c.value = 0 // BUG: missing c.mu.Lock()
```

> Chronos meldet **Kandidaten**, keinen Beweis für einen konkreten fehlerhaften Lauf.

## Grenzen von Chronos: False Positives und False Negatives

Die dokumentierten Einschränkungen des Werkzeugs sind in [docs/chronos.md](docs/chronos.md#limitations) zusammengestellt. Die zugehörigen Testläufe zu False Positives und False Negatives finden sich im Artikel [Stresstests: Grenzen von Chronos](docs/Chronos-Stresstests.md), ihre Einordnung im Artikel [Bewertung: False Positives, False Negatives und Einordnung](docs/Bewertung-FP-FN.md).

### False Positive

```go
func main() {
	x := 0
	done := make(chan struct{})

	go func() {
		x = 1
		done <- struct{}{}
	}()

	<-done
	println(x)
}
```
- Channels synchronisieren hier Zugriffe
- Chronos modelliert Channels nicht
-> False positives

```
Potential race condition:
 Access1:
        x = 1
 Access2:
        println(x)
```

### False Negative

```go
func main() {
	x := 0
	tasks := make(chan func(), 1)
	done := make(chan struct{})

	tasks <- func() {
		x = 2
		done <- struct{}{}
	}

	f := <-tasks
	go f()

	x = 1
	<-done
	println(x)
}
```

`f` ist ein Funktionswert aus einem Kanal. Chronos verfolgt `go f()` nur bei
bekannten Funktionen und Closures. 
-> **Race übersehen**.

Chronos-Ausgabe:

```
No data races found
```

## RELAY am selben Beispiel

Eine zusammenfassende Analyse des RELAY-Papers, die den Fokus auf die Konstruktion der Funktionszusammenfassungen legt, findet sich im Artikel [RELAY: Zusammenfassungen für skalierbare Race-Erkennung](docs/RELAY-Analyse.md).

RELAY analysiert große C-Programme (Linux, ca. 4,5 Mio. Zeilen) skalierbar.
Kernidee sind **relative Locksets** `(L+, L−)` relativ zum Funktionseintritt:

- `L+`: Locks, die auf jedem Pfad sicher erworben wurden
- `L−`: Locks, die auf einem Pfad freigegeben worden sein können

Eine **Funktionszusammenfassung** beschreibt Zugriffe und Lock-Wirkung relativ
zu den Parametern. Sie wird beim Aufruf mit den echten Argumenten eingesetzt,
statt die Funktion für jeden Aufrufer neu zu analysieren.

Sinngemäß nach dem Paper-Verfahren, angewendet auf `mutex-race`:

```go
func (c *Counter) Increment() {
	c.mu.Lock()           // L+ = {c.mu}
	defer c.mu.Unlock()   // am Exit: L− = {c.mu}
	c.value++             // Zusammenfassung: write c.value, ({c.mu}, {})
}

func (c *Counter) Reset() {
	c.value = 0           // Zusammenfassung: write c.value, ({}, {})
}
```

1. **Reset (Blatt):** Schreibzugriff auf `c.value`, Zusammenfassung `({}, {})`, keine Lock-Wirkung.
2. **Increment:** Schreibzugriff auf `c.value` mit `({c.mu}, {})`. Am Exit ist `c.mu` freigegeben, also Lock-Wirkung `({}, {c.mu})`.
3. **Warnung:** Die Zugriffe der beiden Thread-Einstiege werden paarweise verglichen. Gleiche Speicherstelle, mindestens ein Schreibzugriff, `{c.mu} ∩ {} = ∅` → **Warnung**.

**Nutzen:** Die Zusammenfassung von `Increment` lässt sich an jeder Stelle
wiederverwenden, an der `Increment` aufgerufen wird, ohne die Funktion neu zu analysieren.

> RELAY ist **nicht vollständig sound**: Auf dem Linux-Kernel erzeugte RELAY 5022
> Warnungen. Erst nach heuristischen Filtern blieben 161, davon waren in der
> untersuchten Stichprobe 25 von 31 echte Races.

## Bezug zwischen Chronos und RELAY

Chronos nennt das RELAY-Paper in seiner README unter den Credits. Die Konzepte
(relative Locksets, Zusammenfassungen) sind im Code erkennbar, die Umsetzung
unterscheidet sich aber.

Eine systematische Gegenüberstellung beider Ansätze bietet [docs/chronos.md](docs/chronos.md#where-chronos-differs-from-relay). Die Unterschiede in der Alias-Analyse werden in [Aliasproblem](Aliasproblem.md) behandelt.

| Gemeinsam | Unterschied |
| --- | --- |
| Zugriffe mit Lockset erfassen | RELAY: bottom-up über den Aufrufgraphen. Chronos: ab `main` |
| Lock-Wirkung über Aufrufe hinweg verfolgen | Beide mit relativen Locksets. Chronos setzt Parameter nicht um |
| Ergebnisse wiederverwenden | RELAY: symbolische Zusammenfassungen, mit den echten Argumenten eingesetzt. Chronos: Cache ohne Einsetzen der Argumente |

## Fazit

Eine Bewertung der Ergebnisse im Gesamtzusammenhang findet sich im Artikel [Bewertung: False Positives, False Negatives und Einordnung](docs/Bewertung-FP-FN.md#gesamtbewertung).

- **Locksets:** Ein gemeinsamer Lock schützt einen Zugriff. Disjunkte Locksets sind ein Hinweis, kein Beweis.
- **Chronos:** Findet einfache Mutex-Races. Kanäle und WaitGroups werden nicht als Synchronisation modelliert, daraus entstehen False Positives und False Negatives.
- **RELAY:** Zeigt mit relativen Locksets und Zusammenfassungen, wie sich große Analysen skalierbar machen lassen. Die Analyse ist nicht vollständig sound.
- **Static vs. dynamic:** Ein Trade-off zwischen Laufzeitabdeckung und Analyse-Ungenauigkeit.

## Quellen

- Voung, Jhala, Lerner: *RELAY: Static Race Detection on Millions of Lines of Code*, FSE 2007
- Amit Davidson: *Chronos*, Static Race Detector for Go (github.com/amit-davidson/Chronos)
