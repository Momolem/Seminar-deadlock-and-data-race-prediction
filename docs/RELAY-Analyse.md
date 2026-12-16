# RELAY: Zusammenfassungen für skalierbare Race-Erkennung

> Zur Übersicht: [RELAY am selben Beispiel](../README.md#relay-am-selben-beispiel) · [Bezug zwischen Chronos und RELAY](../README.md#bezug-zwischen-chronos-und-relay)

Dieser Artikel fasst das RELAY-Paper (Voung, Jhala, Lerner, FSE 2007) zusammen. Der Schwerpunkt liegt auf dem Aufbau der Funktionszusammenfassungen, mit denen Lock- und Zugriffsinformationen im Aufrufgraphen nach oben gereicht werden. Die formale Notation des Papers wird bewusst ausgelassen.

> **Zusammenfassung:** RELAY macht Race-Erkennung für große C-Programme praktikabel, indem es für jede Funktion Zugriffe und Lock-Wirkungen relativ zu ihren Eingaben zusammenfasst. An jeder Aufrufstelle werden diese Zusammenfassungen an die tatsächlichen Argumente gebunden und komponiert. Dadurch lassen sich Funktionen modular analysieren, statt sie in jedem Aufrufkontext neu zu untersuchen. Der Ansatz skaliert auf Linux 2.6.15 (etwa 4,5 Millionen Zeilen Code). Unvollständige Abdeckung der Thread-Einstiege und ungenaue Analyse begrenzen die Ergebnisse jedoch: Warnungen können falsch-positiv sein, echte Races können übersehen werden.

```mermaid
flowchart LR
    A["Funktionsrümpfe<br/>Formale Parameter + Globals"] --> B["Zusammenfassungen erstellen<br/>Geschützte Zugriffe + relative Lock-Wirkung"]
    B --> C["An jeder Aufrufstelle<br/>Formale an Argumente binden"]
    C --> D["Zusammenfassungen komponieren<br/>über den Aufrufgraphen"]
    D --> E["Zugriffe aus Thread-Einstiegen vergleichen"]
    E --> F{"Kann ein Alias bestehen, schreibt einer,<br/>kein gemeinsamer sicher gehaltener Lock?"}
    F -- Ja --> G["Kandidat für Race-Warnung"]
    F -- Nein --> H["Keine Warnung"]
```

## Das Skalierungsproblem

Ein Race-Detektor muss wissen, welche Speicherstellen ein Zugriff erreichen kann und welche Locks ihn schützen. Im großen C-Systemcode ist keines von beidem aus der Zeile selbst ersichtlich:

- Ein gemeinsames Objekt oder ein Lock kann über einen Funktionsparameter eintreffen. Die Analyse muss Zugriffe deshalb über Aufrufer hinweg verbinden.
- Ein Lock kann in einer Funktion erworben, in einer zweiten zum Schutz eines Zugriffs genutzt und in einer dritten freigegeben werden. Die Lebensdauer eines Locks ist also nicht zwingend auf eine Funktion beschränkt.
- Eine vollständige, kontextsensitive Analyse des ganzen Programms ist bei Millionen Zeilen Code zu aufwendig.

Der zentrale Beitrag von RELAY besteht darin, die Wirkung jeder Funktion über alle Aufrufkontexte wiederverwendbar zu machen. Die Funktion wird nicht bei jedem Aufrufer erneut analysiert.

## Relative Locksets: Veränderungen statt Gesamtkontext

Für jeden Programmpunkt erfasst RELAY ein **relatives Lockset** `(L+, L−)`:

- `L+` enthält die Locks, die seit dem Eintritt in die Funktion sicher erworben wurden (Must-Menge).
- `L−` enthält die Locks, die seit dem Eintritt möglicherweise freigegeben wurden (May-Menge).

Die Angaben beziehen sich auf den Zustand beim Funktionseintritt und nicht auf den Lock-Zustand des gesamten Programms. Eine Funktion lässt sich daher zusammenfassen, ohne den Lockset des Aufrufers zu kennen. Eine Zusammenfassung kann etwa besagen, dass eine Funktion `x.lock` freigeben kann, wobei `x` ein formaler Parameter ist. Am Aufrufort wird der tatsächliche Argumentwert für `x` eingesetzt und die Wirkung mit dem aktuellen relativen Lockset des Aufrufers verrechnet.

Beide Mengen bewahren nützliche Gewissheit an Verzweigungen. Am Zusammenfluss müssen Locks, die sicher erworben wurden, auf allen eingehenden Pfaden gelten. Ein Lock gilt als möglicherweise freigegeben, sobald ein Pfad ihn freigibt. Diese konservative Behandlung verhindert, dass ein Schutz angenommen wird, der auf manchen Pfaden fehlt.

## Was RELAY zusammenfasst

RELAY berechnet für jede Funktion zwei Zusammenfassungen:

1. **Zusammenfassung des relativen Locksets:** Die Netto-Lock-Wirkung der Funktion beim Verlassen. Sie hält fest, welche Locks sicher erworben und welche möglicherweise freigegeben wurden.
2. **Zusammenfassung der geschützten Zugriffe:** Die Speicherzugriffe, die in der Funktion auftreten können. Jeder Zugriff wird mit seiner symbolischen Position, seinem relativen Lockset und seiner Zugriffsart (Lesen oder Schreiben) gespeichert.

Positionen und Locks werden über die formalen Parameter und Globals der Funktion ausgedrückt. Genau dadurch ist eine Zusammenfassung übertragbar: Dieselbe Zusammenfassung lässt sich an unterschiedlichen Aufrufstellen mit unterschiedlichen Argumenten binden.

## Aufbau und Komposition der Zusammenfassungen

Die Analyse nutzt zunächst eine Points-to-Analyse, um Aliase zu approximieren. Anschließend verfolgt sie Werte symbolisch über die eingehenden Formalparameter und Globals. So kann ein lokaler Zeiger als `d->priv` ausgedrückt werden und ein darüber erreichter Lock als `d->priv->lock`.

Funktionen werden bottom-up über den Aufrufgraphen verarbeitet. Die Zusammenfassungen der Aufgerufenen liegen also vor, wenn eine Funktion analysiert wird. Innerhalb einer Funktion geht RELAY in drei Schritten vor:

1. Über den Kontrollflussgraphen wird eine Datenflussanalyse berechnet, die relative Locksets an den Programmpunkten bestimmt. Bei einem Aufruf wird die Lock-Wirkung des Aufgerufenen angewendet, nachdem dessen Formalparameter an die tatsächlichen Argumente gebunden wurden.
2. An diesen Programmpunkten werden die geschützten Zugriffe gesammelt. Bei einem Aufruf werden die Zugriffe des Aufgerufenen übernommen. Sowohl die Speicherstellen als auch deren Locksets werden dabei in den symbolischen Kontext des Aufrufers übertragen.
3. Behalten werden nur Zugriffe, die über Globals oder Formalparameter erreichbar sind. Rein lokale, nicht erreichbare Objekte müssen zwischen Threads nicht verglichen werden.

Zyklen im Aufrufgraphen behandelt RELAY, indem stark zusammenhängende Komponenten gemeinsam analysiert werden. Unabhängige Funktionen oder Komponenten, deren Aufgerufene bereits zusammengefasst sind, können getrennt verarbeitet werden. Die Berechnung der Zusammenfassungen lässt sich daher parallelisieren.

Am Ende vergleicht RELAY die geschützten Zugriffe aus den Thread-Einstiegen. Eine Warnung entsteht, wenn zwei Speicherstellen aliasen können, mindestens ein Zugriff ein Schreibzugriff ist und die Zugriffe keinen gemeinsamen sicher gehaltenen Lock besitzen. Diese Bedingung ist konservativ: Mögliches Aliasing und unvollständige Synchronisationsinformationen können Warnungen erzeugen, die keine echten Races sind.

## Skalierung und Grenzen der Ergebnisse

Das Paper evaluiert RELAY auf Linux 2.6.15, etwa 4,5 Millionen Zeilen C-Code in 46.872 Funktionen. Die modulare Berechnung der Zusammenfassungen dauerte etwa 72 Stunden auf einem Rechner und etwa 5 Stunden auf einem Cluster mit 32 Knoten. Durch die Zusammenfassungen lässt sich die Arbeit zerlegen und wiederverwenden, statt eine monolithische Analyse des ganzen Programms durchzuführen.

Skalierbarkeit bedeutet jedoch keine vollständige Abdeckung oder Präzision:

- Die Race-Warnungen betreffen explizit erzeugte Kernel-Threads und nicht Benutzer-Threads, die über Systemaufrufe eintreten. Wegen der unsicheren Behandlung von Funktionszeigern wurden nur 5.291 der 46.872 Funktionen von expliziten Thread-Erzeugungsstellen aus erreicht.
- Die Analyse erzeugte zunächst 5.022 Warnungen. Die Autoren klassifizierten Stichproben manuell und wendeten anschließend aggressive syntaktische Filter an, die echte Races verwerfen konnten. Dadurch sank die Menge auf 161 Warnungen, von denen 25 in einer Stichprobe von 31 echte Races waren. Insgesamt prüften die Autoren 149 Warnungen manuell und identifizierten 53 Races.
- Als Hauptquellen für falsch-positive Befunde nennt das Paper konservatives Aliasing und eine Analyse, der es an Sensitivität für Pfade, Nebenläufigkeit oder Heap-Form fehlt. Die heuristischen Filter verbessern die Warnmenge, sind aber ausdrücklich unsound.

RELAY zeigt also eine skalierbare Architektur für eine bestimmte Umgebung: lockbasierter Systemcode. Die Ergebnisse beweisen weder, dass alle Races gefunden werden, noch, dass alle Warnungen echt sind.

## Bezug zu Chronos

Übertragbar ist vor allem die Struktur der Zusammenfassungen: Zugriffe und Synchronisationswirkungen werden in Abhängigkeit von den Eingaben einer Funktion erfasst und beim Aufrufer komponiert. Die beiden Werkzeuge sollten dennoch nicht als gleichwertige Umsetzungen betrachtet werden. RELAY zielt auf altem C-Code und auf Lock-Operationen, während Chronos Go analysiert. Chronos dokumentiert Unterstützung für Mutexe und den Start von Goroutinen, nicht aber für Channels, WaitGroups, `sync.Once`, Condition Variables oder Atomics. Die Modularität von RELAY hilft, die Größe eines Programms zu beherrschen, modelliert aber nicht automatisch die Happens-before-Beziehungen von Go-Channels. Dafür braucht es ein geeignetes Synchronisationsmodell zusätzlich zu skalierbaren Zusammenfassungen.

Die Gegenüberstellung der Konzepte steht im Abschnitt [Bezug zwischen Chronos und RELAY](../README.md#bezug-zwischen-chronos-und-relay). Die Unterschiede in der Alias-Analyse werden in [Aliasproblem](../Aliasproblem.md) behandelt.
