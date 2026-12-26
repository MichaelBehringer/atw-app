# atw-app

Atemschutzpflegestelle der FFW Wemding. Go-Backend, React-Frontend als
installierbare PWA, ausgeliefert über Docker.

## Inbetriebnahme auf der VM

### 1. Zugangsdaten anlegen

```bash
cp .env.example .env
nano .env
```

Die `.env` ist gitignored und enthält den Datenbank-Zugang und den
Signaturschlüssel der Anmeldung. Fehlt sie, bricht `docker compose up` mit
einer Meldung ab — es wird nichts stillschweigend mit Standardwerten gestartet.

Für den Signaturschlüssel einen eigenen Wert erzeugen:

```bash
openssl rand -base64 48
```

### 2. MySQL für den Zugriff aus dem Container öffnen

Die Datenbank läuft auf der VM selbst. Der Container erreicht sie über
`host.docker.internal` — dafür steht `extra_hosts: host.docker.internal:host-gateway`
in der `docker-compose.yml`.

Wichtig dabei: aus Sicht von MySQL kommt die Verbindung **nicht** von
`localhost`, sondern von der Adresse der Docker-Bridge (üblicherweise
`172.17.0.1`). Zwei Dinge müssen deshalb stimmen.

Drei Dinge müssen stimmen. Die Fehlermeldung im Log sagt, welches davon fehlt:

| Meldung | Ursache |
|---|---|
| `connection refused` | MySQL lauscht nicht auf dieser Adresse |
| `i/o timeout` | Pakete werden verworfen — Firewall |
| `Access denied` | Benutzer nicht von dieser Adresse zugelassen |

**1. MySQL muss auf der Bridge lauschen.** Standard auf Debian/Ubuntu ist nur
`127.0.0.1`. In `/etc/mysql/mysql.conf.d/mysqld.cnf` (bei MariaDB
`/etc/mysql/mariadb.conf.d/50-server.cnf`):

```ini
bind-address = 127.0.0.1,172.17.0.1
```

Die Doppelangabe gibt es ab MySQL 8.0.13 bzw. MariaDB 10.11 und ist die
sparsamste Variante: Skripte auf dem Host funktionieren weiter, und der Port ist
nicht im ganzen Netz offen. Bei älteren Versionen geht nur `0.0.0.0`.

Danach `sudo systemctl restart mysql` (bzw. `mariadb`) und prüfen:

```bash
sudo ss -tlnp | grep 3306
```

**2. Die Firewall muss den Container durchlassen.** Das ist die Stelle, die am
meisten Zeit kostet, weil sie unauffällig ist.

Der Container liegt im Compose-Netz (`172.18.x.x`) und spricht die MySQL über
die Adresse der Docker-Bridge (`172.17.0.1`) an. Das ist eine Adresse des Hosts,
der Verkehr läuft also durch die **INPUT**-Kette — und dort greift die
Standardregel von ufw, die alles verwirft. Docker legt dafür **keine** Regel an.

Ergebnis: `i/o timeout`. Nicht `connection refused`, weil die Pakete gar nicht
ankommen. Und ein `ufw deny 3306` macht es endgültig dicht, auch für den
Container.

```bash
# Vorhandene Sperre für 3306 zuerst entfernen, Regeln gelten in ihrer Reihenfolge
sudo ufw status numbered
sudo ufw delete <nummer>

# Docker-Netze durchlassen. 172.16.0.0/12 deckt 172.16.x bis 172.31.x ab, also
# die Standard-Bridge und alle Compose-Netze.
sudo ufw allow from 172.16.0.0/12 to any port 3306 proto tcp
sudo ufw reload
```

Enger geht es mit den konkreten Subnetzen, die aber wechseln können:

```bash
docker network inspect atw-app_default -f '{{range .IPAM.Config}}{{.Subnet}}{{end}}'
```

Ist ufw gar nicht aktiv (`sudo ufw status` sagt `inactive`), liegt es nicht
daran — dann prüfen, ob der Anbieter der VM eine eigene Firewall davor hat.

**3. Der Benutzer muss vom Docker-Subnetz zugelassen sein.** Ein Benutzer
`'ffwadmin'@'localhost'` reicht nicht:

```sql
CREATE USER IF NOT EXISTS 'ffwadmin'@'172.%' IDENTIFIED BY 'HIER_DAS_PASSWORT';
GRANT SELECT, INSERT, UPDATE, DELETE ON ffw.* TO 'ffwadmin'@'172.%';
FLUSH PRIVILEGES;
```

Bewusst nur diese vier Rechte — die Anwendung legt keine Tabellen an.

