---
title: "Wirtschaftsinformatik: Datenbankmanagement - Vorlesungsskript (30 Slides)"
summary: "Umfassendes Skript für einen 90-Minuten-Basiskurs zu Datenbankmanagement in der Wirtschaftsinformatik"
updated: 2026-03-19
---

# Wirtschaftsinformatik: Datenbankmanagement
## Vorlesungsskript für einen Basiskurs (30 Slides)

---

## **TEIL 1: EINFÜHRUNG & KONTEXT (Slides 1-5)**

### Slide 1: Titel & Agenda
**Titel:** Datenbankmanagement in der Wirtschaftsinformatik

**Inhalte:**
- Dauer: 90 Minuten
- Format: Vortrag + Diskussion + Hands-on Demo
- Zielgruppe: Bachelor-Studierende (1.-2. Semester)

**Lernziele:**
1. Verstehen, warum Datenbanken für Unternehmen kritisch sind
2. Kennen der Grundkonzepte (DBMS, SQL, Datenmodelle)
3. Praktische Anwendung: Datenbanken in realen Szenarien entwerfen

---

### Slide 2: Warum Datenbanken?
**Kernfrage:** Wie speichern Unternehmen Millionen Datensätze?

**Szenarios:**
- **E-Commerce:** Amazon speichert 15M+ Produkte + Kundenorders
- **Banken:** Millionen Transaktionen täglich, Konsistenz essentiell
- **HR-Systeme:** Mitarbeiterdaten, Gehälter, Urlaubstage
- **Healthcare:** Patientenakten, Diagnosen, Medikationen

**Problem ohne DB:**
- Excel-Sheets → Datenverlust, keine Konsistenz
- Dateien im Ordner → Keine Queries möglich
- Manuelles Verwalten → Fehleranfällig

**Lösung:** Strukturierte Datenbanken mit automatischen Sichereitsmechanismen

---

### Slide 3: Was ist ein Datenbankmanagementsystem (DBMS)?
**Definition:**
Ein DBMS ist Software, die Daten speichert, organisiert und zugänglich macht.

**Kernfunktionen:**
1. **Speicherung** - Persistent und zuverlässig
2. **Abruf** - Schnelle Queries (SQL)
3. **Sicherheit** - Autorisierung, Verschlüsselung
4. **Konsistenz** - ACID-Prinzipien
5. **Performance** - Optimierte Indizes und Caching

**Populäre DBMS:**
- Relational: PostgreSQL, MySQL, Oracle, SQL Server
- NoSQL: MongoDB, Cassandra, Redis
- Graph: Neo4j
- Cloud: AWS RDS, Google Cloud SQL

---

### Slide 4: Wirtschaftsinformatik & Datenmanagement
**Wirtschaftsinformatik** = Informatik im Dienste der Geschäftsprozesse

**Relevanz von DBMS in der Wirtschaft:**
- **Business Intelligence:** Datenanalyse für bessere Entscheidungen
- **CRM (Customer Relationship Mgmt):** Kundeninteraktionen tracken
- **ERP (Enterprise Resource Planning):** Ganze Unternehmensabläufe
- **Compliance:** Regelungen einhalten (DSGVO, Datenschutz)

**Geschäftswert:**
- 1 Minute Datenbank-Ausfall ≈ $30,000+ Verlust (z.B. für Airlines)
- Falsche Daten → Falsche Geschäftsentscheidungen

---

### Slide 5: Überblick: Vom Datenmodell zur Implementierung
**Workflow (vereinfacht):**

```
1. Geschäftsanforderung
   ↓
2. Konzeptuelles Datenmodell (Entity-Relationship Diagram)
   ↓
3. Logisches Datenmodell (Tabellen, Relationen)
   ↓
4. Physisches Datenmodell (Indizes, Partitionierung)
   ↓
5. SQL-Implementation
   ↓
6. Test & Optimierung
```

**Was wir heute lernen:** Schritte 2-5

---

## **TEIL 2: RELATIONALES DATENMODELL (Slides 6-10)**

### Slide 6: Das Relationale Modell
**Kernidee:** Daten in **Tabellen** (Relationen) organisieren

**Terminologie:**
- **Tabelle (Relation):** z.B. "Mitarbeiter"
- **Spalte (Attribut):** z.B. "Name", "Gehalt", "Abteilung"
- **Zeile (Tupel/Record):** Ein Datensatz, z.B. "Max Schmidt | 45.000€ | IT"
- **Primärschlüssel (Primary Key):** Unique Identifier (z.B. Mitarbeiter-ID: 001)
- **Fremdschlüssel (Foreign Key):** Verweis auf andere Tabelle (z.B. Abteilungs-ID in Mitarbeiter-Tabelle)

