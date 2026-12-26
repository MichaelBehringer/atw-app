import { Alert, Button, Modal, Typography, Upload } from 'antd';
import { UploadOutlined } from '@ant-design/icons';
import { useState } from 'react';
import { doPostRequestAuth } from '../helper/RequestHelper';
import { myToastError, myToastSuccess } from '../helper/ToastHelper';
import { euro, fehlertext } from '../helper/ersatzteile';
import useCloseOnBack from '../hooks/useCloseOnBack';

const { Text } = Typography;

function Abschnitt({ titel, eintraege, zeile }) {
  if (eintraege.length === 0) return null;
  return (
    <details style={{ marginTop: 12 }}>
      <summary style={{ cursor: 'pointer', fontWeight: 600 }}>
        {titel} ({eintraege.length})
      </summary>
      <ul style={{ margin: '8px 0 0', paddingInlineStart: 20 }}>
        {eintraege.map((e, i) => (
          <li key={i}>{zeile(e)}</li>
        ))}
      </ul>
    </details>
  );
}

function preisAenderung(e) {
  return e.preisAltCent === e.preisNeuCent
    ? 'Angaben geändert'
    : `${euro(e.preisAltCent)} → ${euro(e.preisNeuCent)}`;
}

// Zwei Schritte: hochladen zeigt nur, was sich ändern würde. Geschrieben wird
// erst mit "Übernehmen", dafür geht dieselbe Datei noch einmal an das Backend.
function ErsatzteilImport({ token }) {
  const [datei, setDatei] = useState();
  const [vorschau, setVorschau] = useState();
  const [laedt, setLaedt] = useState(false);

  function schliessen() {
    setVorschau(undefined);
    setDatei(undefined);
  }
  useCloseOnBack(Boolean(vorschau), schliessen);

  function sende(file, nurVorschau) {
    const daten = new FormData();
    daten.append('datei', file);
    return doPostRequestAuth(`ersatzteile/import${nurVorschau ? '?vorschau=true' : ''}`, daten, token);
  }

  function handleDatei(file) {
    setLaedt(true);
    sende(file, true)
      .then((res) => {
        setDatei(file);
        setVorschau(res.data);
      })
      .catch((error) => myToastError(fehlertext(error, 'Die Datei konnte nicht gelesen werden.')))
      .finally(() => setLaedt(false));
    // antd soll nicht selbst hochladen.
    return false;
  }

  function handleUebernehmen() {
    setLaedt(true);
    sende(datei, false)
      .then(() => {
        myToastSuccess('Ersatzteile aktualisiert');
        schliessen();
      })
      .catch((error) => myToastError(fehlertext(error, 'Übernehmen fehlgeschlagen, es wurde nichts geändert.')))
      .finally(() => setLaedt(false));
  }

  const aenderungen = vorschau
    ? vorschau.neu.length + vorschau.geaendert.length + vorschau.reaktiviert.length + vorschau.entfallen.length
    : 0;
  const teilZeile = (t) => `${t.artikelNr} · ${t.bezeichnung} · ${euro(t.preisCent)}`;

  return (
    <>
      {/* Der Knopf im Upload bekommt sonst nur seine Textbreite. */}
      <Upload accept=".xlsx" showUploadList={false} beforeUpload={handleDatei} className="upload-block">
        <Button size="large" block icon={<UploadOutlined aria-hidden />} loading={laedt && !vorschau}>
          Ersatzteile aktualisieren (Excel)
        </Button>
      </Upload>

      <Modal
        title="Ersatzteile aktualisieren"
        open={Boolean(vorschau)}
        onCancel={schliessen}
        onOk={handleUebernehmen}
        okText="Übernehmen"
        cancelText="Abbrechen"
        okButtonProps={{ disabled: aenderungen === 0 }}
        confirmLoading={laedt}
      >
        {vorschau && (
          <>
            <Text type="secondary">{datei?.name}</Text>
            <p style={{ marginBottom: 0 }}>
              {aenderungen === 0
                ? `Keine Änderungen, alle ${vorschau.unveraendert} Artikel sind aktuell.`
                : `${vorschau.neu.length} neu, ${vorschau.geaendert.length} geändert, ${vorschau.reaktiviert.length} wieder da, ${vorschau.entfallen.length} entfallen, ${vorschau.unveraendert} unverändert.`}
            </p>
            {vorschau.fehler.length > 0 && (
              <Alert
                type="warning"
                showIcon
                style={{ marginTop: 12 }}
                title={`${vorschau.fehler.length} Zeilen werden übersprungen`}
                description={
                  <ul style={{ margin: 0, paddingInlineStart: 20 }}>
                    {vorschau.fehler.map((f, i) => (
                      <li key={i}>
                        Zeile {f.zeile}: {f.grund}
                      </li>
                    ))}
                  </ul>
                }
              />
            )}
            <Abschnitt
              titel="Geändert"
              eintraege={vorschau.geaendert}
              zeile={(e) => `${e.artikelNr} · ${e.bezeichnung} · ${preisAenderung(e)}`}
            />
            <Abschnitt titel="Neu" eintraege={vorschau.neu} zeile={teilZeile} />
            <Abschnitt titel="Wieder da" eintraege={vorschau.reaktiviert} zeile={teilZeile} />
            <Abschnitt titel="Entfallen (werden ausgeblendet)" eintraege={vorschau.entfallen} zeile={teilZeile} />
            {vorschau.geaendert.length > 0 && (
              <p style={{ marginBottom: 0 }}>
                <Text type="secondary">Neue Preise gelten auch für bereits erfasste Ersatzteile.</Text>
              </p>
            )}
          </>
        )}
      </Modal>
    </>
  );
}

export default ErsatzteilImport;
