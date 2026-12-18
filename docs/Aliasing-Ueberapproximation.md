# Aliasing: Wie die Andersen-Analyse einen Fehlalarm erzeugt

> Zur Übersicht: [Chronos am Beispiel](../README.md#chronos-am-beispiel) · [Grenzen von Chronos](../README.md#grenzen-von-chronos-false-positives-und-false-negatives)

Ein Race existiert nur, wenn beide Zugriffe dieselbe Speicherstelle treffen. Statisch ist oft unklar, auf welches Objekt ein Zeiger zeigt. Chronos löst das mit einer Points-to-Analyse (siehe [Aliasproblem](../Aliasproblem.md)). Das folgende Minimalbeispiel zeigt, wo dabei ein Fehlalarm entstehen kann.

## Beispiel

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

## Was die Analyse macht

- Die Analyse ist flussinsensitiv. Sie fasst alle Ziele zusammen, die `p` an irgendeiner Stelle haben kann. Die Reihenfolge `p = a` vor `p = b` geht verloren.
- Damit ist `pts(p) = {A, B}`, obwohl `p` an der Stelle `p.v = 1` nur auf A oder B zeigt, je nach `cond`.
- Der Schreibzugriff `p.v = 1` landet in der Gruppe von A und in der Gruppe von B.

## Wann daraus eine Meldung wird

Ein einzelner Zugriff reicht nicht für eine Meldung. Chronos prüft Paare innerhalb einer Gruppe. Eine Meldung entsteht erst, wenn in derselben Gruppe ein zweiter Zugriff liegt, der mindestens ein Schreibzugriff ist, aus einer nebenläufigen Goroutine stammt und keinen gemeinsamen Lock hält.

Angenommen, ein zweiter Zugriff schreibt in einer anderen Goroutine über `a` auf A, ohne Lock. Dann vergleicht Chronos beide Zugriffe in der Gruppe A und meldet einen Race-Kandidaten. Das ist nur dann ein **False Positive**, wenn zur Laufzeit ausgeschlossen ist, dass beide Zugriffe gleichzeitig dieselbe Speicherstelle treffen, etwa weil die nötigen Kontrollflussbedingungen unvereinbar sind.

> Die Analyse ignoriert die Reihenfolge und verbindet alle Ziele, die `p` jemals hatte. Ein Zugriff, der in Wirklichkeit nur auf A geht, wird deshalb mit einem Zugriff auf B verglichen, falls beide in derselben Gruppe landen. So entsteht ein Race-Verdacht, den es zur Laufzeit nicht geben muss.

## Einordnung

- Das ist eine Überapproximation: Die Analyse soll keine möglichen Zeigerziele auslassen und kann zusätzliche Ziele einbeziehen. Das verhindert aber nicht alle False Negatives des gesamten Werkzeugs; Chronos kann zum Beispiel ein Goroutine-Ziel übersehen, wie `chan-missed` zeigt.
- Die gleiche Ursache steckt im Beispiel [alias-fp](../src/github.com/seminar/alias-fp/main.go) mit einer Funktion `write`, die von zwei Goroutinen mit unterschiedlichen Zeigern aufgerufen wird. Dort ist der Effekt im Ergebnis der Points-to-Analyse messbar.
- RELAY verwendet eine noch gröbere Analyse nach Steensgaard, bei der ganze Klassen zusammenfallen. Der Vergleich steht im Abschnitt [Bezug zwischen Chronos und RELAY](../README.md#bezug-zwischen-chronos-und-relay).