**Beispiel: Mitarbeiter-Tabelle**

| Mitarbeiter_ID | Name | Gehalt | Abteilung_ID |
|---|---|---|---|
| 001 | Max Schmidt | 45.000 | 10 |
| 002 | Anna Müller | 52.000 | 20 |
| 003 | Tom Bauer | 48.000 | 10 |

---

### Slide 7: Normalisierung (Datenbankdesign)
**Problem:** Redundante Daten führen zu Anomalien

**Beispiel (schlecht):**

| Mitarbeiter_ID | Name | Abteilung | Abteilungsleiter |
|---|---|---|---|
| 001 | Max | IT | Dr. Jung |
| 002 | Anna | HR | Hr. Schmidt |
| 003 | Tom | IT | Dr. Jung |

→ "Dr. Jung" wiederholt sich → Bei Änderung müssen mehrere Zeilen aktualisiert werden

**Normalisierung (gut):**

**Tabelle 1: Mitarbeiter**

| Mitarbeiter_ID | Name | Abteilung_ID |
|---|---|---|
| 001 | Max | 10 |
| 002 | Anna | 20 |
| 003 | Tom | 10 |

**Tabelle 2: Abteilung**

| Abteilung_ID | Abteilungsname | Leiter |
|---|---|---|
| 10 | IT | Dr. Jung |
| 20 | HR | Hr. Schmidt |

**Vorteile:**
- Keine Redundanz
- Konsistente Updates
- Weniger Speicher

---

### Slide 8: Datenbankdesign — Entity-Relationship Diagram (ERD)
**Schritt:** Geschäftsanforderung → Visuelle Planung

**Beispiel: Universitäts-Datenbank**

```
┌──────────────┐              ┌────────────┐
│ Studierende  │──┬────────┬──│  Vorlesung │
│              │  │ enrolled│  │            │
│ - MatrikelNr │  │    in   │  │ - VorlesID │
│ - Name       │  │  (M:N)  │  │ - Titel    │
│ - Email      │  │         │  │ - Dozent   │
└──────────────┘  │         │  └────────────┘
                  └─────────┘

        ┌─────────────────┐
        │ Prüfungsergebnis│
        │                 │
        │ - MatrikelNr    │
        │ - VorlesID      │
        │ - Note          │
        └─────────────────┘
```

**Notation:**
- **1:1** = Ein Studierende hat ein Profil
- **1:N** = Ein Dozent unterrichtet viele Vorlesungen
- **M:N** = Viele Studierende in vielen Vorlesungen

---

### Slide 9: Constraints & Integrität
**Constraints:** Regeln zur Datenkonsistenz

**Typ | Beispiel | Funktion**
- **Primary Key** | MatrikelNr | Eindeutig, Not Null
- **Foreign Key** | Abteilung_ID referenziert Abteilung.ID | Beziehungen konsistent halten
- **Unique** | Email | Nur ein Wert pro Spalte
- **Not Null** | Name | Muss einen Wert haben
- **Check** | Gehalt > 0 | Gültigkeitsbereich

**Integrität automatisch:**
```sql
CREATE TABLE Mitarbeiter (
    ID INT PRIMARY KEY,
    Name VARCHAR(100) NOT NULL,
    Gehalt DECIMAL(10, 2) CHECK (Gehalt > 0),
    Email VARCHAR(100) UNIQUE,
    Abteilung_ID INT REFERENCES Abteilung(ID)
);
```

---

### Slide 10: Datentypen in SQL
**Häufigste Typen:**

| Typ | Beispiel | Speicher | Use Case |
|---|---|---|---|
| **INT** | 42 | 4 Bytes | Ganze Zahlen |
| **DECIMAL(10,2)** | 1234.56 | Variabel | Geldbeträge (exakt) |
| **VARCHAR(n)** | "Max Schmidt" | n Bytes | Text (variable Länge) |
| **CHAR(n)** | "DE" | n Bytes | Text (feste Länge) |
| **DATE** | 2026-03-19 | 3 Bytes | Datumsangaben |
| **DATETIME** | 2026-03-19 14:30:00 | 8 Bytes | Timestamp |
| **BOOLEAN** | TRUE / FALSE | 1 Byte | Ja/Nein |
| **TEXT** | (Großer Text) | Variabel | Lange Texte, Beschreibungen |

**Wahl des Typs = Sicherheit + Performance**
- Falsch: Name als INT → Compiler-Fehler
- Richtig: Gehalt als DECIMAL, nicht FLOAT (Rundungsfehler bei Geld!)

---

## **TEIL 3: SQL-GRUNDLAGEN (Slides 11-18)**

