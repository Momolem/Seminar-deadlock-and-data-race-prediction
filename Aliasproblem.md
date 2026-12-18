# Aliasproblem

## Das Problem

Es liegt nur dann eine Racecondition bei Datenzugriffen vor, wenn die Zugriffe die selbe Speicherstelle betreffen. Bei einer statischen Analyse ist es nicht immer sicher zu erkennen ob zwei Variablen auf das selbe Objekt zeigen oder nicht, da hier die Laufzeitinformationen nicht verfügbar sind. Genau das ist das Aliasproblem und stellt eine der Herausforderungen von statischen Analysetools dar.

Beispiel:
```go
c := &Counter{}
go c.Increment()   // betrifft c.value
go c.Reset()       // betrifft c.value
```

In dem Beispiel ist offensichtlich, dass `c` sich auf die selbe Speicherstelle bezieht. In echtem Code ist das oft nicht der Fall, da Zeiger oft durch mehrere Funktionen weitergereicht werden. Deshalb muss ein statisches Verfahren das Verhalten annähern.

- **Zu grob:** Verschiedene Objekte werden als Alias behandelt → **False Positives**.
- **Zu fein oder falsch:** Echte Aliase werden übersehen → **False Negatives**.

Anschließend wird betrachtet welche Verfahren Chronos und RELAY verwenden um das Aliasproblem zu lösen.

Im Folgenden bezeichnet `pts(p)` die Menge der Objekte, auf die ein Zeiger `p` zeigen kann.

Zwei Verfahren, die Chronos und RELAY verwenden, werden über die Zuweisung `y = x` unterschieden:

- **Andersen-Analyse** (inklusionsbasiert): Es gilt `pts(y) ⊇ pts(x)`. Jeder Zeiger behält seine eigene Menge, und die Mengen wachsen nur. Das ist präziser, aber aufwendiger.
- **Steensgaard-Analyse** (unifikationsbasiert): `x` und `y` werden zu einer gemeinsamen Klasse vereinigt. Alle Zeiger der Klasse teilen sich dieselbe Menge. Das ist sehr schnell (fast linear), aber gröber.

---

## Chronos

**Verfahren:** Chronos nutzt `golang.org/x/tools/go/pointer`, eine Points-to-Analyse aus den Go-Tools. Die Analyse wird im Paket `pointerAnalysis` (`chronos/pointerAnalysis/PointerAnalysis.go`) aufgerufen. Chronos implementiert keine eigene Alias-Analyse. Das Paket setzt laut Dokumentation die Andersen-Analyse um (Andersen 1994). Auf pkg.go.dev ist es für die aktuelle Version des Moduls nicht mehr enthalten (`v0.1.0-deprecated`). Chronos nutzt die Version von 2020.

**Ablauf (`pointerAnalysis.Analysis`):**

1. Für jeden Speicherzugriff mit einem zeigerfähigen Typ wird eine Points-to-Abfrage gestellt (`config.AddQuery`).
2. Die Analyse läuft über das Hauptpaket (`Mains`) und berechnet für jede Abfrage `pts(...)`.
3. Die Zugriffe werden nach den Allokationsstellen (`Labels`) gruppiert, auf die ihr Zeiger zeigen kann. Ein Zugriff landet in der Gruppe jeder Allokation, die in seinem `pts` liegt.
4. Innerhalb einer Gruppe werden Zugriffspaare weiter geprüft. Die Prüfung selbst ist hier nicht Thema.

**Im Beispiel `mutex-race`:** `pts(c)` enthält nur das `Counter`-Objekt. Beide Zugriffe `c.value` landen deshalb in derselben Gruppe.

**Beispiel: Flussinsensitivität führt zu einem False Positive**

```go
type Counter struct {
	mu    sync.Mutex
	value int
}

func main() {
	x := &Counter{}     // Objekt A
	y := &Counter{}     // Objekt B

	p := x              // pts(p) = {A} an dieser Stelle
	var wg sync.WaitGroup
	wg.Add(2)

	go write(p, 1, &wg) // G1 bekommt A übergeben

	p = y               // pts(p) = {B} an dieser Stelle

	go write(p, 2, &wg) // G2 bekommt B übergeben
	wg.Wait()
}

func write(q *Counter, v int, wg *sync.WaitGroup) {
	defer wg.Done()
	q.value = v         // in G1 wird A.value geschrieben, in G2 B.value
}
```

Zur Laufzeit gibt es **kein echtes Race**, weil G1 auf A und G2 auf B schreibt.