**4. Tabellen für die Ersatzteile anlegen.** Einmalig, als root - der
Anwendungsbenutzer darf es nicht. Das Skript legt nur neue Tabellen an:

```bash
sudo mariadb ffw < server/sql/001_ersatzteile.sql
```

### 3. Zertifikate

nginx erwartet `certs/fullchain.pem` und `certs/privkey.pem`. Ohne sie startet
der Container nicht.

```bash
certonly --standalone -d ffwemding.dynv6.net --non-interactive --agree-tos -m michabehringer@gmail.com
sh certs/cert.sh
```

### 4. Starten

```bash
docker compose up --build -d
docker compose logs -f server
```

Erreichbar unter `https://ffwemding.dynv6.net:11200` und unter
`https://ffw.behringer.dev`. Die zweite Adresse bedient der Edge-Proxy in
`/root/edge` (Port 443, `conf.d/30-ffw.conf`, Zertifikat über
`/root/edge/certs/cert.sh`) und reicht sie über das Docker-Netz `edge` an den
nginx dieses Stacks weiter.

### 5. Prüfen

```bash
# Läuft alles?
docker compose ps

# Kommt die Datenbank an?  (401 ist richtig - falsches Passwort, aber die
# Abfrage lief)
curl -sk -o /dev/null -w '%{http_code}\n' -X POST \
  https://ffwemding.dynv6.net:11200/server/login \
  -H 'Content-Type: application/json' -d '{"username":"x","password":"x"}'

# Wird komprimiert ausgeliefert?  content-encoding: gzip muss dabei sein
curl -skI -H 'Accept-Encoding: gzip' \
  https://ffwemding.dynv6.net:11200/assets/index-*.js | grep -i content-encoding
```

## Aktualisieren

```bash
git pull
docker compose up --build -d
```

Die Nutzer bekommen beim nächsten Öffnen der App den Hinweis „Neue Version
verfügbar" und entscheiden selbst, wann sie neu laden. Die `.env` bleibt beim
Aktualisieren unberührt.

## Ersatzteile

- **Katalog:** Admins laden die Excel unter *Verwaltung → Ersatzteile
  aktualisieren* hoch. Gelesen werden nur die Spalten A bis F des Blatts
  `Preise`. Vor dem Übernehmen zeigt eine Vorschau, was sich ändert. Artikel, die
  in der Datei fehlen, werden ausgeblendet, aber nicht gelöscht.
- **Preise:** netto je Stück. Es gilt immer der aktuelle Katalogpreis - ein Upload
  ändert also auch die Beträge früherer Auswertungen.
- **Erfassung:** Gerätewarte und Admins unter *Ersatzteile*. Gerätewarte ändern
  nur eigene Einträge.
- **Auswertung:** im ZIP der Jahresauswertung liegt je Feuerwehr mit Verbrauch
  eine `<Feuerwehr> Ersatzteile.xlsx`, dazu `Ersatzteile Gesamt.xlsx`.

Der Upload braucht `client_max_body_size` in `conf.d/nginx.conf` **und** im
Edge-Proxy (`/root/edge/conf.d/30-ffw.conf`).

## Wartung

Aus der Crontab (`sudo crontab -u root -e`):

```cron
30 2 * * * sh /root/atw-app/certs/cert.sh
0 3 * * * /sbin/shutdown -r
0 */8 * * * /root/atw-app/backup/backup.sh
```

## Sicherung

`backup/backup.sh` erzeugt zwei Dinge in `/root/zap-backup` und committet sie in
das dortige Git-Repository:

- `dump.sql` — vollständiger `mysqldump`, das ist die Grundlage zum
  Zurückspielen.
- `csv/<tabelle>.csv` — je Tabelle eine Datei zum Lesen und Auswerten, etwa in
  einer Tabellenkalkulation, mit dem vollständigen Inhalt. Praktischer
  Nebeneffekt: im Git-Diff ist auf einen Blick zu sehen, was sich seit der
  letzten Sicherung geändert hat.

Die Sicherung verbindet **ohne Benutzernamen und ohne Passwort** über den
Unix-Socket. Der Client nimmt dann den Namen des aufrufenden Systembenutzers —
im Cronjob also `root` — und MariaDB prüft ihn über das `unix_socket`-Plugin.
Das ist derselbe Weg, über den `sudo mariadb` ohne Passwort funktioniert.

Zwei Wege scheitern hier, beide mit einer eigenen Fehlermeldung:

