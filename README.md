# Passphrase-Generator

Eine kleine Web-App in Go, die sichere, gut merkbare Passphrasen aus zufälligen Wörtern erzeugt.
Sie kommt ohne externe Abhängigkeiten aus (nur die Go-Standardbibliothek). Wortlisten, Templates und CSS/JS werden ins Binary eingebettet.

## Funktionen

- Wortlisten: **Deutsch** (8192 Wörter, 13 Bit/Wort) und **Englisch** (EFF Large Wordlist, 7776 Wörter, ≈12,9 Bit/Wort)
- 3–12 Wörter
- Trennzeichen: `-` `.` `_`, Leerzeichen, keins, zufällige Ziffer, zufälliges Sonderzeichen oder ein eigenes (max. 3 Zeichen)
- Schreibweise: klein, Großer Anfangsbuchstabe, GROSS, zufällig gemischt
- optional eine Ziffer und/oder ein Sonderzeichen anhängen
- 1–20 Passphrasen auf einmal
- Anzeige der Entropie in Bit mit grober Einstufung
- Kopieren-Button und Live-Aktualisierung (funktioniert auch ohne JavaScript)
- JSON-API

## Starten

```sh
go run .                    # http://localhost:8080
go run . -addr :3000        # anderer Port (oder Umgebungsvariable ADDR)
```

Mit Docker:

```sh
docker build -t passphrase .
docker run --rm -p 8080:8080 passphrase
```

## API

`GET /api/generate`

| Parameter | Werte | Standard |
|-----------|-------|----------|
| `lang`    | `de`, `en` | `de` |
| `words`   | 3–12 | 5 |
| `sep`     | `dash`, `dot`, `underscore`, `space`, `none`, `digit`, `symbol`, `custom` | `dash` |
| `custom`  | eigenes Trennzeichen (bei `sep=custom`, max. 3 Zeichen) | – |
| `case`    | `lower`, `title`, `upper`, `random` | `lower` |
| `digit`   | `on`/`true`: Ziffer anhängen | aus |
| `symbol`  | `on`/`true`: Sonderzeichen anhängen | aus |
| `count`   | 1–20 | 5 |

```sh
$ curl 'localhost:8080/api/generate?lang=en&words=6&sep=dot&count=2'
{"passphrases":["...","..."],"entropy_bits":77.5,"strength":"stark","wordlist":"English (EFF)","wordlist_size":7776}
```

Ungültige Parameter führen zu HTTP 400 mit `{"error": "..."}`.

## Sicherheit

- Zufall ausschließlich über `crypto/rand` (gleichverteilt via `rand.Int`, ohne Modulo-Bias)
- Bei der Entropie zählt nur echter Zufall. Feste Umformungen wie GROSSSCHREIBUNG bringen 0 Bit.
- Antworten werden mit `Cache-Control: no-store` ausgeliefert; Passphrasen werden nicht geloggt
- Strenge Content-Security-Policy (kein Inline-JS/CSS), `X-Frame-Options: DENY`, `nosniff`, `no-referrer`
- HTTP-Timeouts gegen Slowloris-artige Verbindungen
- Im Produktivbetrieb hinter HTTPS betreiben (z. B. Reverse-Proxy)

## Projektstruktur

```
main.go                  Server-Start, Flags, Graceful Shutdown
internal/generator/      Generierungslogik, Entropie, Tests
internal/server/         HTTP-Handler, Sicherheits-Header, Tests
wordlists/               eingebettete Wortlisten
web/                     Templates, CSS, JavaScript (eingebettet)
```

## Tests

```sh
go test ./...
```

## Wortlisten

- `wordlists/en.txt`: [EFF Large Wordlist](https://www.eff.org/dice) von Joseph Bonneau / EFF, Lizenz CC BY 3.0 US
- `wordlists/de.txt`: deutsche 8k-Wortliste aus dem Python-Paket [diceware](https://github.com/ulif/diceware) (`wordlist_de_8k.txt`). **Lizenz bitte vor einer Veröffentlichung prüfen**, das Paket nennt für diese Liste keine eigene Lizenz.

Weitere Listen: Datei `wordlists/<id>.txt` (ein Wort pro Zeile) anlegen und in `wordlists.All()` eintragen.