1. Die Analyse ist flussinsensitiv. `pts(p)` gilt für das ganze Programm und ist daher {A, B}, nicht nur {A} vor und {B} nach `p = y`.
2. Beide Aufrufe `write(p, ...)` übergeben `p`. Deshalb gilt `pts(q) = {A, B}` in beiden Goroutinen.
3. Die Zugriffe `q.value = v` aus G1 und G2 landen in der Gruppe A und in der Gruppe B.
4. In Gruppe A stehen zwei Schreibzugriffe aus verschiedenen Goroutinen → **Meldung (False Positive)**.

**Geprüft mit Chronos (Go 1.15, `alias-fp`):** Chronos meldet genau dieses Paar: `q.value = v` in beiden Goroutinen.

**Ausgabe der Points-to-Analyse** (eigenes Programm `ptsdemo`, das `golang.org/x/tools/go/pointer` direkt aufruft, gleiche Version wie Chronos):

```
write        q          line 10  parameter q : *Counter         pts = {line 16, line 17}
write        wg         line 10  parameter wg : *sync.WaitGroup pts = {line 19}
write        t0         line 12  &q.value [#1]                  pts = {line 16, line 17}
main         t0         line 16  new Counter (complit)          pts = {line 16}
main         t1         line 17  new Counter (complit)          pts = {line 17}
main         t2         line 19  new sync.WaitGroup (wg)        pts = {line 19}
```

Die Zeilen beziehen sich auf `alias-fp/main.go`. Der Parameter `q` zeigt auf beide Allokationen, obwohl G1 nur `A` und G2 nur `B` erhält.

**Überapproximation am Minimalbeispiel:** Dasselbe Prinzip, ohne Funktionsgrenze:

```go
a := &X{} // a: {A}
b := &X{} // b: {B}

p := a    // p: {A}
if cond {
	p = b // p: {A, B}, Reihenfolge ignoriert
}
p.v = 1   // Schreibzugriff auf {A, B}
          // a und b bleiben getrennt: {A} und {B}
```

- Die Analyse fasst alle Ziele zusammen, die `p` an irgendeiner Stelle haben kann. Die Reihenfolge `p = a` vor `p = b` geht verloren. Deshalb ist `pts(p) = {A, B}`, obwohl `p` an der Stelle `p.v = 1` nur auf A oder B zeigt, je nach `cond`.
- Der Schreibzugriff `p.v = 1` landet in der Gruppe von A und in der Gruppe von B.
- Ein einzelner Zugriff reicht nicht für eine Meldung. Eine Meldung entsteht erst, wenn in derselben Gruppe ein zweiter Zugriff liegt, der mindestens ein Schreibzugriff ist, aus einer nebenläufigen Goroutine stammt und keinen gemeinsamen Lock hält.
- Schreibt ein zweiter Zugriff über `a` in einer anderen Goroutine ohne Lock auf A, vergleicht Chronos die beiden Zugriffe in der Gruppe A und meldet ein Race. Zur Laufzeit ist aber vielleicht nur `cond == false` möglich, oder die Goroutinen laufen nie gleichzeitig auf A. Der Verdacht ist dann ein **False Positive**.

> Die Analyse verbindet alle Ziele, die `p` jemals hatte. Ein Zugriff, der in Wirklichkeit nur auf A geht, wird deshalb mit einem Zugriff auf B verglichen, falls beide in derselben Gruppe landen. So entsteht ein Race-Verdacht, den es zur Laufzeit nicht geben muss.

Die Überapproximation ist sicher, weil keine echten Ziele verloren gehen. Sie erzeugt aber zusätzliche Meldungen. Eine ausführlichere Fassung steht in [Aliasing: Wie die Andersen-Analyse einen Fehlalarm erzeugt](docs/Aliasing-Ueberapproximation.md).

**Stärken:**

- Die Analyse ist präziser als eine Steensgaard-Analyse. Jeder Zeiger bekommt eine eigene Menge `pts(...)`, statt eine Klasse mit anderen Zeigern zu teilen.
- Die Analyse ist feldsensitiv: `x.value` und `x.mu` bekommen getrennte Mengen.
- Die Dokumentation des Pakets `go/pointer` nennt die Points-to-Analyse für reine Go-Programme ohne `reflect` und `unsafe.Pointer` sound. Das ist eine Aussage über die Zeigerziele im unterstützten Modell, nicht über die Vollständigkeit des gesamten Chronos-Detektors: Chronos erfasst nur die von ihm unterstützten Zugriffe und modelliert `reflect` nicht.
- Die Analyse ist überwiegend kontextinsensitiv. Laut `shouldUseContext` in `go/pointer/gen.go` werden Intrinsics, synthetische Wrapper und Funktionen mit einem Block und höchstens 10 Instruktionen kontextsensitiv behandelt, sofern sie keine nicht eingebauten Funktionsaufrufe enthalten. Im Test `alias-ctx` liefert `id(t0)` deshalb `{line 15}` und `id(t1)` `{line 16}`, obwohl `id` nur einmal im Programm steht.
- Zeiger werden über Funktionsgrenzen hinweg verfolgt (README: "Detects races on pointers passed around the program").

