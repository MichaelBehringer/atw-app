import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import dayjs from 'dayjs'
import AppProviders from '../AppProviders'

const anfrage = vi.fn()
const DATEN = {
  pers: [
    { persNo: 7, firstname: 'Max', lastname: 'Muster', cityNo: 1 },
    { persNo: 8, firstname: 'Erika', lastname: 'Beispiel', cityNo: 1 },
  ],
  cities: [{ cityNo: 1, name: 'Wemding' }, { cityNo: 2, name: 'Amerbach' }],
  ersatzteile: [
    { teilNo: 11, artikelNr: '3339440', hersteller: 'Dräger', bezeichnung: 'O-Ring (LA)', pe: '', preisCent: 40 },
    { teilNo: 12, artikelNr: 'D2055708', hersteller: 'MSA Auer', bezeichnung: 'Sprechmembrankapsel', pe: '2', preisCent: 1065 },
  ],
}
const VERBRAUCH = [
  { verbrauchNo: 1, teilNo: 11, artikelNr: '3339440', hersteller: 'Dräger', bezeichnung: 'O-Ring (LA)', preisCent: 40, cityNo: 2, city: 'Amerbach', persNo: 7, name: 'Max Muster', dateWork: '2026-12-01', anzahl: 3 },
  { verbrauchNo: 2, teilNo: 12, artikelNr: 'D2055708', hersteller: 'MSA Auer', bezeichnung: 'Sprechmembrankapsel', preisCent: 1065, cityNo: 2, city: 'Amerbach', persNo: 8, name: 'Erika Beispiel', dateWork: '2026-12-01', anzahl: 1 },
]

vi.mock('../helper/RequestHelper', () => ({
  doGetRequestAuth: (path) =>
    Promise.resolve({ data: path.startsWith('ersatzteilVerbrauch') ? VERBRAUCH : DATEN[path] }),
  doPutRequestAuth: (...args) => anfrage('PUT', ...args),
  doPostRequestAuth: (...args) => anfrage('POST', ...args),
  doDeleteRequestAuth: (...args) => anfrage('DELETE', ...args),
}))

const { default: Ersatzteile } = await import('./Ersatzteile')

function renderSeite(functionNo = 1) {
  return render(
    <AppProviders>
      <Ersatzteile token="t" loggedPersNo={7} loggedFunctionNo={functionNo} />
    </AppProviders>,
  )
}

async function teilWaehlen(user, nr, eingabe, treffer) {
  await user.type(screen.getByRole('combobox', { name: `Ersatzteil ${nr}` }), eingabe)
  await user.click(await screen.findByTitle(treffer))
}

describe('Ersatzteile', () => {
  beforeEach(() => {
    anfrage.mockReset()
    anfrage.mockResolvedValue({ status: 200 })
  })

  it('findet Teile über Artikelnummer und Bezeichnung und speichert die Anzahl', async () => {
    const user = userEvent.setup()
    renderSeite()
    await screen.findAllByRole('button', { name: 'Bearbeiten' })

    await user.click(screen.getByRole('combobox', { name: 'Feuerwehr' }))
    await user.click(await screen.findByTitle('Amerbach'))
    await teilWaehlen(user, 1, '2055708', 'D2055708 · Sprechmembrankapsel')
    await user.click(screen.getByRole('button', { name: 'Weiteres Ersatzteil' }))
    await teilWaehlen(user, 2, 'o-ring', '3339440 · O-Ring (LA)')
    const anzahl = screen.getByRole('spinbutton', { name: 'Anzahl 2' })
    await user.clear(anzahl)
    await user.type(anzahl, '5')
    await user.click(screen.getByRole('button', { name: 'Speichern' }))

    expect(anfrage).toHaveBeenCalledWith(
      'PUT',
      'ersatzteilVerbrauch',
      {
        user: 7,
        city: 2,
        dateWork: dayjs().format('YYYY-MM-DD'),
        positionen: [{ teilNo: 12, anzahl: 1 }, { teilNo: 11, anzahl: 5 }],
      },
      't',
    )
  }, 20000)

  it('verlangt eine Feuerwehr', async () => {
    const user = userEvent.setup()
    renderSeite()
    await screen.findAllByRole('button', { name: 'Bearbeiten' })
    await user.click(screen.getByRole('button', { name: 'Speichern' }))
    expect(anfrage).not.toHaveBeenCalled()
  })

  it('lässt Gerätewarte nur eigene Einträge bearbeiten, Admins alle', async () => {
    const { unmount } = renderSeite(1)
    expect(await screen.findAllByRole('button', { name: 'Bearbeiten' })).toHaveLength(1)
    unmount()
    renderSeite(2)
    expect(await screen.findAllByRole('button', { name: 'Bearbeiten' })).toHaveLength(2)
  })

  it('speichert eine geänderte Anzahl', async () => {
    const user = userEvent.setup()
    renderSeite()
    await user.click(await screen.findByRole('button', { name: 'Bearbeiten' }))
    const anzahl = await screen.findByRole('spinbutton', { name: 'Anzahl des Eintrags' })
    await user.clear(anzahl)
    await user.type(anzahl, '4')
    await user.click(screen.getByRole('button', { name: 'Änderung speichern' }))
    expect(anfrage).toHaveBeenCalledWith(
      'POST', 'ersatzteilVerbrauch', { verbrauchNo: 1, city: 2, dateWork: '2026-12-01', anzahl: 4 }, 't',
    )
  })
})
