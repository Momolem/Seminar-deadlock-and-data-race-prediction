# Chronos & RELAY

Diese Ausarbeitung beantwortet die Aufgabenstellung des Seminars "Deadlock and data race prediction". Der Wortlaut der Aufgabe steht in [Aufgabenstellung.md](Aufgabenstellung.md). Die vertiefenden Artikel sind in den Abschnitten verlinkt.

Die Online Version dieser Ausführung ist unter https://github.com/Momolem/Seminar-deadlock-and-data-race-prediction/ zu finden.
![QR-Code zum Repo](qr-repo.png)

## Einstieg

- Warum Data Races in Tests leicht unentdeckt bleiben
- Was ein Data Race ist und wie Locksets bei seiner Erkennung helfen
- Wie Chronos ein konkretes Go-Beispiel analysiert
- Welche False Positives und False Negatives dabei auftreten können
- Was RELAY anders macht und wie sich die Ansätze unterscheiden

## Ein Bug als Einstieg: `mutex-race`

Auf den ersten Blick schützt der Mutex den Zähler. Aber gilt das für jeden Zugriff?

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

`Increment` hält den Mutex beim Schreiben, `Reset` dagegen nicht. Was bedeutet das für die Sicherheit des Programms?

## Was ist ein Data Race?

Ein Data Race liegt vor, wenn zwei Goroutines (nebenläufige Go-Ausführungen) auf dieselbe Speicherstelle zugreifen und:

- mindestens ein Zugriff ist ein **Schreibzugriff**
- die Zugriffe sind **nicht ausreichend synchronisiert**

Im Beispiel schreiben `Increment` und `Reset` beide auf `c.value`. Da `Reset` den Mutex nicht verwendet, sind diese Zugriffe nicht durch denselben Lock geschützt. Es kann daher zu einem Data Race kommen.

## Einordnung

Chronos und RELAY sind beide **statische Race-Analysewerkzeuge**: Sie analysieren Programmcode, statt konkrete Programmläufe zu beobachten.

- **Chronos** ist ein Race-Detektor für Go. Er erfasst Speicherzugriffe und Locksets, bestimmt mögliche Aliase und meldet Konflikte als Race-Kandidaten.
- **RELAY** ist ein im Paper beschriebenes Analysewerkzeug für C, ausgelegt auf große Programme. Es berechnet bottom-up Funktionszusammenfassungen auf Basis relativer Locksets.

Beide Ansätze nutzen Locksets, um zu beurteilen, ob Zugriffe durch gemeinsame Locks geschützt sind.

## Locksets: Relevanz für Data Races

Ein **Lockset** ist die Menge der Locks, die beim Speicherzugriff gehalten
werden.

Chronos leitet das Lockset aus dem Programmtext ab: Zu Beginn ist die Menge leer. `Lock` fügt den Lock hinzu, `Unlock` entfernt ihn. Bei `Increment` wird `c.mu` vor dem Zugriff erworben; bei `Reset` fehlt das Lock:

```go
func (c *Counter) Increment() {
	c.mu.Lock()       // Lockset: {} → {c.mu}
	c.value++         // write c.value, Lockset {c.mu} (G1)
	c.mu.Unlock()     // Lockset: {c.mu} → {}
}

func (c *Counter) Reset() {
	c.value = 0       // write c.value, Lockset {} (G2) <- BUG
}
```

Damit hat G1 beim Zugriff auf `c.value` das Lockset `{c.mu}`, G2 dagegen `{}`.

Chronos meldet mit seinem Lockset-Modell einen möglichen Konflikt, wenn alle vier Bedingungen erfüllt sind:

| Bedingung | Im Beispiel |
| --- | --- |
| Gleiche Speicherstelle (Aliasing) | `c.value` in beiden Goroutines |
| Mindestens ein Schreibzugriff | `c.value++` und `c.value = 0` |
| Nebenläufig: keine Reihenfolge zwischen den Zugriffen | G1 und G2 sind nicht geordnet |
| Kein gemeinsamer erkannter Lock: Schnitt der Locksets leer | `{c.mu} ∩ {} = ∅` |