**Schwächen:**

- Die Analyse ist flussinsensitiv. Die Reihenfolge der Zuweisungen wird nicht berücksichtigt, wie das Beispiel zeigt.
- Größere Funktionen werden nur einmal analysiert (laut `doc.go` der Pointer-Analyse). Werte aus verschiedenen Aufrufern fließen dann in denselben Parameter zusammen, wie `q` im Beispiel.
- Die Gruppierung läuft über die Allokationsstellen im Quellcode. Zwei Zugriffe landen gemeinsam in einer Gruppe, sobald ihre `pts` sich überschneiden.
- Es gibt keine heuristischen Alias-Nachfilter wie RELAYs "Large Points-To Reps". `FilterDuplicates` entfernt doppelte Meldungen; zusätzlich schließt `FilterStructs` Zugriffe auf unterschiedliche Strukturfelder als Konfliktpaar aus.
- Der konkrete False Negative im Test `chan-missed` entsteht dadurch, dass Chronos das Ziel von `go f()` nicht auflöst, wenn `f` als Wert aus einem Channel kommt. Das zeigt eine Grenze bei der Ermittlung des Goroutine-Ziels; daraus folgt nicht, dass alle False Negatives von Chronos grundsätzlich nichts mit Aliasing zu tun haben.

---

## RELAY

RELAY kombiniert eine globale, flussinsensitive Points-to-Analyse mit einer symbolischen Analyse pro Funktion. Die symbolische Analyse drückt lokale Werte in Begriffen der Formalparameter und Globals aus; sie verfeinert den Aufrufkontext, macht die Alias-Analyse aber nicht vollständig präzise. Die Schritte sind im Paper in Abschnitt 3.1 und 3.4 beschrieben.

**1. Vorab-Analyse:** RELAY führt eine **flussinsensitive Points-to-Analyse nach Steensgaard** aus [26]. Zuweisungen vereinigen die Klassen der beteiligten Zeiger, die Richtung der Zuweisung spielt keine Rolle. Jeder Lvalue bekommt dabei einen **Repräsentantenknoten**. Zwei Lvalues können gleich sein (`mayEqual`), wenn ihre Repräsentanten übereinstimmen.

**2. Symbolische Ausführung (Abschnitt 3.1):** Innerhalb einer Funktion werden Zeiger durch die Eingangswerte der **Formalparameter** und **Globals** ausgedrückt. Ein Zugriff wird etwa als `d->priv->lock` beschrieben, nicht als konkretes Objekt.

**3. Einsetzen beim Aufruf (Abschnitt 3.3, Figur 5 und 6):** Die Zusammenfassung einer Funktion wird beim Aufruf mit den **echten Argumenten** ersetzt (`rebind`). Ein Zugriff wird nur übernommen, wenn er von Globals oder Formalen des Aufrufers aus erreichbar ist (`isAccessible`).

**4. Thread-Escape (Abschnitt 3.1):** Speicherstellen, die andere Threads erreichen können, werden nach jeder Anwendung der symbolischen Flow-Funktion auf ⊤ ("beliebiger Wert") gesetzt. Nur nicht entkommende lokale Variablen werden genau verfolgt.

**Im Paper genannte Quellen der Unsoundheit (Abschnitt 1 und 4.2):**

- Funktionszeiger werden durch eine **dateiweise** Alias-Analyse optimistisch aufgelöst.
- Zeigerarithmetik wird in Randfällen nicht korrekt behandelt.
- Lese- und Schreibzugriffe in Assemblerblöcken werden ignoriert.
- Die nachträglichen syntaktischen Filter sind unsound und können echte Races verwerfen.

**Ungenauigkeiten, die vor allem False Positives verursachen:** Die Alias-Analyse ist fluss-, feld- und arithmetikinsensitiv. Ein "Blob"-Repräsentant fasst über 10.000 Objekte zusammen; Warnungen durch solche groben Aliasgruppen sind häufig False Positives. Diese Überapproximationen sind nicht mit den oben genannten Ursachen für übersehene Races gleichzusetzen.

