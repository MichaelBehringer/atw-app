import { Button, Card, DatePicker, Drawer, Empty, Form, InputNumber, Popconfirm, Select, Skeleton, Space, Table, Typography, theme } from 'antd';
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons';
import locale from 'antd/es/date-picker/locale/de_DE';
import dayjs from 'dayjs';
import { useEffect, useMemo, useRef, useState } from 'react';
import { doDeleteRequestAuth, doGetRequestAuth, doPostRequestAuth, doPutRequestAuth } from '../helper/RequestHelper';
import { myToastError, myToastSuccess } from '../helper/ToastHelper';
import { euro, fehlertext, passtZurSuche } from '../helper/ersatzteile';
import { isAdmin } from '../helper/helpFunctions';
import useCloseOnBack from '../hooks/useCloseOnBack';
import useIsMobile from '../hooks/useIsMobile';

const { Title } = Typography;
const DATE_FORMAT = 'DD.MM.YYYY';
const API_FORMAT = 'YYYY-MM-DD';

// Mit der Erfassung in der App gibt es Daten erst ab 2026.
const ERSTES_JAHR = 2026;

function jahresOptionen() {
  const jahre = [];
  for (let jahr = Math.max(new Date().getFullYear(), ERSTES_JAHR); jahr >= ERSTES_JAHR; jahr -= 1) {
    jahre.push({ value: jahr, label: String(jahr) });
  }
  return jahre;
}

function datumAnzeige(dateWork) {
  return dayjs(dateWork, API_FORMAT).format(DATE_FORMAT);
}

