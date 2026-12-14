import { describe, expect, it } from 'vitest'
import type { Item, Person } from '../../lib/api'
import { changedFields, rentalProblem } from './rules'

const person: Person = { id: 1, name: 'Alice', active: true, is_customer: false } as Person
const item = (over: Partial<Item> = {}): Item => ({
  id: 1, asset_tag: 'PV-001', name: 'Camera', sn: '', type: null, type_label: null,
  status: 'Rented', status_label: 'Rented', status_color: null, personnel_id: 1, personnel_name: 'Alice',
  sent_date: '2026-12-01', return_date: '2026-12-10', note: '', version: 1, archived: false,
  label_printed_at: null, created_at: '', updated_at: '', created_by: null, updated_by: null, ...over,
})

describe('rentalProblem dates', () => {
  it('rejects a return date before the sent date', () => {
    expect(rentalProblem(item(), { return_date: '2026-11-30' }, [person], false)).toBe('returnBeforeSent')
    expect(rentalProblem(item(), { sent_date: '2026-12-20' }, [person], false)).toBe('returnBeforeSent')
  })

  it('accepts ordered dates and leaves untouched dates alone', () => {
    expect(rentalProblem(item(), { return_date: '2026-12-01' }, [person], false)).toBeNull()
    // An older row with inverted dates can still get a new note.
    expect(rentalProblem(item({ return_date: '2026-11-01' }), { note: 'x' }, [person], false)).toBeNull()
  })
})

describe('changedFields', () => {
  it('keeps only fields the user changed', () => {
    const base = { status: 'Rented', personnel_id: 1, sent_date: '2026-12-01', return_date: '2026-12-10', note: '' }
    expect(changedFields(base, { ...base, note: 'new' })).toEqual({ note: 'new' })
    expect(changedFields(base, { status: 'Feasibility' })).toEqual({ status: 'Feasibility' })
    expect(changedFields(base, base)).toEqual({})
  })
})

describe('leaving Feasibility', () => {
  const returned = item({ status: 'Feasibility', personnel_id: 1, sent_date: '2026-01-01', return_date: '2026-02-01', note: 'old' })
  it('needs a renter chosen in this save', () => {
    expect(rentalProblem(returned, { status: 'Rented' }, [person], false)).toBe('renterRequired')
    expect(rentalProblem(returned, { status: 'Rented', personnel_id: 1 }, [person], false)).toBeNull()
  })
  it('ignores the previous rental dates', () => {
    expect(rentalProblem(returned, { status: 'Rented', personnel_id: 1, sent_date: '2026-12-14' }, [person], false)).toBeNull()
  })
})