### Slide 11: SQL Überblick
**SQL** = Structured Query Language (1974, ISO-Standard)

**4 Hauptbefehle (CRUD):**
- **CREATE** - Datenbank/Tabellen erstellen
- **SELECT** - Read-Daten (R in CRUD)
- **UPDATE** - Ändern (U in CRUD)
- **DELETE** - Löschen (D in CRUD)

**Zusätzlich:**
- **INSERT** - Neue Daten eingeben (C in CRUD)
- **DROP** - Tabelle löschen
- **ALTER** - Tabelle ändern

**Syntax-Prinzipien:**
- Case-insensitive Keywords: `SELECT`, `select`, `SeLeCt` gleich
- Aber: Tabell-/Spaltennamen oft case-sensitive
- Statements mit `;` beenden

---

### Slide 12: CREATE TABLE
**Datenbank vorbereiten:**

```sql
-- Neue Datenbank
CREATE DATABASE Firma;
USE Firma;

-- Tabelle erstellen
CREATE TABLE Abteilung (
    Abteilung_ID INT PRIMARY KEY AUTO_INCREMENT,
    Name VARCHAR(100) NOT NULL,
    Budget DECIMAL(12, 2),
    Gründung DATE
);

-- Tabelle mit Foreign Key
CREATE TABLE Mitarbeiter (
    Mitarbeiter_ID INT PRIMARY KEY AUTO_INCREMENT,
    Name VARCHAR(100) NOT NULL,
    Email VARCHAR(100) UNIQUE,
    Gehalt DECIMAL(10, 2) CHECK (Gehalt >= 0),
    Abteilung_ID INT NOT NULL,
    FOREIGN KEY (Abteilung_ID) REFERENCES Abteilung(Abteilung_ID)
);
```

**AUTO_INCREMENT** = DB vergibt automatisch die nächste ID

---

### Slide 13: INSERT — Daten einfügen
**Neue Datensätze hinzufügen:**

```sql
-- Abteilungen einfügen
INSERT INTO Abteilung (Name, Budget, Gründung)
VALUES ('IT', 500000.00, '2010-03-15');

INSERT INTO Abteilung (Name, Budget, Gründung)
VALUES ('HR', 200000.00, '2008-01-01');

INSERT INTO Abteilung (Name, Budget, Gründung)
VALUES ('Vertrieb', 350000.00, '2015-06-10');

-- Mitarbeiter einfügen
INSERT INTO Mitarbeiter (Name, Email, Gehalt, Abteilung_ID)
VALUES ('Max Schmidt', 'max@firma.de', 45000.00, 1);

INSERT INTO Mitarbeiter (Name, Email, Gehalt, Abteilung_ID)
VALUES ('Anna Müller', 'anna@firma.de', 52000.00, 2);

-- Mehrere Zeilen auf einmal
INSERT INTO Mitarbeiter (Name, Email, Gehalt, Abteilung_ID) VALUES
('Tom Bauer', 'tom@firma.de', 48000.00, 1),
('Lisa Wolf', 'lisa@firma.de', 55000.00, 3),
('Peter Krüger', 'peter@firma.de', 50000.00, 1);
```

---

### Slide 14: SELECT — Daten abfragen
**Basis-Syntax:**

```sql
-- Alle Spalten
SELECT * FROM Mitarbeiter;

-- Bestimmte Spalten
SELECT Name, Email, Gehalt FROM Mitarbeiter;

-- Mit Aliasing
SELECT Name AS "Mitarbeitername", 
       Gehalt AS "Monatsgehalt (€)" 
FROM Mitarbeiter;

-- Berechnet Spalten
SELECT Name, 
       Gehalt,
       Gehalt * 12 AS "Jahresgehalt"
FROM Mitarbeiter;

-- DISTINCT (Duplikate entfernen)
SELECT DISTINCT Abteilung_ID FROM Mitarbeiter;
-- Ausgabe: 1, 2, 3 (ohne Wiederholung)
```

**Output-Beispiel:**

| Name | Email | Gehalt |
|---|---|---|
| Max Schmidt | max@firma.de | 45000.00 |
| Anna Müller | anna@firma.de | 52000.00 |
| Tom Bauer | tom@firma.de | 48000.00 |

---

### Slide 15: WHERE — Filtern
**Datensätze nach Kriterium selektieren:**