| Versuch | Fehler | Grund |
|---|---|---|
| Anwendungsbenutzer `ffwadmin` mit Passwort | **1045** `'ffwadmin'@'localhost'` | dessen Berechtigung gilt für den Zugriff aus dem Container (`'ffwadmin'@'172.%'`); vom Host sieht MariaDB `localhost` |
| `admin` mit Passwort | **1698** `'admin'@'localhost'` | dieses Konto nutzt ebenfalls `unix_socket`. Es prüft kein Passwort, sondern den Namen des Systembenutzers — der müsste `admin` heißen |

Der Unterschied zwischen 1045 und 1698 ist die Diagnose: 1045 heißt „Passwort
falsch oder Konto fehlt", 1698 heißt „Konto verlangt `unix_socket`, und die
Identität passt nicht". Bei 1698 fehlt auch der Zusatz `(using password: YES)`.

Welche Konten es gibt und wie sie prüfen:

```bash
sudo mariadb -e "SELECT user, host, plugin FROM mysql.user ORDER BY user"
```

Steht dort ein Konto, das wirklich per Passwort prüft (`plugin` ist
`mysql_native_password` oder leer), kann es in der `.env` gesetzt werden:

```
ATW_BACKUP_DB_USER=…
ATW_BACKUP_DB_PASSWORD=…
```

Ohne diese Angaben bleibt es beim Socket-Weg.

### Meldung, wenn es schiefgeht

Ein Backup, dessen Ausfall niemand bemerkt, ist keins. Wenn in der `.env` ein
Thema hinterlegt ist, meldet sich das Skript bei jedem Fehler über ntfy:

```
ATW_BACKUP_NTFY_TOPIC=ein-eigenes-thema-fuer-meldungen
```

Bewusst ein anderes Thema als das der Anwendung — eine Backup-Störung gehört
nicht in die Benachrichtigungen der Gerätewarte.

### Zurückspielen

Einmal ausprobieren, solange nichts brennt. Ein Backup, das nie zurückgespielt
wurde, ist eine Vermutung:

```bash
# In eine Testdatenbank, nicht über den Bestand
sudo mariadb -e "CREATE DATABASE ffw_test"
sudo mariadb ffw_test < /root/zap-backup/dump.sql

# Gegenprobe: gleiche Zeilenzahl wie im Original?
sudo mariadb -e "SELECT COUNT(*) FROM ffw.atemschutzpflegestelle_data"
sudo mariadb -e "SELECT COUNT(*) FROM ffw_test.atemschutzpflegestelle_data"

sudo mariadb -e "DROP DATABASE ffw_test"
```

Im Ernstfall auf den Bestand, mit einem älteren Stand aus der Historie:

```bash
cd /root/zap-backup
git log --oneline                 # gewünschten Stand suchen
git show <commit>:dump.sql > /tmp/wiederherstellung.sql
docker compose -f /root/atw-app/docker-compose.yml stop server
sudo mariadb ffw < /tmp/wiederherstellung.sql
docker compose -f /root/atw-app/docker-compose.yml start server
```

### Was dieses Verfahren leistet und was nicht

- **Auswärtige Ablage:** ja, das Git-Remote liegt nicht auf der VM. Ein
  Totalverlust der VM ist abgedeckt.
- **Aufbewahrung:** die Git-Historie, also unbegrenzt. Alte Stände lassen sich
  nicht löschen, das Repository wächst dauerhaft.
- **Datenverlust im Ernstfall:** bis zu 8 Stunden.
- **Personenbezogene Daten:** Dump und CSV enthalten Namen und — solange die
  Passwörter nicht gehasht sind — die Passwörter im Klartext. Beides liegt damit
  dauerhaft und praktisch unlöschbar beim Anbieter des Git-Remotes. Das ist eine
  bewusste Entscheidung; der wirksame Hebel dagegen ist nicht das Backup,
  sondern die Passwörter zu hashen. Soll eine Spalte doch aus den CSVs
  herausbleiben, geht das über `AUSGESCHLOSSEN` in `backup/export_csv.py` — der
  Dump kann sie nicht auslassen, weil er sonst zum Zurückspielen unbrauchbar
  wäre.

## Entwicklung

Frontend: siehe `ui/README.md`. Backend:

```bash
cd server
cp .env.example .env    # lokale Werte, u.a. ATW_NTFY_ENABLED=false
go run .
```

## Aufbau

| Dienst | Image | Aufgabe |
|---|---|---|
| `nginx` | `nginx:1.30-alpine` | TLS auf Port 11200, verteilt auf `ui` und `server` |
| `ui` | `nginx:1.30-alpine` | liefert den Frontend-Build aus, mit Kompression und Cache-Headern |
| `server` | `gcr.io/distroless/static` | Go-Backend auf Port 8080 |

Die Datenbank läuft nicht im Container, sondern auf der VM.