> Disjunkte Locksets sind ein **Hinweis auf einen möglichen Konflikt**, kein Beweis für ein Race: Andere Synchronisation kann Zugriffe trotzdem ordnen. Ein gemeinsamer, korrekt verwendeter Mutex schützt dagegen beide Zugriffe.

Wie Chronos die Locksets im Analyseablauf weiterverarbeitet, steht in [docs/chronos.md](docs/chronos.md#wie-chronos-funktioniert).

### RELAY am selben Beispiel

RELAY ist kein Go-Werkzeug, sondern ein im Paper beschriebener statischer Race-Detektor für C. Das folgende Beispiel überträgt die Grundidee der Funktionszusammenfassungen sinngemäß auf `mutex-race`; es zeigt also, wie RELAYs Verfahren die Zugriffe einordnen würde, nicht die Ausgabe eines Laufs von RELAY.

RELAY analysiert große C-Programme (Linux, ca. 4,5 Mio. Zeilen) skalierbar.
Kernidee sind **relative Locksets** `(L+, L−)` relativ zum Funktionseintritt:

- `L+`: Locks, die auf jedem Pfad sicher erworben wurden
- `L−`: Locks, die auf einem Pfad freigegeben worden sein können

Eine **Funktionszusammenfassung** beschreibt Zugriffe und Lock-Wirkung relativ
zu den Parametern. Sie wird beim Aufruf mit den echten Argumenten eingesetzt,
statt die Funktion für jeden Aufrufer neu zu analysieren.

Auf `mutex-race` übertragen ergibt sich sinngemäß:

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

Eine zusammenfassende Analyse des RELAY-Papers, die den Fokus auf die Konstruktion der Funktionszusammenfassungen legt, steht im Artikel [RELAY: Zusammenfassungen für skalierbare Race-Erkennung](docs/RELAY-Analyse.md).

## Statische vs. dynamische Analyse

Für Chronos bedeutet das: Es kann auch mögliche, im Test nicht ausgeführte Abläufe untersuchen. Dafür muss es Verhalten approximieren und kann Fehlmeldungen erzeugen.

| Dynamische Analyse | Statische Analyse |
| --- | --- |
| Beobachtet einen konkreten Programmlauf | Analysiert den Code ohne ihn auszuführen |
| Findet nur Races, die im Test tatsächlich auftreten | Kann auch nicht ausgeführte Abläufe untersuchen |
| Verpasst ungetestete Abläufe | Muss approximieren und liefert daher mögliche Fehlmeldungen |

**Trade-off:** Laufzeitabdeckung gegen Analyse-Ungenauigkeit.

### Chronos am Beispiel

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

Die einzelnen Analysephasen sind auch in [docs/chronos.md](docs/chronos.md#wie-chronos-funktioniert) ausführlich beschrieben.

Mehr zur Inbetriebnahme von Chronos und den ersten Testläufen steht im Artikel [Chronos einrichten und erste Tests](docs/Chronos-Einrichtung.md). Wie sich Chronos an schwierigen Programmen verhält, zeigt der Artikel [Stresstests: Grenzen von Chronos](docs/Chronos-Stresstests.md).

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

Aliasing, also die Frage, welche Zeiger auf dasselbe Objekt zeigen, ist dabei eine zentrale Herausforderung. Mehr dazu im Abschnitt [Aliasanalyse](#aliasanalyse-andersen-vs-steensgaard). Der vollständige Analyseablauf steht in [docs/chronos.md](docs/chronos.md#wie-chronos-funktioniert); ein Fehlalarm-Beispiel zur Andersen-Analyse wird in [Aliasing: Wie die Andersen-Analyse einen Fehlalarm erzeugt](docs/Aliasing-Ueberapproximation.md) genauer erklärt.

Ein wichtiger Teil dieser Konfliktprüfung ist der Vergleich der Locksets. Was diese Mengen aussagen und wie sie bei der Bewertung helfen, zeigt der nächste Abschnitt.

## Aliasanalyse: Andersen vs. Steensgaard

Ein Race existiert nur, wenn beide Zugriffe **dieselbe Speicherstelle** treffen. Statisch wissen wir aber nicht immer, ob zwei Zeiger auf dasselbe Objekt zeigen. Beispiel:

```go
a := &X{} // Objekt A
b := &X{} // Objekt B

p := a    // p zeigt auf A
if cond {
	p = b // oder p zeigt auf B
}
p.v = 1   // auf welches Objekt wird geschrieben?
```

Chronos nutzt `golang.org/x/tools/go/pointer`, das eine Points-to-Analyse im Stil von Andersen implementiert. Jeder Zeiger hat eine eigene Objektmenge; `pts(p)` bezeichnet die Menge der Objekte, auf die `p` zeigen kann. Bei einer Zuweisung `y = x` wächst `pts(y)` um die Objekte aus `pts(x)`. Die Mengen wachsen nur, und die Reihenfolge der Zuweisungen wird ignoriert.

Im Beispiel ergibt sich:

```go
a := &X{} // a: {A}
b := &X{} // b: {B}

p := a    // p: {A}
if cond {
	p = b // p: {A, B}; die frühere Zuweisung bleibt berücksichtigt
}
p.v = 1   // möglicher Zugriff auf {A, B}
          // a und b bleiben getrennt: {A} und {B}
```

Der Schreibzugriff wird den Gruppen für A und B zugeordnet. Die Menge beschreibt mögliche Ziele, nicht das tatsächliche Ziel an einem bestimmten Programmpunkt. Diese Überapproximation allein beweist noch keinen False Positive: Dazu braucht es etwa einen weiteren Zugriff auf B. Wenn dieser nur unter Kontrollflussbedingungen auftritt, die sich mit `p` als A ausschließen, die Analyse diese Bedingungen aber nicht erhält, kann sie die Zugriffe trotzdem vergleichen. Obwohl sie zur Laufzeit nie dieselbe Speicherstelle treffen, entsteht so ein **False Positive**.

- **Andersen-Analyse** (inklusionsbasiert, von Chronos verwendet): Es gilt `pts(y) ⊇ pts(x)`. Jeder Zeiger behält seine eigene Menge, und die Mengen wachsen nur. Das ist meist präziser, aber aufwendiger. Im Beispiel gilt nach der Verzweigung `pts(p) = {A, B}`.
- **Steensgaard-Analyse** (unifikationsbasiert, von RELAY verwendet): `x` und `y` werden zu einer gemeinsamen Klasse vereinigt. Alle Zeiger der Klasse teilen sich dieselbe Menge. Das ist sehr schnell (fast linear), aber gröber. Im Beispiel landen `a`, `p` und `b` in einer Klasse, und beide Objekte gehören zum selben Repräsentanten.

Beide Verfahren sind flussinsensitiv: Sie berücksichtigen nicht die genaue Reihenfolge der Zuweisungen. Chronos gruppiert Zugriffe nach den Objekten in ihren Points-to-Mengen und prüft innerhalb jeder Gruppe Zugriffspaare: mindestens ein Schreibzugriff, möglicherweise nebenläufig und ohne gemeinsamen Lock. Mehr Details und weitere Beispiele stehen im Artikel [Aliasproblem](Aliasproblem.md).

## Grenzen von Chronos: False Positives und False Negatives

Eine statische Analyse approximiert das Programmverhalten. Dabei sind zwei Arten von Fehlern möglich:

- **False Positive (Fehlalarm):** Das Tool meldet ein Race, das im Programm in Wirklichkeit nicht vorkommt.
- **False Negative (übersehenes Race):** Ein echtes Race wird vom Tool nicht gemeldet.

Bei Chronos können False Positives entstehen, wenn Aliase ungenau bestimmt oder Synchronisationsmechanismen nicht berücksichtigt werden. Channels und WaitGroups werden nicht als Synchronisation modelliert; `sync.RWMutex` wird ebenfalls nicht erkannt. Ein False Negative kann auftreten, wenn Chronos das Ziel einer Goroutine nicht auflösen kann, etwa bei `go f()`, wenn `f` als Funktionswert aus einem Channel kommt.

Die vollständige Liste der dokumentierten Einschränkungen steht in [docs/chronos.md](docs/chronos.md#grenzen). Die Testläufe dazu sind im Artikel [Stresstests: Grenzen von Chronos](docs/Chronos-Stresstests.md) beschrieben, ihre Einordnung im Artikel [Bewertung: False Positives, False Negatives und Einordnung](docs/Bewertung-FP-FN.md).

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

## Bezug zwischen Chronos und RELAY

Chronos nennt das RELAY-Paper in seiner README unter den Credits. Die Konzepte
(relative Locksets, Zusammenfassungen) sind im Code erkennbar, die Umsetzung
unterscheidet sich aber.

Die Tabelle zeigt die wichtigsten Gemeinsamkeiten und Unterschiede. Chronos übernimmt die Idee der relativen Locksets, setzt aber die Parameter nicht um und arbeitet vom `main`-Einstieg aus statt bottom-up. Die Unterschiede in der Alias-Analyse (Andersen gegen Steensgaard) stehen im Abschnitt [Aliasanalyse](#aliasanalyse-andersen-vs-steensgaard).

Eine systematische Gegenüberstellung beider Ansätze steht in [docs/chronos.md](docs/chronos.md#wo-chronos-von-relay-abweicht). Die Alias-Unterschiede sind im Artikel [Aliasproblem](Aliasproblem.md) ausgeführt.

| Gemeinsam | Unterschied |
| --- | --- |
| Zugriffe mit Lockset erfassen | RELAY: bottom-up über den Aufrufgraphen. Chronos: ab `main` |
| Lock-Wirkung über Aufrufe hinweg verfolgen | Beide mit relativen Locksets. Chronos setzt Parameter nicht um |
| Ergebnisse wiederverwenden | RELAY: symbolische Zusammenfassungen, mit den echten Argumenten eingesetzt. Chronos: Cache ohne Einsetzen der Argumente |

## Fazit

- **Locksets:** Ein gemeinsamer Lock schützt einen Zugriff. Disjunkte Locksets sind ein Hinweis, kein Beweis.
- **Chronos:** Findet das gezeigte Mutex-Race. Weil Channels und WaitGroups nicht als Synchronisation modelliert werden, entstehen False Positives; nicht aufgelöste Goroutine-Ziele wie `go f()` können zu False Negatives führen.
- **Aliasing:** Die Analyse muss mögliche gemeinsame Speicherziele abschätzen. Chronos nutzt Andersen, RELAY Steensgaard; beide approximieren, aber mit unterschiedlicher Präzision.
- **RELAY:** Zeigt mit relativen Locksets und Zusammenfassungen, wie sich große Analysen skalierbar machen lassen. Die Analyse ist nicht vollständig sound.
- **Statisch vs. dynamisch:** Ein Trade-off zwischen Laufzeitabdeckung und Analyse-Ungenauigkeit.

Eine ausführliche Bewertung der Ergebnisse im Gesamtzusammenhang steht im Artikel [Bewertung: False Positives, False Negatives und Einordnung](docs/Bewertung-FP-FN.md#gesamtbewertung).

## Quellen

- Voung, Jhala, Lerner: *RELAY: Static Race Detection on Millions of Lines of Code*, FSE 2007
- Amit Davidson: *Chronos*, Static Race Detector for Go (github.com/amit-davidson/Chronos)
