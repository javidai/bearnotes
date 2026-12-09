export const readStorageJSON = (key, fallback) => {
  try {
    const raw = localStorage.getItem(key)
    if (raw === null || raw === undefined) return fallback
    return JSON.parse(raw)
  } catch (_) {
    return fallback
  }
}

export const writeStorageJSON = (key, value) => {
  try {
    localStorage.setItem(key, JSON.stringify(value))
  } catch (_) {}
}

export const moveArrayItem = (arr, fromIdx, toIdx) => {
  if (!Array.isArray(arr)) return false
  if (fromIdx < 0 || fromIdx >= arr.length) return false
  if (toIdx < 0 || toIdx >= arr.length || fromIdx === toIdx) return false
  const [moved] = arr.splice(fromIdx, 1)
  arr.splice(toIdx, 0, moved)
  return true
}

export const isBeforeElementCenter = (el, clientY) => {
  if (!el || typeof clientY !== 'number') return true
  const rect = el.getBoundingClientRect()
  return clientY < rect.top + rect.height / 2
}

export const resolveInsertIndex = (fromIdx, targetIdx, before, length) => {
  if (length <= 0) return -1
  let insertIdx = targetIdx
  if (!before) insertIdx += 1
  if (fromIdx < insertIdx) insertIdx -= 1
  return Math.max(0, Math.min(length - 1, insertIdx))
}

export const resolveTemplatePlaceholders = (content, { date = '', time = '', space = '' } = {}) => {
  return String(content || '')
    .replace(/\{\{\s*fecha\s*\}\}/gi, date)
    .replace(/\{\{\s*hora\s*\}\}/gi, time)
    .replace(/\{\{\s*espacio\s*\}\}/gi, space)
}

export const formatDateDDMMYYYY = (val) => {
  if (!val) return ''
  const s = String(val).trim()
  const isoMatch = s.match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (isoMatch) return `${isoMatch[3]}/${isoMatch[2]}/${isoMatch[1]}`
  const dmyMatch = s.match(/^(\d{2})\/(\d{2})\/(\d{4})$/)
  if (dmyMatch) return s
  return s
}

export const dateToISOInput = (val) => {
  if (!val) return ''
  const s = String(val).trim()
  const isoMatch = s.match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (isoMatch) return `${isoMatch[1]}-${isoMatch[2]}-${isoMatch[3]}`
  const dmyMatch = s.match(/^(\d{2})\/(\d{2})\/(\d{4})$/)
  if (dmyMatch) return `${dmyMatch[3]}-${dmyMatch[2]}-${dmyMatch[1]}`
  return ''
}

export const dateSortKey = (val) => {
  if (!val) return null
  const s = String(val).trim()
  const dmy = s.match(/^(\d{2})\/(\d{2})\/(\d{4})$/)
  if (dmy) return Number(`${dmy[3]}${dmy[2]}${dmy[1]}`)
  const iso = s.match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (iso) return Number(`${iso[1]}${iso[2]}${iso[3]}`)
  return null
}

export const compareDatesChronologically = (aVal, bVal, direction = 'asc') => {
  const ka = dateSortKey(aVal)
  const kb = dateSortKey(bVal)
  if (ka === null && kb === null) return 0
  if (ka === null) return 1
  if (kb === null) return -1
  return direction === 'desc' ? kb - ka : ka - kb
}
