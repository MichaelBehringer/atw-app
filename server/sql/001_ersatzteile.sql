-- Ersatzteilkatalog und Verbrauch je Feuerwehr.
--
-- Einmalig als root einspielen, der Anwendungsbenutzer darf bewusst keine
-- Tabellen anlegen:
--
--     sudo mariadb ffw < server/sql/001_ersatzteile.sql
--
-- Legt nur neue Tabellen an und ruehrt bestehende nicht an.

CREATE TABLE IF NOT EXISTS `atemschutzpflegestelle_ersatzteile` (
  `TEIL_NO` int(11) NOT NULL AUTO_INCREMENT,
  `ARTIKEL_NR` varchar(50) NOT NULL,
  `HERSTELLER` varchar(100) NOT NULL DEFAULT '',
  `BEZEICHNUNG` varchar(500) NOT NULL,
  -- Text, weil in der Excel auch Angaben wie "10?" stehen.
  `PE` varchar(20) DEFAULT NULL,
  -- Netto, je Stueck.
  `PREIS` decimal(10,2) NOT NULL,
  `PREIS_DATUM` date DEFAULT NULL,
  -- 0 = kommt in der zuletzt hochgeladenen Excel nicht mehr vor.
  `IS_ACTIVE` int(11) NOT NULL DEFAULT 1,
  PRIMARY KEY (`TEIL_NO`),
  UNIQUE KEY `UK_ERSATZTEILE_ARTIKEL_NR` (`ARTIKEL_NR`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_german2_ci;

-- Der Preis steht bewusst nicht hier: abgerechnet wird immer mit dem aktuellen
-- Preis aus dem Katalog.
CREATE TABLE IF NOT EXISTS `atemschutzpflegestelle_ersatzteil_verbrauch` (
  `VERBRAUCH_NO` int(11) NOT NULL AUTO_INCREMENT,
  `TEIL_NO` int(11) NOT NULL,
  `CITY_NO` int(11) NOT NULL,
  `PERS_NO` int(11) NOT NULL,
  `DATE_WORK` date NOT NULL,
  `ANZAHL` int(11) NOT NULL,
  PRIMARY KEY (`VERBRAUCH_NO`),
  KEY `IX_VERBRAUCH_CITY_DATE` (`CITY_NO`, `DATE_WORK`),
  CONSTRAINT `FK_VERBRAUCH_TEIL` FOREIGN KEY (`TEIL_NO`)
    REFERENCES `atemschutzpflegestelle_ersatzteile` (`TEIL_NO`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_german2_ci;