```sql
-- Einfache Bedingung
SELECT Name, Gehalt FROM Mitarbeiter
WHERE Gehalt > 50000;

-- Vergleichsoperatoren: =, <>, <, >, <=, >=
SELECT * FROM Mitarbeiter
WHERE Abteilung_ID = 1;

-- Logische Operatoren: AND, OR, NOT
SELECT Name, Gehalt FROM Mitarbeiter
WHERE Gehalt > 45000 AND Abteilung_ID = 1;

SELECT * FROM Mitarbeiter
WHERE Name = 'Max Schmidt' OR Name = 'Anna Müller';

-- LIKE (Pattern-Matching)
SELECT * FROM Mitarbeiter
WHERE Email LIKE '%@firma.de';  -- Endet mit @firma.de

-- IN (Liste)
SELECT * FROM Mitarbeiter
WHERE Abteilung_ID IN (1, 3);

-- BETWEEN (Bereich)
SELECT * FROM Mitarbeiter
WHERE Gehalt BETWEEN 45000 AND 52000;

-- IS NULL
SELECT * FROM Mitarbeiter
WHERE Email IS NULL;
```

---

### Slide 16: ORDER BY, LIMIT, GROUP BY
**Sortierung & Gruppierung:**

```sql
-- ORDER BY (ASC=aufsteigend, DESC=absteigend)
SELECT Name, Gehalt FROM Mitarbeiter
ORDER BY Gehalt DESC;  -- Höchstverdiener zuerst

-- LIMIT (nur erste N Zeilen)
SELECT Name, Gehalt FROM Mitarbeiter
ORDER BY Gehalt DESC
LIMIT 3;  -- Top 3 Verdiener

-- GROUP BY (Gruppierung + Aggregation)
SELECT Abteilung_ID, COUNT(*) AS Anzahl
FROM Mitarbeiter
GROUP BY Abteilung_ID;

-- Output:
-- Abteilung_ID | Anzahl
-- 1            | 3
-- 2            | 1
-- 3            | 1

-- Aggregations-Funktionen
SELECT 
    Abteilung_ID,
    COUNT(*) AS Anzahl,
    AVG(Gehalt) AS Durchschnitt,
    MIN(Gehalt) AS Minimum,
    MAX(Gehalt) AS Maximum,
    SUM(Gehalt) AS Summe
FROM Mitarbeiter
GROUP BY Abteilung_ID;

-- HAVING (Filter nach Gruppierung)
SELECT Abteilung_ID, AVG(Gehalt) as AvgGehalt
FROM Mitarbeiter
GROUP BY Abteilung_ID
HAVING AVG(Gehalt) > 49000;  -- Nur Abteilungen mit Ø > 49k
```

---

### Slide 17: JOIN — Tabellen verbinden
**Problem:** Daten in mehreren Tabellen → Kombinieren nötig

```sql
-- INNER JOIN (Nur übereinstimmende Records)
SELECT m.Name, m.Gehalt, a.Name as Abteilung
FROM Mitarbeiter m
INNER JOIN Abteilung a ON m.Abteilung_ID = a.Abteilung_ID;

-- Output:
-- Name         | Gehalt | Abteilung
-- Max Schmidt  | 45000  | IT
-- Anna Müller  | 52000  | HR
-- Tom Bauer    | 48000  | IT

-- LEFT JOIN (Alle aus linker Tabelle, auch wenn kein Match)
SELECT m.Name, a.Name as Abteilung
FROM Mitarbeiter m
LEFT JOIN Abteilung a ON m.Abteilung_ID = a.Abteilung_ID;

-- FULL OUTER JOIN (Alle Records aus beiden Tabellen)
-- (Nicht alle DB-Systeme unterstützen FULL OUTER)
SELECT m.Name, a.Name
FROM Mitarbeiter m
FULL OUTER JOIN Abteilung a ON m.Abteilung_ID = a.Abteilung_ID;

-- Multiple JOINs
SELECT m.Name, a.Name as Abteilung, d.Name as Direktor
FROM Mitarbeiter m
INNER JOIN Abteilung a ON m.Abteilung_ID = a.Abteilung_ID
LEFT JOIN Mitarbeiter d ON a.Leiter_ID = d.Mitarbeiter_ID;
```

---

### Slide 18: UPDATE & DELETE
**Daten ändern und löschen:**

```sql
-- UPDATE (Ändern)
UPDATE Mitarbeiter
SET Gehalt = 55000
WHERE Name = 'Max Schmidt';

-- Multiple Felder
UPDATE Mitarbeiter
SET Gehalt = Gehalt * 1.05, Email = 'max.schmidt@firma.de'
WHERE Mitarbeiter_ID = 1;

-- Mit Condition (z.B. Bonus für IT)
UPDATE Mitarbeiter
SET Gehalt = Gehalt * 1.10
WHERE Abteilung_ID = 1;

-- DELETE (Löschen)
DELETE FROM Mitarbeiter
WHERE Mitarbeiter_ID = 5;

-- Mit Condition (vorsichtig!)
DELETE FROM Mitarbeiter
WHERE Gehalt < 40000;

-- ⚠️ NIEMALS OHNE WHERE!
-- DELETE FROM Mitarbeiter;  ← ALLE Datensätze gelöscht!

-- TRUNCATE (schneller, löscht alle, setzt IDs zurück)
TRUNCATE TABLE Mitarbeiter;
```

