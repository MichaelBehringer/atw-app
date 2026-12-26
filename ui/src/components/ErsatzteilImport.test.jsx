import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import AppProviders from '../AppProviders'

const post = vi.fn()
vi.mock('../helper/RequestHelper', () => ({ doPostRequestAuth: (...args) => post(...args) }))

const { default: ErsatzteilImport } = await import('./ErsatzteilImport')

const LEER = { neu: [], geaendert: [], reaktiviert: [], entfallen: [], unveraendert: 68, fehler: [] }

async function hochladen() {
  const user = userEvent.setup()
  const { container } = render(<AppProviders><ErsatzteilImport token="t" /></AppProviders>)
  const datei = new File(['x'], 'teile.xlsx')
  await user.upload(container.querySelector('input[type=file]'), datei)
  return { user, datei }
}

describe('ErsatzteilImport', () => {
  beforeEach(() => {
    post.mockReset()
  })

  it('zeigt erst die Vorschau und schreibt erst mit Übernehmen', async () => {
    post.mockResolvedValue({
      data: {
        ...LEER,
        geaendert: [{ artikelNr: 'A1', bezeichnung: 'Ventil', preisAltCent: 100, preisNeuCent: 250 }],
        fehler: [{ zeile: 9, grund: 'Artikelnummer fehlt' }],
      },
    })
    const { user, datei } = await hochladen()

    expect(await screen.findByText(/1,00.€ → 2,50.€/)).toBeInTheDocument()
    expect(screen.getByText(/Zeile 9: Artikelnummer fehlt/)).toBeInTheDocument()
    expect(post).toHaveBeenCalledTimes(1)
    expect(post.mock.calls[0][0]).toBe('ersatzteile/import?vorschau=true')

    await user.click(screen.getByRole('button', { name: 'Übernehmen' }))
    expect(post).toHaveBeenCalledTimes(2)
    expect(post.mock.calls[1][0]).toBe('ersatzteile/import')
    expect(post.mock.calls[1][1].get('datei').name).toBe(datei.name)
  })

  it('sperrt Übernehmen ohne Änderungen', async () => {
    post.mockResolvedValue({ data: LEER })
    await hochladen()
    expect(await screen.findByText(/alle 68 Artikel sind aktuell/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Übernehmen' })).toBeDisabled()
  })

  it('zeigt den Grund bei einer falschen Datei', async () => {
    post.mockRejectedValue({ response: { status: 400, data: { reason: 'Das Tabellenblatt "Preise" fehlt.' } } })
    await hochladen()
    expect(await screen.findByText('Das Tabellenblatt "Preise" fehlt.')).toBeInTheDocument()
  })
})