function Ersatzteile(props) {
  const { token } = theme.useToken();
  const isMobile = useIsMobile();
  const admin = isAdmin(props.loggedFunctionNo);

  const [users, setUsers] = useState([]);
  const [cities, setCities] = useState([]);
  const [teile, setTeile] = useState([]);
  const [stammdatenGeladen, setStammdatenGeladen] = useState(false);

  const [selectedUser, setSelectedUser] = useState(props.loggedPersNo);
  const [selectedCity, setSelectedCity] = useState();
  const [datum, setDatum] = useState(dayjs());
  const naechsteId = useRef(1);
  const [positionen, setPositionen] = useState([{ id: 0, teilNo: undefined, anzahl: 1 }]);
  const [saving, setSaving] = useState(false);

  const jahre = useMemo(() => jahresOptionen(), []);
  const [jahr, setJahr] = useState(jahre[0].value);
  const [eintraege, setEintraege] = useState([]);
  const [loading, setLoading] = useState(true);
  const [entwurf, setEntwurf] = useState();

  useCloseOnBack(Boolean(entwurf), () => setEntwurf(undefined));

  const userOptions = useMemo(
    () => users.map((u) => ({ value: u.persNo, label: `${u.firstname} ${u.lastname}` })),
    [users]
  );
  const cityOptions = useMemo(() => cities.map((c) => ({ value: c.cityNo, label: c.name })), [cities]);
  const teilOptions = useMemo(
    () => teile.map((t) => ({ value: t.teilNo, label: `${t.artikelNr} · ${t.bezeichnung}`, teil: t })),
    [teile]
  );
  const teilNachNo = useMemo(() => new Map(teile.map((t) => [t.teilNo, t])), [teile]);

  // Beim schnellen Jahreswechsel darf eine ältere Antwort die neuere nicht
  // überschreiben.
  const letzteAnfrage = useRef(0);
  function ladeEintraege(gewaehltesJahr) {
    const anfrage = ++letzteAnfrage.current;
    return doGetRequestAuth(`ersatzteilVerbrauch?year=${gewaehltesJahr}`, props.token)
      .then((res) => {
        if (anfrage === letzteAnfrage.current) setEintraege(res.data ?? []);
      })
      .catch(() => myToastError('Einträge konnten nicht geladen werden.'))
      .finally(() => {
        if (anfrage === letzteAnfrage.current) setLoading(false);
      });
  }

  useEffect(() => {
    Promise.all([
      doGetRequestAuth('pers', props.token),
      doGetRequestAuth('cities', props.token),
      doGetRequestAuth('ersatzteile', props.token),
    ])
      .then(([pers, staedte, katalog]) => {
        setUsers(pers.data ?? []);
        setCities(staedte.data ?? []);
        setTeile(katalog.data ?? []);
        setStammdatenGeladen(true);
      })
      .catch(() => myToastError('Ersatzteile konnten nicht geladen werden.'));
    ladeEintraege(jahr);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function wechsleJahr(neuesJahr) {
    setJahr(neuesJahr);
    setLoading(true);
    ladeEintraege(neuesJahr);
  }

  function aenderePosition(id, werte) {
    setPositionen((prev) => prev.map((p) => (p.id === id ? { ...p, ...werte } : p)));
  }

  function neuePosition() {
    setPositionen((prev) => [...prev, { id: naechsteId.current++, teilNo: undefined, anzahl: 1 }]);
  }

  const summe = positionen.reduce(
    (cent, p) => cent + (teilNachNo.get(p.teilNo)?.preisCent ?? 0) * (p.anzahl ?? 0),
    0
  );

  function handleSave() {
    if (!selectedUser || !selectedCity || !datum) {
      myToastError('Bitte Gerätewart, Feuerwehr und Datum wählen');
      return;
    }
    // Leere Zeilen stören nicht - eine angefangene ohne Anzahl schon.
    const gewaehlt = positionen.filter((p) => p.teilNo);
    if (gewaehlt.length === 0) {
      myToastError('Bitte mindestens ein Ersatzteil wählen');
      return;
    }
    if (gewaehlt.some((p) => !p.anzahl)) {
      myToastError('Bitte bei jedem Ersatzteil die Anzahl angeben');
      return;
    }

    setSaving(true);
    doPutRequestAuth(
      'ersatzteilVerbrauch',
      {
        user: selectedUser,
        city: selectedCity,
        dateWork: datum.format(API_FORMAT),
        positionen: gewaehlt.map(({ teilNo, anzahl }) => ({ teilNo, anzahl })),
      },
      props.token
    )
      .then(() => {
        myToastSuccess('Speichern erfolgreich');
        setSelectedCity(undefined);
        setPositionen([{ id: naechsteId.current++, teilNo: undefined, anzahl: 1 }]);
        return ladeEintraege(jahr);
      })
      .catch((error) => myToastError(fehlertext(error, 'Fehler beim Speichern')))
      .finally(() => setSaving(false));
  }

  function handleUpdate() {
    if (!entwurf.cityNo || !entwurf.anzahl) {
      myToastError('Bitte Feuerwehr und Anzahl angeben');
      return;
    }
    setSaving(true);
    doPostRequestAuth(
      'ersatzteilVerbrauch',
      { verbrauchNo: entwurf.verbrauchNo, city: entwurf.cityNo, dateWork: entwurf.dateWork, anzahl: entwurf.anzahl },
      props.token
    )
      .then(() => {
        myToastSuccess('Änderung gespeichert');
        setEntwurf(undefined);
        return ladeEintraege(jahr);
      })
      .catch((error) => myToastError(fehlertext(error, 'Fehler beim Speichern')))
      .finally(() => setSaving(false));
  }

  function handleDelete() {
    setSaving(true);
    doDeleteRequestAuth('ersatzteilVerbrauch', { verbrauchNo: entwurf.verbrauchNo }, props.token)
      .then(() => {
        myToastSuccess('Eintrag gelöscht');
        setEntwurf(undefined);
        return ladeEintraege(jahr);
      })
      .catch((error) => myToastError(fehlertext(error, 'Fehler beim Löschen')))
      .finally(() => setSaving(false));
  }

  const darfBearbeiten = (row) => admin || row.persNo === props.loggedPersNo;

  // Eine gelöschte Feuerwehr fehlt in der Auswahl. Ohne diesen Zusatz stünde
  // beim Bearbeiten nur ihre Nummer im Feld.
  const entwurfCityOptions =
    entwurf && !cityOptions.some((c) => c.value === entwurf.cityNo)
      ? [...cityOptions, { value: entwurf.cityNo, label: entwurf.city }]
      : cityOptions;

  const columns = [
    { title: 'Datum', dataIndex: 'dateWork', key: 'dateWork', width: 110, render: datumAnzeige },
    { title: 'Feuerwehr', dataIndex: 'city', key: 'city' },
    {
      title: 'Ersatzteil',
      key: 'teil',
      render: (_, row) => (
        <>
          {row.bezeichnung}
          <div style={{ color: token.colorTextSecondary, fontSize: 13 }}>
            {row.artikelNr} · {row.hersteller}
          </div>
        </>
      ),
    },
    { title: 'Anzahl', dataIndex: 'anzahl', key: 'anzahl', width: 80, align: 'right' },
    { title: 'Betrag netto', key: 'betrag', width: 120, align: 'right', render: (_, row) => euro(row.anzahl * row.preisCent) },
    { title: 'Gerätewart', dataIndex: 'name', key: 'name' },
    {
      title: '',
      key: 'action',
      width: 130,
      render: (_, row) => (darfBearbeiten(row) ? <Button onClick={() => setEntwurf({ ...row })}>Bearbeiten</Button> : null),
    },
  ];

  let liste;
  if (loading) {
    liste = <Skeleton active paragraph={{ rows: 4 }} />;
  } else if (eintraege.length === 0) {
    liste = <Empty description={`Keine Ersatzteile für ${jahr} erfasst`} />;
  } else if (isMobile) {
    liste = (
      <Space direction="vertical" size={12} style={{ display: 'flex' }}>
        {eintraege.map((row) => (
          <Card key={row.verbrauchNo} size="small">
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8, alignItems: 'baseline' }}>
              <strong style={{ fontSize: 17 }}>{row.city}</strong>
              <span style={{ color: token.colorTextSecondary, whiteSpace: 'nowrap' }}>{datumAnzeige(row.dateWork)}</span>
            </div>
            <div style={{ marginTop: 6 }}>
              {row.anzahl}× {row.bezeichnung}
            </div>
            <div style={{ color: token.colorTextSecondary, marginTop: 2 }}>
              {row.artikelNr} · {row.name}
            </div>
            <div style={{ marginTop: 6, fontWeight: 600 }}>{euro(row.anzahl * row.preisCent)} netto</div>
            {darfBearbeiten(row) && (
              <Button block style={{ marginTop: 12 }} onClick={() => setEntwurf({ ...row })}>
                Bearbeiten
              </Button>
            )}
          </Card>
        ))}
      </Space>
    );
  } else {
    liste = <Table rowKey="verbrauchNo" dataSource={eintraege} columns={columns} scroll={{ x: 900 }} />;
  }

  return (
    <>
      <Form layout="vertical">
        <Form.Item label="Atemschutzgerätewart" required>
          <Select
            showSearch
            aria-label="Atemschutzgerätewart"
            optionFilterProp="label"
            disabled={!admin}
            // Bis die Namen geladen sind, stünde sonst die nackte Nummer da.
            value={users.length > 0 ? selectedUser : undefined}
            options={userOptions}
            onChange={setSelectedUser}
            placeholder="Atemschutzgerätewart"
          />
        </Form.Item>
        <div style={{ display: 'flex', flexDirection: isMobile ? 'column' : 'row', gap: isMobile ? 0 : 12 }}>
          <Form.Item label="Feuerwehr" style={{ flex: 1 }} required>
            <Select
              showSearch
              aria-label="Feuerwehr"
              optionFilterProp="label"
              value={selectedCity}
              options={cityOptions}
              onChange={setSelectedCity}
              placeholder="Feuerwehr"
            />
          </Form.Item>
          <Form.Item label="Datum" style={{ flex: 1 }} required>
            <DatePicker
              aria-label="Datum"
              locale={locale}
              format={DATE_FORMAT}
              value={datum}
              onChange={setDatum}
              allowClear={false}
              inputReadOnly
              placement="bottomLeft"
              style={{ width: '100%' }}
            />
          </Form.Item>
        </div>

        {stammdatenGeladen && teile.length === 0 && (
          <Empty
            style={{ marginBottom: 16 }}
            description="Noch keine Ersatzteile vorhanden. Ein Admin kann die Excel unter Verwaltung hochladen."
          />
        )}

        {positionen.map((p, i) => {
          const teil = teilNachNo.get(p.teilNo);
          return (
            <Card key={p.id} size="small" style={{ marginBottom: 12 }}>
              <Form.Item label={`Ersatzteil ${i + 1}`} style={{ marginBottom: 8 }}>
                <Select
                  showSearch
                  aria-label={`Ersatzteil ${i + 1}`}
                  placeholder="Bezeichnung oder Artikelnummer"
                  value={p.teilNo}
                  options={teilOptions}
                  filterOption={(eingabe, option) => passtZurSuche(eingabe, option.teil)}
                  onChange={(teilNo) => aenderePosition(p.id, { teilNo })}
                  notFoundContent="Kein Ersatzteil gefunden"
                  optionRender={(option) => {
                    const t = option.data.teil;
                    return (
                      <div style={{ whiteSpace: 'normal' }}>
                        {t.bezeichnung}
                        <div style={{ color: token.colorTextSecondary, fontSize: 13 }}>
                          {t.artikelNr} · {t.hersteller} · {euro(t.preisCent)}
                        </div>
                      </div>
                    );
                  }}
                />
              </Form.Item>
              {teil && (
                <div style={{ color: token.colorTextSecondary, fontSize: 13, marginBottom: 8 }}>
                  {teil.hersteller} · {euro(teil.preisCent)} netto je Stück
                  {teil.pe && ` · Packungseinheit ${teil.pe}`}
                </div>
              )}
              <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                <span>Anzahl</span>
                <InputNumber
                  aria-label={`Anzahl ${i + 1}`}
                  value={p.anzahl}
                  onChange={(anzahl) => aenderePosition(p.id, { anzahl })}
                  min={1}
                  max={9999}
                  precision={0}
                  inputMode="numeric"
                  style={{ width: 110 }}
                />
                <span style={{ flex: 1, textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>
                  {teil ? euro(teil.preisCent * (p.anzahl ?? 0)) : ''}
                </span>
                {positionen.length > 1 && (
                  <Button
                    danger
                    icon={<DeleteOutlined aria-hidden />}
                    aria-label={`Ersatzteil ${i + 1} entfernen`}
                    onClick={() => setPositionen((prev) => prev.filter((x) => x.id !== p.id))}
                  />
                )}
              </div>
            </Card>
          );
        })}
        <Button block icon={<PlusOutlined aria-hidden />} onClick={neuePosition}>
          Weiteres Ersatzteil
        </Button>
      </Form>

      <div style={{ display: 'flex', alignItems: 'center', gap: 12, margin: '16px 0 32px' }}>
        <span style={{ flex: 1 }}>
          Summe <strong>{euro(summe)}</strong> netto
        </span>
        <Button type="primary" size="large" style={{ flex: 1 }} loading={saving} onClick={handleSave}>
          Speichern
        </Button>
      </div>

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, marginBottom: 12 }}>
        <Title level={5} style={{ margin: 0 }}>Erfasste Ersatzteile</Title>
        <Select aria-label="Jahr" value={jahr} options={jahre} onChange={wechsleJahr} style={{ width: 100 }} />
      </div>
      {liste}

      <Drawer
        open={Boolean(entwurf)}
        onClose={() => setEntwurf(undefined)}
        placement="bottom"
        height={isMobile ? '100dvh' : '85%'}
        title={entwurf?.bezeichnung ?? ''}
        footer={
          <div style={{ display: 'flex', gap: 12, paddingBottom: 'var(--safe-bottom)' }}>
            <Popconfirm
              title="Eintrag löschen?"
              description="Das lässt sich nicht rückgängig machen."
              okText="Löschen"
              okButtonProps={{ danger: true }}
              cancelText="Abbrechen"
              onConfirm={handleDelete}
            >
              <Button danger size="large">Löschen</Button>
            </Popconfirm>
            <Button type="primary" size="large" style={{ flex: 1 }} loading={saving} onClick={handleUpdate}>
              Änderung speichern
            </Button>
          </div>
        }
      >
        {entwurf && (
          <Form layout="vertical">
            <p style={{ marginTop: 0, color: token.colorTextSecondary }}>
              {entwurf.artikelNr} · {entwurf.hersteller} · {euro(entwurf.preisCent)} netto je Stück
            </p>
            <Form.Item label="Feuerwehr">
              <Select
                showSearch
                aria-label="Feuerwehr des Eintrags"
                optionFilterProp="label"
                value={entwurf.cityNo}
                options={entwurfCityOptions}
                onChange={(cityNo) => setEntwurf({ ...entwurf, cityNo })}
              />
            </Form.Item>
            <Form.Item label="Datum">
              <DatePicker
                locale={locale}
                format={DATE_FORMAT}
                value={dayjs(entwurf.dateWork, API_FORMAT)}
                onChange={(d) => setEntwurf({ ...entwurf, dateWork: d.format(API_FORMAT) })}
                allowClear={false}
                inputReadOnly
                placement="bottomLeft"
                style={{ width: '100%' }}
              />
            </Form.Item>
            <Form.Item label="Anzahl">
              <InputNumber
                aria-label="Anzahl des Eintrags"
                value={entwurf.anzahl}
                onChange={(anzahl) => setEntwurf({ ...entwurf, anzahl })}
                min={1}
                max={9999}
                precision={0}
                inputMode="numeric"
                style={{ width: '100%' }}
              />
            </Form.Item>
          </Form>
        )}
      </Drawer>
    </>
  );
}

export default Ersatzteile;