**Best Practice:** Immer `WHERE` verwenden, vor DELETE/UPDATE testen mit `SELECT`!

---

## **TEIL 4: DATENBANK-VERWALTUNG & PERFORMANCE (Slides 19-25)**

### Slide 19: Transaktionen & ACID
**Szenario:** Geldtransfer zwischen Konten

```
Konto A: 1000€ → -500€
Konto B: 500€ → +500€
```

**Problem:** Was wenn Server ausfällt zwischen den beiden Updates?
→ **Transaktion** = Alles-oder-Nichts Operation

```sql
BEGIN TRANSACTION;

UPDATE Konto SET Balance = Balance - 500 WHERE Konto_ID = 1;
UPDATE Konto SET Balance = Balance + 500 WHERE Konto_ID = 2;

COMMIT;  -- Bestätigung: beide Changes speichern
-- oder ROLLBACK;  -- Alles rückgängig machen
```

**ACID-Eigenschaften:**

| Eigenschaft | Bedeutung | Beispiel |
|---|---|---|
| **Atomicity** (Atomarität) | Ganz oder Gar nicht | Entweder beide Transfers oder keine |
| **Consistency** (Konsistenz) | Datenintegrität | Gesamtsumme bleibt gleich |
| **Isolation** (Isolation) | Konkurrierende Zugriffe stören sich nicht | 2 Transfers parallel = kein Konflikt |
| **Durability** (Dauerhaftigkeit) | Nach COMMIT = sicher gespeichert | Nach Stromausfall noch da |

---

### Slide 20: Indizes (Performance)
**Problem:** `SELECT * FROM Mitarbeiter WHERE Email = 'max@firma.de'` durchsucht alle Millionen Zeilen

**Lösung:** **Index** = Schnelle Lookup-Struktur (wie Buch-Sachregister)

```sql
-- Index anlegen
CREATE INDEX idx_email ON Mitarbeiter(Email);

-- Seitdem: SELECT ... WHERE Email = '...' 1000x schneller!

-- Unique Index (zusätzlich constraint)
CREATE UNIQUE INDEX idx_email ON Mitarbeiter(Email);

-- Multi-Column Index
CREATE INDEX idx_abt_gehalt ON Mitarbeiter(Abteilung_ID, Gehalt);

-- Index löschen
DROP INDEX idx_email ON Mitarbeiter;
```

**Kosten:**
- ✅ Schnelle SELECTs
- ✅ UNIQUE constraint
- ❌ Langsamere INSERTs/UPDATEs (Index muss aktualisiert werden)
- ❌ Extra Speicher

**Faustregel:** Index auf Spalten, die oft in WHERE/JOIN verwendet werden

---

### Slide 21: Primärschlüssel vs. Foreign Keys
**Primärschlüssel (Primary Key):**
- Eindeutig innerhalb der Tabelle
- Nicht NULL
- Jede Tabelle sollte einen haben
- Verwendet für schnelle Zugriffe

**Foreign Key (Fremdschlüssel):**
- Verweis auf Primary Key einer anderen Tabelle
- Erhält **Referenzielle Integrität**
- Verhindert verwaiste Datensätze

```sql
-- Beispiel: Student löschen?
DELETE FROM Student WHERE Student_ID = 123;
-- → Fehler! Vorlesungen referenzieren noch Student 123
-- → Erst Vorlesungen löschen oder Update, dann Student

-- Mit Cascade (automatisch aktualisieren/löschen)
ALTER TABLE Mitarbeiter
ADD CONSTRAINT FK_Abteilung
FOREIGN KEY (Abteilung_ID) REFERENCES Abteilung(Abteilung_ID)
ON DELETE CASCADE;  -- Wenn Abteilung gelöscht, auch Mitarbeiter
```

---

### Slide 22: Sicherheit & Zugriffskontrolle
**3 Ebenen der Sicherheit:**

**1. Authentication (Wer bist du?)**
```sql
-- Benutzer + Passwort
CREATE USER 'analyst'@'localhost' IDENTIFIED BY 'secure_password';
```

**2. Authorization (Was darfst du?)**
```sql
-- Nur bestimmte Tabellen zugänglich
GRANT SELECT ON Firma.Mitarbeiter TO 'analyst'@'localhost';
GRANT SELECT, UPDATE ON Firma.Abteilung TO 'analyst'@'localhost';

-- Verwehren
REVOKE DELETE ON Firma.* FROM 'analyst'@'localhost';
```

