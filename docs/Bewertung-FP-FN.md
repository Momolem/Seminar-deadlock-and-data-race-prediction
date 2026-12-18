# Bewertung: False Positives, False Negatives und Einordnung

> Zur Übersicht: [Grenzen von Chronos](../README.md#grenzen-von-chronos-false-positives-und-false-negatives) · [Fazit](../README.md#fazit)

Dieser Artikel wertet die Ergebnisse aus den Stresstests und dem RELAY-Paper aus. Er ordnet die Befunde nach False Positives und False Negatives ein und beschreibt, warum Channels für Chronos schwierig sind.

## Zusammenfassung

Die Experimente zeigen, warum statische Race-Analysen nützlich sind und warum ihre Warnungen interpretiert werden müssen. Chronos erkannte im Mutex-Test das ungeschützte Zugriffsmuster. Wegen der fehlenden Modellierung von Channels und WaitGroups kam es bei korrekt geordneten Zugriffen zu falsch-positiven Befunden. Ein weiterer Test zeigte einen falsch-negativen Befund, wenn das Ziel einer Goroutine ein Funktionswert aus einem Channel ist.

RELAY adressiert eine andere Herausforderung: die Skalierung lockbasierter interprozeduraler Analysen durch unabhängige Funktionszusammenfassungen, die über einen großen Aufrufgraphen komponiert werden. Die Linux-Ergebnisse belegen die Skalierbarkeit, aber weder vollständige Soundness noch eine Freiheit von falsch-positiven Befunden.

## Befunde zu Chronos

Die Testprogramme und die Ausgaben stehen in [Stresstests: Grenzen von Chronos](Chronos-Stresstests.md) und im Bericht [chronos-report.md](../chronos-report.md).

- **Mutex-Race:** Chronos meldete das Race zwischen einem geschützten Inkrement und einem ungeschützten Reset. Im zusätzlichen Test `helper-race` verfolgte es Zugriffe auch über Hilfs- und Methodenaufrufe.
- **Channel-Race:** In `chan-race` ordnet der Empfang `x = 1` vor dem Lesen, der spätere Schreibzugriff `x = 2` jedoch nicht. Chronos meldete beide Schreibzugriffe gegen das Lesen. Das echte Race wurde gefunden, zusätzlich aber der durch den Channel geordnete Zugriff, da Channel-Synchronisation nicht modelliert wird.
- **Kontrolle zur WaitGroup:** Das Programm `waitgroup-sync` ist absichtlich race-frei, da `Done` und `Wait` den Schreibzugriff vor dem Lesen ordnen. Chronos meldete dennoch einen möglichen Race. Das passt zur dokumentierten Einschränkung für WaitGroups. Es handelt sich um eine Kontrolle für falsch-positive Befunde und nicht um ein drittes Programm mit echtem Race.
- **Falsch-negative Kontrolle:** In `chan-missed` tritt ein echtes Race zwischen einem Schreibzugriff in `go f()` und einem Schreibzugriff in der Hauptgoroutine auf. Chronos meldet kein Race, weil das Funktionsziel als Wert aus einem Channel empfangen wird und diese Form des `go`-Statements nicht verfolgt wird. Das Closure-Literal in `chan-control` wird dagegen gemeldet. Die Einschränkung betrifft damit konkret die Ermittlung des Ziels.

Diese Tests sind klein und gezielt. Sie sind keine Messung der Gesamtgenauigkeit von Chronos. Sie stützen die Aussage der Projektdokumentation, dass die Unterstützung für Synchronisation und Aufrufziele nur teilweise ist. Die README des Projekts gibt an, 244 von 403 (60,5 %) der Race-Testfälle des Go-Projekts zu erkennen. Die Lücken werden dort auf die partielle Unterstützung von Sprachkonstrukten sowie auf Fälle zurückgeführt, die Kontext- oder Pfadsensitivität erfordern.

## Warum Channels für Chronos schwierig sind

Eine Channel-Operation syntaktisch zu erkennen, reicht nicht aus, um sie als Synchronisation zu behandeln. Ein Analysewerkzeug muss Sendungen und Empfänge einander zuordnen, gepufferte und ungepufferte Kanäle unterscheiden, Kontrollflusspfade berücksichtigen und daraus ableiten, welche Zugriffe geordnet sind. Ignoriert es diese Happens-before-Beziehungen, meldet es auch geordnete Zugriffe, wie in den Channel- und WaitGroup-Kontrollen. Kann es das Ziel einer Goroutine nicht auflösen, kann es Zugriffe ganz auslassen, wie in `chan-missed`.

Das dokumentierte Synchronisationsmodell von Chronos ist bewusst eng gefasst. Es unterstützt Mutexe und den Start von Goroutinen, aber nicht Channels oder WaitGroups und weitere Synchronisationsprimitive von Go. Das ist eine Grenze der Implementierung und kein Beleg dafür, dass Channels grundsätzlich nicht mit statischer Analyse vereinbar sind. Um sie zu unterstützen, muss deren Synchronisationssemantik modelliert und über den Kontrollfluss und die Aufrufstruktur des Programms komponiert werden.

## Was RELAY zur Skalierbarkeit beiträgt

Das zentrale Skalierungsmerkmal von RELAY sind modulare, bottom-up berechnete Funktionszusammenfassungen. Relative Locksets erfassen die Lock-Änderungen seit dem Funktionseintritt, Zusammenfassungen der geschützten Zugriffe ordnen Zugriffe diesen relativen Locksets zu. An Aufrufstellen werden die tatsächlichen Argumente für die Formalparameter eingesetzt, und die Wirkung des Aufgerufenen wird in den Aufrufer übernommen. So lassen sich Locks und Speicher behandeln, die über Parameter erreicht werden, ohne jede Funktion in jedem Aufrufkontext erneut zu analysieren. Funktionen, deren Aufgerufene bereits vorliegen, lassen sich unabhängig voneinander verarbeiten, was Parallelisierung ermöglicht.

Dadurch konnte RELAY Linux 2.6.15 (etwa 4,5 Millionen Zeilen C-Code) in etwa fünf Stunden auf einem Cluster mit 32 Knoten analysieren, gegenüber etwa 72 Stunden auf einem Rechner. Der Erfolg liegt in der Zerlegung einer großen lockbasierten Analyse in wiederverwendbare Einheiten, nicht in universeller Präzision. Das Paper nennt unsichere Behandlung von Funktionszeigern, begrenzte Abdeckung der Thread-Einstiege, tausende anfängliche Warnungen und aggressive unsichere Filter. Nach der Filterung waren 25 von 31 manuell klassifizierten Warnungen echte Races. Insgesamt identifizierten die Autoren 53 Races unter 149 manuell geprüften Warnungen.

RELAY ist deshalb als skalierbarer Rahmen für seinen Einsatzbereich zu sehen und nicht als fertige Lösung für die Channel-Einschränkung von Chronos. Funktionszusammenfassungen helfen bei der Skalierung, müssen aber die relevante Synchronisationssemantik enthalten. Ein Analyzer für Go bräuchte passende Zusammenfassungen für Channels und WaitGroups sowie eine Auflösung der Ziele von Goroutinen, zusätzlich zur Alias- und Kontrollflussanalyse.

## False Positives und False Negatives

- **False Positives** sind korrekter Code, der als möglicherweise racy gemeldet wird. Sie kosten Entwicklungszeit und können das Vertrauen in das Werkzeug beschädigen. Die Channel- und WaitGroup-Beispiele von Chronos zeigen das, wenn Synchronisation nicht im Modell enthalten ist. Die konservative Aliasbehandlung und die begrenzte Pfad- und Kontextinformation von RELAY erzeugten ebenfalls viele Warnungen. Die Filter reduzierten diese Menge, konnten aber auch echte Races entfernen.
- **False Negatives** sind echte Races, die die Analyse übersieht. Sie sind besonders riskant, weil Nutzer Stille als Beleg für Sicherheit deuten können. Nicht auflösbare Goroutine-Ziele, fehlerhafte Locksets oder unsichere Approximationen und Filter, die Warnungen verwerfen, können dazu führen. Fehlende Synchronisationsmodelle verursachen dagegen typischerweise False Positives; ein fehlerhaftes Modell, das eine Ordnung annimmt, kann aber auch Races verbergen.

Es gibt keine allgemein beste Abwägung. Eine konservative Überapproximation wird häufig bevorzugt, wenn das Ziel ist, keine Fehler zu übersehen. Dabei muss die Menge der Warnungen aber handhabbar bleiben. In der Praxis sollten Analysebereich und Annahmen offengelegt und Befunde gegen die tatsächliche Synchronisationssemantik der Sprache geprüft werden. Für diese Evaluation ist die wichtigste Erkenntnis: Ein Ergebnis "keine Races gefunden" von Chronos ist kein Beweis für Race-Freiheit, besonders bei Code, der auf Channels oder WaitGroups beruht.

## Gesamtbewertung

Chronos ist bei den Mutex-Mustern wirksam, die es modelliert. Die Experimente zeigen jedoch konkrete Grenzen bei der Modellierung von Synchronisation und bei der Auflösung von Goroutine-Zielen. RELAY zeigt, wie relative Locksets und Zusammenfassungen eine große interprozedurale Analyse handhabbar und parallelisierbar machen. Die eigene Evaluation des Paper verdeutlicht zugleich die Kosten konservativer Approximationen und unsicherer Nachfilter. Zusammen verdeutlichen die beiden Werkzeuge zwei Anforderungen an praktische statische Race-Erkennung: eine modulare Architektur, die skaliert, und ein hinreichend genaues Modell der Nebenläufigkeit und des Speicherverhaltens der Sprache.
