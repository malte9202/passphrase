# Passphrase-Generator

Eine Web-App in Go, die sichere, gut merkbare Passphrasen aus zufälligen Wörtern erzeugt.
Mit aktiviertem JavaScript entstehen die Passphrasen **ausschließlich im Browser** (Web Crypto API). Der Server liefert dann nur die Seite und die Wortlisten aus.
Die App kommt ohne externe Abhängigkeiten aus und nutzt nur die Go-Standardbibliothek. Wortlisten, Templates, CSS und JS werden ins Binary eingebettet.

## Funktionen

- Wortlisten: **Deutsch** ([dys2p](https://github.com/dys2p/wordlists-de), 7776 kuratierte Wörter ohne Umlaute) und **Englisch** (EFF Large Wordlist, 7776 Wörter), jeweils ≈ 12,9 Bit pro Wort
- 3–12 Wörter
- Trennzeichen: `-` `.` `_`, Leerzeichen, keins, zufällige Ziffer, zufälliges Sonderzeichen oder ein eigenes (max. 3 Zeichen)
- Schreibweise: klein, Großer Anfangsbuchstabe, GROSS, zufällig gemischt
- optional eine Ziffer und/oder ein Sonderzeichen anhängen
- **Mindestlänge** in Zeichen, siehe unten
- **ähnlich aussehende Zeichen vermeiden** (`0 O 1 l I | !`), siehe unten
- 1–20 Passphrasen auf einmal
- Anzeige der Entropie in Bit, einer Einstufung und der **durchschnittlichen Zeit zum Erraten** bei 10¹² Versuchen pro Sekunde
- Oberfläche auf **Deutsch und Englisch**, automatisch über `Accept-Language` oder per Umschalter (`?ui=de|en`)
- Kopieren-Button, Live-Aktualisierung, die Einstellungen stehen in der URL und lassen sich als Lesezeichen speichern
- JSON-API für Skripte

## Wo werden die Passphrasen erzeugt?

| Situation | Ort | Hinweis in der Oberfläche |
|-----------|-----|---------------------------|
| JavaScript aktiv | im Browser (`crypto.getRandomValues`) | „Lokal in deinem Browser erzeugt“ |
| JavaScript deaktiviert | auf dem Server, erst nach Klick auf „Neu generieren“ | Warnhinweis |
| `/api/generate` | auf dem Server | – |

Ein einfacher Aufruf der Seite erzeugt auf dem Server **keine** Passphrasen. Der Server generiert nur bei einem ausdrücklichen Formular-Submit (`gen=1`), und den gibt es nur ohne JavaScript.

Die Logik existiert deshalb zweimal: in Go (`internal/generator`) und in JavaScript (`web/static/passgen.js`). `TestJSParity` führt die JS-Variante mit Node.js aus und vergleicht Validierung, Wortfilter, Entropie, Mindestlänge und Zeitformatierung mit Go. Ist Node.js nicht installiert, wird der Test übersprungen.

## Starten

```sh
go run .                    # http://localhost:8080
go run . -addr :3000        # anderer Port (oder Umgebungsvariable ADDR)
```

### Optionen

| Flag | Umgebungsvariable | Bedeutung |
|------|-------------------|-----------|
| `-addr` | `ADDR` | Adresse, Standard `:8080` |
| `-tls-cert`, `-tls-key` | `TLS_CERT`, `TLS_KEY` | HTTPS direkt in Go (TLS ≥ 1.2, HTTP/2, HSTS) |
| `-hsts` | `HSTS` | HSTS-Header senden, auch wenn TLS am Reverse-Proxy endet |
| `-trust-proxy` | `TRUST_PROXY` | Client-IP aus dem letzten `X-Forwarded-For`-Eintrag lesen (nur hinter einem Proxy!) |
| `-rate`, `-burst` | – | Rate-Limit für serverseitige Erzeugung pro IP, Standard 1/s mit Burst 20; `-rate 0` schaltet es ab |

## HTTPS (Pflicht im Produktivbetrieb)

Passphrasen dürfen nicht unverschlüsselt übertragen werden. Außerdem funktioniert der Kopieren-Button nur über HTTPS oder auf `localhost`.

**Variante A: Reverse-Proxy (empfohlen)**, z. B. [Caddy](https://caddyserver.com) mit automatischem Let's-Encrypt-Zertifikat:

```
# Caddyfile
passphrase.example.org {
    reverse_proxy 127.0.0.1:8080
}
```

```sh
./passphrase -addr 127.0.0.1:8080 -hsts -trust-proxy
```

**Variante B: TLS direkt in Go:**

```sh
./passphrase -addr :443 -tls-cert /pfad/fullchain.pem -tls-key /pfad/privkey.pem
```

Mit Docker:

```sh
docker build -t passphrase .
docker run --rm -p 127.0.0.1:8080:8080 -e HSTS=true -e TRUST_PROXY=true passphrase
```

## API

`GET /api/generate` (rate-limitiert)

| Parameter | Werte | Standard |
|-----------|-------|----------|
| `lang`    | `de`, `en` | `de` |
| `words`   | 3–12 | 6 |
| `sep`     | `dash`, `dot`, `underscore`, `space`, `none`, `digit`, `symbol`, `custom` | `dash` |
| `custom`  | eigenes Trennzeichen (bei `sep=custom`, max. 3 Zeichen) | – |
| `case`    | `lower`, `title`, `upper`, `random` | `lower` |
| `digit`   | `on`/`true`: Ziffer anhängen | aus |
| `symbol`  | `on`/`true`: Sonderzeichen anhängen | aus |
| `noamb`   | `on`/`true`: ähnlich aussehende Zeichen vermeiden | aus |
| `minlen`  | Mindestlänge in Zeichen, 0–128 (0 = keine) | 0 |
| `count`   | 1–20 | 5 |
| `ui`      | Sprache der Fehlermeldungen, `de`/`en` (sonst `Accept-Language`) | – |

```sh
$ curl 'localhost:8080/api/generate?lang=en&words=6&sep=dot&count=2'
{"passphrases":["...","..."],"entropy_bits":77.5,"strength":"strong","crack_time_seconds":1.1e+11,"wordlist":"English (EFF)","wordlist_size":7776}
```

`strength` ist einer der Werte `weak` (< 50 Bit), `medium` (< 65), `strong` (< 80) oder `very_strong`.
Fehler liefern HTTP 400 mit `{"error": "...", "codes": ["words_range"]}`, ein überschrittenes Rate-Limit HTTP 429 mit `Retry-After`.

Weitere Endpunkte: `GET /wordlists/{de,en}.json` (Wortlisten für den Browser, cachebar) und `GET /healthz`.

## Mindestlänge

Manche Systeme verlangen eine Mindestanzahl Zeichen. Passphrasen, die zu kurz sind, werden verworfen und neu gezogen (Rejection Sampling). Die übrigen Passphrasen bleiben dadurch gleichverteilt, die Entropie sinkt aber um genau `log2(p)`. Dabei ist `p` der Anteil ausreichend langer Passphrasen. Die App berechnet `p` exakt aus der Verteilung der Wortlängen und zeigt die verringerte Entropie an. Ist `p` kleiner als 0,1 %, wird die Einstellung mit einem Hinweis abgelehnt: Dann besser mehr Wörter wählen.

## Ähnlich aussehende Zeichen vermeiden

Mit dieser Option (`noamb=on`) bleiben Passphrasen auch beim Abtippen eindeutig, ohne dass unnötig Entropie verloren geht:

- Zufällige Ziffern kommen nur aus `2–9`, also ohne `0` und `1`.
- Zufällige Sonderzeichen enthalten kein `!`.
- Da `0` und `1` fehlen, sind `O`/`o` und `l` nicht mehr verwechselbar. Übrig bleibt nur **großes `I` gegen kleines `l`**:
  - Bei `GROSS` kommt kein `l` vor, bei `klein` kein `I`. Hier wird kein Wort entfernt.
  - Bei *Großer Anfangsbuchstabe* und *zufällig* fallen Wörter weg, die mit `i` beginnen (Deutsch: 7776 → 7635, Englisch: 7776 → 7661 Wörter).
- Ein eigenes Trennzeichen mit einem der Zeichen `0O1lI|!` wird abgelehnt.

## Sicherheit

- Zufall im Browser über `crypto.getRandomValues`, auf dem Server über `crypto/rand`, jeweils gleichverteilt (Rejection Sampling, kein Modulo-Bias)
- Bei der Entropie zählt nur echter Zufall. Feste Umformungen wie GROSSSCHREIBUNG bringen 0 Bit.
- Strenge Content-Security-Policy (kein Inline-JS/CSS), `X-Frame-Options: DENY`, `nosniff`, `no-referrer`, COOP, optional HSTS
- Seiten und API-Antworten mit `Cache-Control: no-store`; Passphrasen werden nie geloggt
- Rate-Limiting pro IP für serverseitige Erzeugung (in-memory Token Bucket)
- HTTP-Timeouts und Header-Größenlimit gegen Slowloris-artige Verbindungen
- Wortlisten werden beim Start geprüft (nur `a–z` und `-`, Duplikate entfernt, Mindestgröße)

## Projektstruktur

```
main.go                     Start, Flags, TLS, Graceful Shutdown
internal/generator/         Generierungslogik, Entropie, Mindestlänge (Go)
internal/i18n/              Übersetzungen de/en, Zeitformatierung
internal/ratelimit/         Token-Bucket-Rate-Limiter
internal/server/            HTTP-Handler, Sicherheits-Header, Tests inkl. JS-Parität
wordlists/                  eingebettete Wortlisten + Lizenzen
web/templates/              HTML-Template
web/static/passgen.js       Generierungslogik im Browser (Spiegel von internal/generator)
web/static/app.js           Oberfläche
```

## Tests

```sh
go test ./...     # mit Node.js wird auch die JS-Implementierung geprüft
```

## CI und Releases

- Jeder Push auf `main` und jeder Pull Request durchläuft `gofmt`, `go vet` und `go test -race` (GitHub Actions, `.github/workflows/ci.yml`).
- Ein Versions-Tag erzeugt ein Docker-Image in der GitHub Container Registry:

  ```sh
  git tag v1.0.0 && git push origin v1.0.0
  # → ghcr.io/malte9202/passphrase:1.0.0, :1.0 und :latest
  ```

## Lizenz

Der Code steht unter der [MIT-Lizenz](LICENSE). Für die eingebetteten Wortlisten gelten ihre eigenen Lizenzen (siehe unten).

## Wortlisten und Lizenzen

- `wordlists/de.txt`: `de-7776-v1.txt` aus [dys2p/wordlists-de](https://github.com/dys2p/wordlists-de), wahlweise Unlicense, CC0 oder BSD-3 (siehe `wordlists/licenses/`)
- `wordlists/en.txt`: [EFF Large Wordlist](https://www.eff.org/dice) von Joseph Bonneau / EFF, Lizenz CC BY 3.0 US

Weitere Listen: Datei `wordlists/<id>.txt` (ein Wort pro Zeile, nur `a–z` und `-`) anlegen und in `wordlists.All()` eintragen.