**3. Encryption (Datenschutz)**
```sql
-- Sensitive Felder verschlüsseln bei Speicherung
UPDATE Mitarbeiter SET SSN = AES_ENCRYPT(SSN, 'key') WHERE 1=1;
SELECT AES_DECRYPT(SSN, 'key') FROM Mitarbeiter;
```

**Best Practices:**
- ❌ Root-Passwort nicht mit jedem teilen
- ✅ Role-based Access (Analyst, Manager, Admin)
- ✅ Logs für sensible Operationen (DELETE, UPDATE)
- ✅ Backups regelmäßig testen

---

### Slide 23: Backup & Wiederherstellung
**Szenario:** Ransomware löscht alle Daten → Backup = Rettung

```bash
# Full Backup (PostgreSQL)
pg_dump firma > firma_backup_2026-03-19.sql

# Restore
psql firma < firma_backup_2026-03-19.sql

# Incremental Backup (nur Änderungen seit letztem Backup)
# Schneller + weniger Speicher für häufige Backups

# Backups testen! (nicht nur angelegen)
# Regel: "Backups don't count, only restores count"
```

**Backup-Strategie (3-2-1 Regel):**
- 3 Kopien der Daten
- 2 verschiedene Medien (z.B. SSD + Cloud)
- 1 Kopie an anderem Ort (Offsite)

---

### Slide 24: Monitoring & Logs
**Warum?** Fehler erkennen, Performance-Probleme identifizieren

```sql
-- Query-Performance messen
EXPLAIN SELECT * FROM Mitarbeiter WHERE Email = 'max@firma.de';
-- Output zeigt: Sequential Scan (langsam) oder Index Scan (schnell)

-- Lange laufende Queries stopfen
SHOW PROCESSLIST;  -- aktive Verbindungen
KILL 123;  -- Connection beenden

-- Fehler-Logs prüfen
SHOW ERRORS;
SHOW WARNINGS;

-- Größe prüfen
SELECT table_name, ROUND(((data_length + index_length) / 1024 / 1024), 2) MB
FROM information_schema.tables 
WHERE table_schema = 'firma';
```

**Monitoring-Tools:**
- MySQL Workbench (visuelle Analyse)
- pgAdmin (PostgreSQL)
- CloudWatch (AWS)
- Datadog, New Relic (Professionell)

---

### Slide 25: Query-Optimierung
**Langsame Query → Schnelle Query**

```sql
-- ❌ SCHLECHT (Full Table Scan)
SELECT * FROM Mitarbeiter WHERE YEAR(Einstellungsdatum) = 2020;
-- DB muss jede Zeile prüfen!

-- ✅ GUT (Index nutzbar)
SELECT * FROM Mitarbeiter 
WHERE Einstellungsdatum >= '2020-01-01' 
AND Einstellungsdatum < '2021-01-01';
-- Index auf Einstellungsdatum → schneller!

-- ❌ SCHLECHT (Berechnungen in WHERE)
SELECT * FROM Mitarbeiter WHERE Gehalt * 12 > 500000;

-- ✅ GUT
SELECT * FROM Mitarbeiter WHERE Gehalt > 41667;

-- ❌ SCHLECHT (SELECT *)
SELECT * FROM Mitarbeiter;  -- 50 Spalten × 100.000 Zeilen = viel Netzwerk

-- ✅ GUT (nur nötige Spalten)
SELECT Name, Email FROM Mitarbeiter;

-- Subqueries vs. Joins
-- ❌ N+1 problem
SELECT * FROM Abteilung;
foreach abt:
    SELECT COUNT(*) FROM Mitarbeiter WHERE Abteilung_ID = abt.ID;

-- ✅ Single Query mit JOIN
SELECT a.Name, COUNT(m.Mitarbeiter_ID) 
FROM Abteilung a 
LEFT JOIN Mitarbeiter m ON a.Abteilung_ID = m.Abteilung_ID 
GROUP BY a.Abteilung_ID;
```

---

## **TEIL 5: REALE SZENARIEN & BEST PRACTICES (Slides 26-30)**

### Slide 26: Entity-Relationship Diagram (ERD) — Praxisbeispiel
**Szenario:** E-Commerce Plattform (Online-Shop)

