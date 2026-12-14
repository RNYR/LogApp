import type { BulkPatch, Item, Person } from '../../lib/api'
export const isFeasibility = (value: string | null | undefined) => value?.toLowerCase() === 'feasibility'

/** Fields a draft changed compared with the item values it started from. */
export function changedFields(base: BulkPatch, value: BulkPatch): BulkPatch {
 const out: BulkPatch = {}
 for (const key of Object.keys(value) as (keyof BulkPatch)[]) {
  if (value[key] !== base[key]) (out as Record<string, unknown>)[key] = value[key]
 }
 return out
}

export function rentalProblem(item: Item, patch: BulkPatch, people: Person[], admin: boolean): string | null {
 const status = patch.status ?? item.status
 if (!status) return 'statusRequired'
 if (isFeasibility(status)) return !isFeasibility(item.status) && !admin ? 'adminReturn' : null
 // Leaving Feasibility starts a new rental: the server clears the previous
 // renter, dates and note, so only what this save sets counts.
 const current = isFeasibility(item.status)
  ? { personnel_id: null, sent_date: null, return_date: null, note: '' }
  : { personnel_id: item.personnel_id ?? null, sent_date: item.sent_date, return_date: item.return_date, note: item.note }
 // Mirrors the server: checked only when this save sets a date.
 if (patch.sent_date || patch.return_date) {
  const sent = patch.sent_date === undefined ? current.sent_date : patch.sent_date
  const back = patch.return_date === undefined ? current.return_date : patch.return_date
  if (sent && back && back < sent) return 'returnBeforeSent'
 }
 const id = patch.personnel_id ?? current.personnel_id
 if (!id) return 'renterRequired'
 const person = people.find(p => p.id === id)
 if (!person || (!person.active && (id !== item.personnel_id || isFeasibility(item.status)))) return 'inactivePerson'
 if (person.is_customer && !(patch.note ?? current.note).trim()) return 'customerRequired'
 return null
}