**Filter (Abschnitt 4.3):** Der Filter "Large Points-To Reps" verwirft Warnungen, deren Lvalues Repräsentanten mit mehr als k = 1 Lvalues haben. Er ist bewusst unsound.

**Beispiel: Flussinsensitivität führt zu einem False Positive**

```go
type Counter struct {
	mu    sync.Mutex
	value int
}

func main() {
	x := &Counter{}     // Objekt A
	y := &Counter{}     // Objekt B

	p := x              // p zeigt auf A
	var wg sync.WaitGroup
	wg.Add(2)

	go write(p, 1, &wg) // G1 bekommt A übergeben

	p = y               // p zeigt auf B

	go write(p, 2, &wg) // G2 bekommt B übergeben
	wg.Wait()
}

func write(q *Counter, v int, wg *sync.WaitGroup) {
	defer wg.Done()
	q.value = v         // in G1 wird A.value geschrieben, in G2 B.value
}
```

Zur Laufzeit gibt es **kein echtes Race**, weil G1 auf A und G2 auf B schreibt.

1. Steensgaard vereinigt `x`, `p` und `y` in **einer** Klasse. Nach `p = y` gehören A und B zum selben Repräsentanten.
2. Die Parameter `q` in `write` erhalten `p` als Argument. Auch sie liegen in derselben Klasse.
3. Beide Zugriffe `q.value` haben damit denselben Repräsentantenknoten. `mayEqual` ist wahr.
4. Damit wäre das Paar nach dem im Paper beschriebenen Alias- und Lockset-Kriterium ein Warnkandidat, sofern beide Zugriffe als Zugriffe verschiedener Thread-Einstiegspunkte in die Analyse eingehen. Das ist keine bestätigte RELAY-Ausgabe für dieses Go-Programm: RELAY wurde hier nicht ausgeführt, und die Behandlung von Go-Goroutine-Starts lässt sich aus dem Paper nicht ableiten.

**Nicht geprüft:** RELAY ist in diesem Projekt nicht implementiert, die Schritte sind aus dem Paper abgeleitet. Wie RELAY Argumente bei Thread-Starts behandelt, wird im Paper nicht im Detail beschrieben.

---

## Gegenüberstellung

| Aspekt | Chronos | RELAY |
| --- | --- | --- |
| Alias-Verfahren | Andersen-Analyse aus `x/tools/go/pointer` (inklusionsbasiert) | Steensgaard-Analyse (unifikationsbasiert, Klassenbildung) |
| Flussinsensitivität | Ja | Ja |
| Feldsensitivität | Ja | Nein (laut Paper) |
| Ergebnis | Menge `pts(p)` pro Zeiger | Repräsentant pro Lvalue, `mayEqual` vergleicht Repräsentanten |
| Folge im Beispiel | `pts(q) = {A, B}`, Gruppe A enthält beide Zugriffe | Alle Zeiger in einer Klasse, `mayEqual` ist wahr |
| Aufrufe | Meist kontextinsensitiv, kleine Funktionen kontextsensitiv | Bottom-up über den Aufrufgraphen, Zusammenfassungen werden mit echten Argumenten eingesetzt (`rebind`) |
| Thread-Escape | Im Analysepfad kein Schritt erkennbar | Werte, die andere Threads erreichen, werden auf ⊤ gesetzt |
| Umgang mit Ungenauigkeit | Keine Alias-Heuristiken | Filter wie "Large Points-To Reps" |

**Kernaussage:** Andersen-artige Mengen (Chronos) sind genauer als Steensgaard-Klassen (RELAY). Beide sind flussinsensitiv. Bei Chronos ist der Fehlalarm durch die Vermischung von `p = x` und `p = y` gemessen. Für RELAY ergibt er sich aus dem Paper, ist aber nicht gemessen. Dort gelten ganze Klassen als gleich, was die Präzision zusätzlich senkt.

---

## Quellen

- Voung, Jhala, Lerner: *RELAY: Static Race Detection on Millions of Lines of Code*, FSE 2007 (lokal: `relay.pdf`)
- Amit Davidson: *Chronos*, Static Race Detector for Go (github.com/amit-davidson/Chronos, lokal: `chronos/`)
- Steensgaard: *Points-to analysis in almost linear time*, POPL 1996 (zitiert in RELAY, [26])
- Andersen: *Program analysis and specialization for the C programming language*, PhD-Thesis, 1994 (zitiert in der Dokumentation von `go/pointer`)
- Go-Paket `golang.org/x/tools/go/pointer`: https://pkg.go.dev/golang.org/x/tools/go/pointer (lokal: `pointerlink.txt`)