```
┌─────────────────┐
│   Kunde         │
│                 │
│ - Kunde_ID (PK) │◄─────┐
│ - Name          │      │
│ - Email         │      │
│ - Adresse       │      │ 1:N
└─────────────────┘      │
                         │
                    ┌────────────────┐
                    │   Bestellung   │
                    │                │
                    │ - Bestellung_ID│
                    │ - Kunde_ID (FK)│◄────┐
                    │ - Datum        │     │
                    │ - Total        │     │ 1:N
                    └────────────────┘     │
                           │              │
                           │ M:N      ┌───────────────┐
                      ┌────┴────┐     │   Produkt     │
                      │  Besteht │     │               │
                      │   Aus   │────►│ - Produkt_ID  │
                      │ Position│     │ - Name        │
                      │         │     │ - Preis       │
                      └─────────┘     │ - Lagerbestand│
                                      └───────────────┘
```

**Realisierung in SQL:**
```sql
CREATE TABLE Kunde (
    Kunde_ID INT PRIMARY KEY AUTO_INCREMENT,
    Name VARCHAR(100) NOT NULL,
    Email VARCHAR(100) UNIQUE,
    Adresse TEXT
);

CREATE TABLE Bestellung (
    Bestellung_ID INT PRIMARY KEY AUTO_INCREMENT,
    Kunde_ID INT NOT NULL,
    Datum DATE,
    Total DECIMAL(10, 2),
    FOREIGN KEY (Kunde_ID) REFERENCES Kunde(Kunde_ID)
);

CREATE TABLE Produkt (
    Produkt_ID INT PRIMARY KEY AUTO_INCREMENT,
    Name VARCHAR(100),
    Preis DECIMAL(8, 2),
    Lagerbestand INT
);

CREATE TABLE Bestellung_Position (
    Position_ID INT PRIMARY KEY AUTO_INCREMENT,
    Bestellung_ID INT,
    Produkt_ID INT,
    Menge INT,
    Preis_Einheit DECIMAL(8, 2),
    FOREIGN KEY (Bestellung_ID) REFERENCES Bestellung(Bestellung_ID),
    FOREIGN KEY (Produkt_ID) REFERENCES Produkt(Produkt_ID)
);
```

---

### Slide 27: Häufige Fehler & Fallstricke
**Fehler 1: Keine Normalisierung**
```sql
-- ❌ SCHLECHT
CREATE TABLE Verkauf (
    ID INT,
    Kunde_Name VARCHAR(100),
    Kunde_Stadt VARCHAR(100),
    Produkt_Name VARCHAR(100),
    Produkt_Kategorie VARCHAR(100),
    Betrag DECIMAL(10,2)
);
-- → Redundanz, Update-Anomalien

-- ✅ RICHTIG: Separate Tabellen
CREATE TABLE Kunde (Kunde_ID, Name, Stadt);
CREATE TABLE Produkt (Produkt_ID, Name, Kategorie);
CREATE TABLE Verkauf (ID, Kunde_ID, Produkt_ID, Betrag);
```

**Fehler 2: Falsche Datentypen**
```sql
-- ❌ Geldbeträge als FLOAT
CREATE TABLE Rechnung (Betrag FLOAT);
-- → 0.1 + 0.2 = 0.30000000000000004 ❌

-- ✅ DECIMAL verwenden
CREATE TABLE Rechnung (Betrag DECIMAL(10, 2));
```

**Fehler 3: Fehlende Indizes**
```sql
-- Performance-Disaster: Keine Indizes auf häufig gefilterten Spalten
-- ✅ Nach CREATE:
CREATE INDEX idx_email ON Kunde(Email);
CREATE INDEX idx_bestellung_datum ON Bestellung(Datum);
```

**Fehler 4: Backup != Disaster Recovery**
```
Backup = Daten kopieren
Disaster Recovery = Getestete Wiederherstellung innerhalb SLA (z.B. 1h)
```

---

### Slide 28: SQL für Geschäftsanalyse
**Realistische Geschäfts-Queries:**

```sql
-- 1. Umsatz pro Monat (Trend)
SELECT DATE_TRUNC('month', Datum) as Monat, 
       SUM(Total) as Umsatz,
       COUNT(*) as Bestellungen
FROM Bestellung
GROUP BY DATE_TRUNC('month', Datum)
ORDER BY Monat DESC;

-- 2. Top-Kunden (80/20 Prinzip)
SELECT Kunde_ID, SUM(Total) as Lifetime_Value, COUNT(*) as Orders
FROM Bestellung
GROUP BY Kunde_ID
ORDER BY Lifetime_Value DESC
LIMIT 10;

-- 3. Lagerbestände prüfen (< 10 Einheiten)
SELECT Produkt_ID, Name, Lagerbestand
FROM Produkt
WHERE Lagerbestand < 10
ORDER BY Lagerbestand ASC;

-- 4. Durchschnittlicher Bestellwert
SELECT AVG(Total) as Durchschnitt, 
       MIN(Total) as Minimum, 
       MAX(Total) as Maximum
FROM Bestellung;

-- 5. Kundenanalyse: Neue vs. Treue Kunden
SELECT 
    k.Kunde_ID,
    k.Name,
    COUNT(b.Bestellung_ID) as Anzahl_Bestellungen,
    SUM(b.Total) as Umsatz,
    MAX(b.Datum) as Letzte_Bestellung,
    DATEDIFF(NOW(), MAX(b.Datum)) as Tage_Seit_Letzte_Bestellung
FROM Kunde k
LEFT JOIN Bestellung b ON k.Kunde_ID = b.Kunde_ID
GROUP BY k.Kunde_ID
HAVING COUNT(b.Bestellung_ID) = 1  -- Nur 1 Bestellung = Neukunde?
ORDER BY Letzte_Bestellung DESC;
```

