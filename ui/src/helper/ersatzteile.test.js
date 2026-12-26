import { describe, expect, it } from 'vitest'
import { euro, fehlertext, passtZurSuche } from './ersatzteile'

const TEIL = { artikelNr: '3339440', bezeichnung: 'O-Ring (LA)', hersteller: 'Dräger' }

describe('passtZurSuche', () => {
  it('findet über Artikelnummer, auch teilweise', () => {
    expect(passtZurSuche('3339440', TEIL)).toBe(true)
    expect(passtZurSuche('9440', TEIL)).toBe(true)
  })

  it('findet über die Bezeichnung, Wortreihenfolge und Schreibung egal', () => {
    expect(passtZurSuche('o-ring', TEIL)).toBe(true)
    expect(passtZurSuche('DRÄGER ring', TEIL)).toBe(true)
  })

  it('verlangt alle Wörter', () => {
    expect(passtZurSuche('o-ring msa', TEIL)).toBe(false)
  })
})

describe('euro', () => {
  it('formatiert Cent deutsch', () => {
    // Intl trennt das Eurozeichen mit einem geschützten Leerzeichen.
    expect(euro(123450).replace(/\s/g, ' ')).toBe('1.234,50 €')
  })
})

describe('fehlertext', () => {
  it('zeigt den Grund des Backends, sonst den Standard', () => {
    expect(fehlertext({ response: { data: { reason: 'Blatt fehlt' } } }, 'x')).toBe('Blatt fehlt')
    expect(fehlertext(new Error('Network Error'), 'x')).toBe('x')
    expect(fehlertext({ response: { status: 413, data: '<html>' } }, 'x')).toBe('Die Datei ist zu groß.')
  })
})
