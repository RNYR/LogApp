import type { BulkPatch, Item, Person } from '../../lib/api'
export const isFeasibility = (value: string | null | undefined) => value?.toLowerCase() === 'feasibility'
export function rentalProblem(item: Item, patch: BulkPatch, people: Person[], admin: boolean): string | null {
 const status = patch.status ?? item.status
 if (!status) return 'statusRequired'
 if (isFeasibility(status)) return !isFeasibility(item.status) && !admin ? 'adminReturn' : null
 // Mirrors the server: checked only when this save sets a date.
 if (patch.sent_date || patch.return_date) {
  const sent = patch.sent_date === undefined ? item.sent_date : patch.sent_date
  const back = patch.return_date === undefined ? item.return_date : patch.return_date
  if (sent && back && back < sent) return 'returnBeforeSent'
 }
 const id = patch.personnel_id ?? item.personnel_id
 if (!id) return 'renterRequired'
 const person = people.find(p => p.id === id)
 if (!person || (!person.active && (id !== item.personnel_id || isFeasibility(item.status)))) return 'inactivePerson'
 if (person.is_customer && !(patch.note ?? item.note).trim()) return 'customerRequired'
 return null
}