---

### Slide 29: NoSQL vs. Relational (Überblick)
**Wann welche Lösung?**

| Kriterium | Relational (SQL) | NoSQL |
|---|---|---|
| **Struktur** | Fest (Schema) | Flexibel (Schema-less) |
| **Beziehungen** | Foreign Keys, Joins | Document-Embedding |
| **Skalbarkeit** | Vertical (bessere Hardware) | Horizontal (verteilte Systeme) |
| **Transaktionen** | ACID (stark) | Eventual Consistency (schwächer) |
| **Queries** | SQL (mächtig) | Key-Value, Map-Reduce |
| **Beste Use Cases** | Geschäftsdaten, Finanz, HR | Zeitserien, Social Graph, Content |

**Beispiele:**
- ✅ SQL: Banken, ERP, Universitäten
- ✅ NoSQL: Instagram (Bilder), Twitter (Tweets), IoT-Sensoren

**Hybrid-Ansätze (Polyglot Persistence):**
- Relational DB für Transaktionen
- Redis für Caching
- Elasticsearch für Suchindizes

---

### Slide 30: Zusammenfassung & Ausblick
**Was wir gelernt haben:**

1. ✅ **Konzepte:** Relationales Modell, Normalisierung, ACID
2. ✅ **Designt:** Entity-Relationship Diagrams
3. ✅ **Praktisch:** SQL (SELECT, INSERT, UPDATE, DELETE, JOIN)
4. ✅ **Management:** Indizes, Transaktionen, Sicherheit, Backup
5. ✅ **Performance:** Query-Optimierung, Monitoring

**Nächste Schritte**

**Level 1 (Beginner):**
- Eigene kleine Datenbank designen
- CRUD-Operationen üben
- Joins verstehen

**Level 2 (Intermediate):**
- Datenbank-Design für größere Systeme
- Performance-Tuning
- Backup & Disaster Recovery

**Level 3 (Advanced):**
- Distributed Databases
- Data Warehouses & Analytics
- Cloud Solutions (AWS RDS, GCP BigQuery)

**Ressourcen für weitere Lernen:**
- W3Schools SQL Tutorial
- PostgreSQL / MySQL Official Documentation
- Books: "SQL Performance Explained" (Markus Winand)
- Plattformen: LeetCode Database Challenges, Mode SQL Tutorial

**Abschluss:**
> "Datenbanken sind die Grundlage moderner Geschäftssysteme. Wer Daten effizient verwalten kann, hat einen Wettbewerbsvorteil."

---

## **ANHANG: Schnelkreferenz für Lehrende**

### Zeitplan (90 Minuten)
- **Slides 1-5** (10 Min): Motivation & Überblick
- **Slides 6-10** (15 Min): Relationales Modell
- **Slides 11-18** (35 Min): SQL Grundlagen (mit Live-Demo!)
- **Slides 19-25** (20 Min): Management & Performance
- **Slides 26-30** (10 Min): Reale Szenarien + Q&A

### Demo-Szeptarium (Praktisch während Vortrag)
```sql
-- Live: Tabelle erstellen
CREATE TABLE Mitarbeiter (...);

-- Live: Daten einfügen
INSERT INTO Mitarbeiter VALUES (...);

-- Live: Abfrage
SELECT * FROM Mitarbeiter WHERE ...;

-- Live: Join
SELECT * FROM Mitarbeiter JOIN Abteilung ON ...;
```

### Diskussionsfragen
1. Warum ist Normalisierung wichtig?
2. Wann würdet ihr einen Index erstellen?
3. SQL vs. Python für Datenbearbeitung?
4. ACID oder BASE? (Banken vs. Social Media)
5. Backup-Strategie für euer Startup?

---

**Erstellt:** 2026-03-19 | **Schwierigkeitsgrad:** Basiskurs (Level 1-2)
