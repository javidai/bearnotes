<script setup>
import {
  readStorageJSON,
  writeStorageJSON,
  moveArrayItem,
  isBeforeElementCenter,
  resolveInsertIndex,
  resolveTemplatePlaceholders,
  formatDateDDMMYYYY,
  dateToISOInput,
  compareDatesChronologically
} from './utils/bearHelpers'
import { ref, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import { marked } from 'marked'

marked.setOptions({ breaks: true, gfm: true })

const spaces = ref([])
const activeSpaceId = ref('9')
const pages = ref([])
const defaultQuickTemplates = [
  {
    id: 'tpl-deploy',
    icon: '🐳',
    label: 'Checklist despliegue',
    status: 'todo',
    content: '# Checklist de despliegue\n\n- [ ] Revisar puertos y volúmenes\n- [ ] Levantar contenedor\n- [ ] Verificar logs y salud\n\n#homelab'
  },
  {
    id: 'tpl-session',
    icon: '📝',
    label: 'Nota de sesión',
    status: 'doing',
    content: '# Nota de sesión\n\n- Contexto:\n- Cambios realizados:\n- Pendientes:\n\n#notas'
  }
]

const cloneTemplates = (list) => (Array.isArray(list) ? list.map(t => ({ ...t })) : [])

const loadSavedBaseTemplates = () => {
  const parsed = readStorageJSON('bn_base_quick_templates', null)
  return Array.isArray(parsed) ? cloneTemplates(parsed) : cloneTemplates(defaultQuickTemplates)
}

const baseQuickTemplates = ref(loadSavedBaseTemplates())
const tplScope = ref('quick') // 'quick' | 'base'
const tplFormAlsoInBase = ref(false)

const loadSavedQuickTemplates = () => {
  const parsed = readStorageJSON('bn_quick_templates', null)
  return Array.isArray(parsed) ? cloneTemplates(parsed) : cloneTemplates(baseQuickTemplates.value)
}

const quickTemplates = ref(loadSavedQuickTemplates())

let _tplSaving = false
let _tplDirty = false
const _tplSig = (qList, bList) => JSON.stringify({
  q: Array.isArray(qList) ? qList : [],
  b: Array.isArray(bList) ? bList : []
})
let _tplLastServerSig = ''

const pushTemplatesToServer = async () => {
  if (_tplSaving) {
    _tplDirty = true
    return
  }
  _tplSaving = true
  _tplDirty = false
  try {
    const qSnap = cloneTemplates(quickTemplates.value)
    const bSnap = cloneTemplates(baseQuickTemplates.value)
    const sig = _tplSig(qSnap, bSnap)
    await api('/api/templates', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ quick: qSnap, base: bSnap })
    })
    _tplLastServerSig = sig
  } catch (e) {
    console.warn('Error sincronizando plantillas al servidor:', e)
  } finally {
    _tplSaving = false
    if (_tplDirty) {
      pushTemplatesToServer()
    }
  }
}

const pullTemplatesFromServer = async (force = false) => {
  if (_tplSaving || _tplDirty) return
  try {
    const res = await api('/api/templates')
    const remoteQuick = res?.has_quick && Array.isArray(res?.quick) ? cloneTemplates(res.quick) : null
    const remoteBase = res?.has_base && Array.isArray(res?.base) ? cloneTemplates(res.base) : null

    if (!remoteQuick && !remoteBase) {
      if (force) await pushTemplatesToServer()
      return
    }

    const nextBase = remoteBase !== null ? remoteBase : cloneTemplates(baseQuickTemplates.value)
    const nextQuick = remoteQuick !== null ? remoteQuick : cloneTemplates(nextBase)
    const remoteSig = _tplSig(nextQuick, nextBase)
    const currentSig = _tplSig(quickTemplates.value, baseQuickTemplates.value)
    if (!force && remoteSig === _tplLastServerSig && remoteSig === currentSig) return

    _tplLastServerSig = remoteSig
    if (remoteBase !== null) {
      baseQuickTemplates.value = nextBase
      writeStorageJSON('bn_base_quick_templates', nextBase)
    }
    if (remoteQuick !== null || remoteBase !== null) {
      quickTemplates.value = nextQuick
      writeStorageJSON('bn_quick_templates', nextQuick)
    }
  } catch (e) {
    console.warn('Error obteniendo plantillas del servidor:', e)
  }
}

const persistAllTemplates = () => {
  try {
    writeStorageJSON('bn_quick_templates', quickTemplates.value)
    writeStorageJSON('bn_base_quick_templates', baseQuickTemplates.value)
  } catch {}
  pushTemplatesToServer()
}

watch([quickTemplates, baseQuickTemplates], () => {
  const sig = _tplSig(quickTemplates.value, baseQuickTemplates.value)
  try {
    writeStorageJSON('bn_quick_templates', quickTemplates.value)
    writeStorageJSON('bn_base_quick_templates', baseQuickTemplates.value)
  } catch {}
  if (sig !== _tplLastServerSig) {
    pushTemplatesToServer()
  }
}, { deep: true })

const showTemplateManager = ref(false)
const editingTemplateId = ref('new')
const quickTemplateIcons = ['📄', '🐳', '📝', '✅', '🚀', '🛠️', '📋', '🔒', '📌', '⚡', '🧪', '📦']
const tplFormIcon = ref('📄')
const tplFormLabel = ref('')
const tplFormStatus = ref('todo')
const tplFormContent = ref('')

/* Chivato de depuración (descomentar si hace falta en el futuro):
const dragDebugMsg = ref('DBG: listo')
const logDragDebug = (evName, detail = '') => {
  try {
    const sp = draggingSpaceId?.value ?? '-'
    const spOver = dragOverSpaceId?.value ?? '-'
    const pg = draggingPageId?.value ?? '-'
    const pgTgt = dragTargetPageId?.value ?? '-'
    const pgSp = dragTargetSpaceId?.value ?? '-'
    const kb = draggingKanbanId?.value ?? '-'
    const kbCol = dragOverKanbanCol?.value ?? '-'
    const kbCard = dragOverKanbanCardId?.value ?? '-'
    const tpl = draggedTemplateIdx?.value ?? '-'
    const tplOver = dragOverTemplateIdx?.value ?? '-'
    dragDebugMsg.value = `[${evName}] ${detail} | sp:${sp}->${spOver} pg:${pg}->p${pgTgt}/s${pgSp} kb:${kb}@${kbCol}/c${kbCard} tpl:${tpl}->${tplOver}`
  } catch {}
}
*/
const logDragDebug = () => {}

const draggedTemplateIdx = ref(null)
const dragOverTemplateIdx = ref(null)
const dragOverTemplateBefore = ref(true)
let tplPointerActive = false
let tplPointerFromIdx = null

const applyTemplateReorder = (fromIdx, toIdx, before) => {
  if (fromIdx === null || fromIdx < 0 || fromIdx >= quickTemplates.value.length) return
  if (toIdx === null || toIdx < 0 || toIdx >= quickTemplates.value.length) return
  let insertIdx = toIdx
  if (!before) insertIdx += 1
  if (fromIdx < insertIdx) insertIdx -= 1
  insertIdx = Math.max(0, Math.min(quickTemplates.value.length - 1, insertIdx))
  const nextList = [...quickTemplates.value]
  if (moveArrayItem(nextList, fromIdx, insertIdx)) {
    quickTemplates.value = nextList
    saveQuickTemplatesStorage()
  }
}

const cleanupTemplatePointer = () => {
  tplPointerActive = false
  tplPointerFromIdx = null
  hideDragGhost()
  draggedTemplateIdx.value = null
  dragOverTemplateIdx.value = null
  dragOverTemplateBefore.value = true
  window.removeEventListener('pointermove', onTemplatePointerMove)
  window.removeEventListener('pointerup', onTemplatePointerUp)
  window.removeEventListener('pointercancel', onTemplatePointerCancel)
}

const updateTemplateDropTargetFromY = (clientY, clientX) => {
  const rows = Array.from(document.querySelectorAll('.tpl-side-row[data-tpl-idx]'))
  if (!rows.length) return
  let matchedIdx = null
  let matchedBefore = true
  for (const el of rows) {
    const rect = el.getBoundingClientRect()
    if (clientY >= rect.top - 2 && clientY <= rect.bottom + 2) {
      matchedIdx = Number(el.getAttribute('data-tpl-idx'))
      matchedBefore = clientY < rect.top + rect.height / 2
      break
    }
  }
  if (matchedIdx === null) {
    const firstRect = rows[0].getBoundingClientRect()
    const lastRect = rows[rows.length - 1].getBoundingClientRect()
    if (clientY < firstRect.top) {
      matchedIdx = 0
      matchedBefore = true
    } else if (clientY > lastRect.bottom) {
      matchedIdx = rows.length - 1
      matchedBefore = false
    } else {
      const hit = document.elementFromPoint(clientX, clientY)?.closest?.('.tpl-side-row[data-tpl-idx]')
      if (hit) {
        matchedIdx = Number(hit.getAttribute('data-tpl-idx'))
        matchedBefore = isBeforeElementCenter(hit, clientY)
      }
    }
  }
  if (matchedIdx !== null && !Number.isNaN(matchedIdx)) {
    dragOverTemplateIdx.value = matchedIdx
    dragOverTemplateBefore.value = matchedBefore
  }
}

const onTemplatePointerMove = (e) => {
  if (!tplPointerActive) return
  e.preventDefault()
  moveDragGhost(e.clientX, e.clientY)
  updateTemplateDropTargetFromY(e.clientY, e.clientX)
}

const onTemplatePointerUp = (e) => {
  if (!tplPointerActive) return
  updateTemplateDropTargetFromY(e.clientY, e.clientX)
  const fromIdx = tplPointerFromIdx
  const toIdx = dragOverTemplateIdx.value
  const before = dragOverTemplateBefore.value
  cleanupTemplatePointer()
  if (fromIdx !== null && toIdx !== null) {
    applyTemplateReorder(fromIdx, toIdx, before)
  }
}

const onTemplatePointerCancel = () => {
  cleanupTemplatePointer()
}

const onTemplateGripPointerDown = (idx, e) => {
  logDragDebug('tpl:pointerdown', `idx=${idx} type=${e?.pointerType}`)
  if (e.button !== undefined && e.button !== 0 && e.pointerType === 'mouse') return
  e.preventDefault()
  e.stopPropagation()
  const tpl = quickTemplates.value[idx]
  tplPointerActive = true
  tplPointerFromIdx = idx
  draggedTemplateIdx.value = idx
  dragOverTemplateIdx.value = idx
  dragOverTemplateBefore.value = true
  showDragGhost(`${tpl?.label || 'Plantilla'} (Mover)`, e.clientX, e.clientY)
  window.addEventListener('pointermove', onTemplatePointerMove, { passive: false })
  window.addEventListener('pointerup', onTemplatePointerUp)
  window.addEventListener('pointercancel', onTemplatePointerCancel)
}

const onTemplateDragStart = (idx, e) => {
  draggedTemplateIdx.value = idx
  dragOverTemplateIdx.value = idx
  dragOverTemplateBefore.value = true
  if (e?.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', String(idx))
  }
}

const onTemplateDragOver = (idx, e) => {
  e.preventDefault()
  if (e?.dataTransfer) e.dataTransfer.dropEffect = 'move'
  dragOverTemplateIdx.value = idx
  const rowEl = e?.currentTarget
  if (rowEl && typeof e.clientY === 'number') {
    dragOverTemplateBefore.value = isBeforeElementCenter(rowEl, e.clientY)
  }
}

const onTemplateDrop = (targetIdx, e) => {
  logDragDebug('tpl:drop', `tgt=${targetIdx}`)
  e.preventDefault()
  const fromIdx = draggedTemplateIdx.value !== null
    ? draggedTemplateIdx.value
    : Number(e?.dataTransfer?.getData('text/plain'))
  applyTemplateReorder(fromIdx, targetIdx, dragOverTemplateBefore.value)
  onTemplateDragEnd()
}

const onTemplateDragEnd = () => {
  cleanupTemplatePointer()
}

const saveQuickTemplatesStorage = () => { persistAllTemplates(); return
// legado:
  writeStorageJSON('bn_quick_templates', quickTemplates.value)
}

const saveBaseTemplatesStorage = () => {
  persistAllTemplates()
}

const activeTemplateList = computed(() => (tplScope.value === 'base' ? baseQuickTemplates.value : quickTemplates.value))

const upsertIntoList = (targetRef, item, isNew, editId) => {
  if (isNew) {
    targetRef.value.push({ ...item })
  } else {
    const idx = targetRef.value.findIndex(t => t.id === editId)
    if (idx !== -1) targetRef.value[idx] = { ...item }
    else targetRef.value.push({ ...item })
  }
}

const openNewTemplateForm = (scope = null) => {
  if (scope === 'quick' || scope === 'base') tplScope.value = scope
  showTemplateManager.value = true
  editingTemplateId.value = 'new'
  tplFormIcon.value = '📄'
  tplFormLabel.value = ''
  tplFormStatus.value = 'todo'
  tplFormContent.value = '# Nueva plantilla\n\n- [ ] Tarea 1\n'
  tplFormAlsoInBase.value = false
}

const openEditTemplateForm = (tpl, scope = null) => {
  if (scope === 'quick' || scope === 'base') tplScope.value = scope
  const list = activeTemplateList.value
  const target = tpl || list[0]
  showTemplateManager.value = true
  if (!target) {
    openNewTemplateForm(tplScope.value)
    return
  }
  editingTemplateId.value = target.id
  tplFormIcon.value = target.icon || '📄'
  tplFormLabel.value = target.label || ''
  tplFormStatus.value = target.status || 'todo'
  tplFormContent.value = target.content || ''
  tplFormAlsoInBase.value = false
}

const tplEnterActive = ref(false)

const submitTemplateWithEnter = () => {
  tplEnterActive.value = true
  saveQuickTemplateForm()
  setTimeout(() => {
    tplEnterActive.value = false
  }, 180)
}

const showBaseInSidebar = ref(false)

const toggleBaseInSidebar = () => {
  showBaseInSidebar.value = !showBaseInSidebar.value
}

const SIDEBAR_SECTION_MAX_HEIGHTS = {
  spaces: 210,
  pages: 250,
  tags: 200,
  templates: 230
}

const getCollapsibleBodyStyle = (sectionKey) => {
  const maxPx = SIDEBAR_SECTION_MAX_HEIGHTS[sectionKey] || 220
  return {
    maxHeight: `${maxPx}px`,
    overflowY: 'auto',
    overscrollBehavior: 'contain'
  }
}

const saveQuickTemplateForm = () => {
  const label = (tplFormLabel.value || '').trim()
  if (!label) return
  const isNew = editingTemplateId.value === 'new'
  const baseId = isNew ? `tpl-${Date.now()}` : editingTemplateId.value
  const item = {
    id: baseId,
    icon: (tplFormIcon.value || '📄').trim() || '📄',
    label,
    status: tplFormStatus.value || 'todo',
    content: tplFormContent.value ?? ''
  }

  const copyToOtherScope = Boolean(tplFormAlsoInBase.value)

  if (tplScope.value === 'base') {
    upsertIntoList(baseQuickTemplates, item, isNew, editingTemplateId.value)
    saveBaseTemplatesStorage()
    if (copyToOtherScope) {
      const quickItem = { ...item, id: isNew ? `tpl-${Date.now()}-q` : item.id }
      upsertIntoList(quickTemplates, quickItem, true, quickItem.id)
      saveQuickTemplatesStorage()
    }
  } else {
    upsertIntoList(quickTemplates, item, isNew, editingTemplateId.value)
    saveQuickTemplatesStorage()
    if (copyToOtherScope) {
      const existingBaseIdx = baseQuickTemplates.value.findIndex(b => b.id === item.id || b.label === item.label)
      const baseItem = existingBaseIdx !== -1 ? { ...item, id: baseQuickTemplates.value[existingBaseIdx].id } : { ...item, id: isNew ? `base-${Date.now()}` : item.id }
      if (existingBaseIdx !== -1) baseQuickTemplates.value[existingBaseIdx] = baseItem
      else baseQuickTemplates.value.push(baseItem)
      saveBaseTemplatesStorage()
    }
  }
  tplFormAlsoInBase.value = false
  showTemplateManager.value = false
}

const deleteQuickTemplate = (tplId, forceScope = null) => {
  const scope = forceScope || tplScope.value || 'quick'
  const idToRemove = tplId || (editingTemplateId.value !== 'new' ? editingTemplateId.value : null)
  if (!idToRemove) return
  if (scope === 'base') {
    baseQuickTemplates.value = [...baseQuickTemplates.value.filter(t => String(t.id) !== String(idToRemove))]
    saveBaseTemplatesStorage()
  } else {
    quickTemplates.value = [...quickTemplates.value.filter(t => String(t.id) !== String(idToRemove))]
    saveQuickTemplatesStorage()
  }
  if (showTemplateManager.value && String(editingTemplateId.value) === String(idToRemove)) {
    openNewTemplateForm(scope)
  }
}

const createPageFromTemplate = async (tpl) => {
  if (!tpl) return
  const now = new Date()
  const hh = String(now.getHours()).padStart(2, '0')
  const mm = String(now.getMinutes()).padStart(2, '0')
  const currentSpace = activeSpaceId.value !== 'all'
    ? spaces.value.find(s => String(s.id) === String(activeSpaceId.value))
    : spaces.value[0]
  const resolvedBody = resolveTemplatePlaceholders(tpl.content || '', {
    date: todayISO(),
    time: `${hh}:${mm}`,
    space: currentSpace?.name || 'General'
  })
  await createPage(tpl.status || 'todo', todayISO(), null, resolvedBody)
}

const resetDefaultQuickTemplates = () => {
  if (!baseQuickTemplates.value.length) {
    if (typeof window !== 'undefined') {
      window.alert('No hay plantillas en la base. Se abre el gestor en Base para añadir o restaurar.')
    }
    openNewTemplateForm('base')
    return
  }
  const existingIds = new Set(quickTemplates.value.map(t => t.id))
  const existingLabels = new Set(quickTemplates.value.map(t => (t.label || '').trim().toLowerCase()))
  const toAdd = baseQuickTemplates.value.filter(
    b => !existingIds.has(b.id) && !existingLabels.has((b.label || '').trim().toLowerCase())
  )
  if (toAdd.length) {
    quickTemplates.value = [...quickTemplates.value, ...cloneTemplates(toAdd)]
    saveQuickTemplatesStorage()
  }
  showTemplateManager.value = false
}

const replaceQuickWithBaseTemplates = () => {
  if (!baseQuickTemplates.value.length) {
    if (typeof window !== 'undefined') {
      window.alert('No hay plantillas en la base para cargar.')
    }
    return
  }
  quickTemplates.value = cloneTemplates(baseQuickTemplates.value)
  saveQuickTemplatesStorage()
  showTemplateManager.value = false
}

const restoreFactoryBaseTemplates = () => {
  baseQuickTemplates.value = cloneTemplates(defaultQuickTemplates)
  saveBaseTemplatesStorage()
}

const clearBaseTemplates = () => {
  if (!baseQuickTemplates.value.length) return
  if (typeof window !== 'undefined' && !window.confirm('¿Eliminar todas las plantillas base?')) return
  baseQuickTemplates.value = []
  saveBaseTemplatesStorage()
  if (tplScope.value === 'base') {
    editingTemplateId.value = 'new'
    tplFormIcon.value = '📄'
    tplFormLabel.value = ''
    tplFormStatus.value = 'todo'
    tplFormContent.value = '# Nueva plantilla\n\n- [ ] Tarea 1\n'
    tplFormAlsoInBase.value = false
  }
}

const clearQuickTemplates = () => {
  if (!quickTemplates.value.length) return
  if (typeof window !== 'undefined' && !window.confirm('¿Eliminar todas las plantillas rápidas?')) return
  quickTemplates.value = []
  saveQuickTemplatesStorage()
  if (tplScope.value === 'quick') {
    editingTemplateId.value = 'new'
    tplFormIcon.value = '📄'
    tplFormLabel.value = ''
    tplFormStatus.value = 'todo'
    tplFormContent.value = '# Nueva plantilla\n\n- [ ] Tarea 1\n'
    tplFormAlsoInBase.value = false
  }
}

const activePage = ref(null)
const searchQuery = ref('')
const selectedTag = ref('')

const workspaceView = ref('doc')
const editorMode = ref('preview')
const manualModeLock = ref(false)
const focusMode = ref(false)
const pasitOpen = ref(false)
const pasitBoardRef = ref(null)
const pasitDrag = ref({ active: false, id: null, offsetX: 0, offsetY: 0 })

const pasitNotes = ref(readStorageJSON('bn_pasit_notes_v1', [
  {
    id: 'pasit-1',
    text: '¡Bienvenido a Post-it!\n\nArrastra la nota desde su parte superior para moverla por la pantalla, edita el texto o cambia estilo.',
    color: 'yellow',
    size: 'md',
    fontSize: 'md',
    fontStyle: 'hand',
    rotate: -2,
    x: 36,
    y: 36
  }
]))
const pasitEditingId = ref(null)

const pasitColors = [
  { id: 'yellow', label: 'Amarillo', bg: '#fef08a', border: '#eab308', text: '#1e1b08' },
  { id: 'pink', label: 'Rosa', bg: '#fbcfe8', border: '#ec4899', text: '#2a0d1c' },
  { id: 'mint', label: 'Verde', bg: '#bbf7d0', border: '#22c55e', text: '#0b2414' },
  { id: 'sky', label: 'Azul', bg: '#bae6fd', border: '#0ea5e9', text: '#091f2e' },
  { id: 'lavender', label: 'Lila', bg: '#e9d5ff', border: '#a855f7', text: '#1e0d30' },
  { id: 'peach', label: 'Coral', bg: '#fed7aa', border: '#f97316', text: '#2b1406' }
]

const pasitSizes = [
  { id: 'sm', label: 'Pequeña' },
  { id: 'md', label: 'Mediana' },
  { id: 'lg', label: 'Grande' }
]

const pasitFontSizes = [
  { id: 'sm', label: 'A-' },
  { id: 'md', label: 'A' },
  { id: 'lg', label: 'A+' },
  { id: 'xl', label: 'A++' }
]

const pasitFonts = [
  { id: 'hand', label: 'A mano' },
  { id: 'type', label: 'Mecanografía' },
  { id: 'sans', label: 'Normal' }
]

const normalizePasitCoords = () => {
  const cols = 4
  const gapX = 290
  const gapY = 270
  pasitNotes.value.forEach((n, idx) => {
    if (typeof n.x !== 'number' || !Number.isFinite(n.x)) {
      n.x = 32 + (idx % cols) * gapX
    }
    if (typeof n.y !== 'number' || !Number.isFinite(n.y)) {
      n.y = 32 + Math.floor(idx / cols) * gapY
    }
  })
}
normalizePasitCoords()

let _pasitSaveTimer = null
let _pasitDirty = false
let _pasitSaving = false
let _pasitLastServerSig = ''

const _pasitSignature = (arr) => {
  try {
    return JSON.stringify(Array.isArray(arr) ? arr : [])
  } catch {
    return '[]'
  }
}

const pushPasitToServer = async () => {
  if (_pasitSaving) return
  _pasitSaving = true
  try {
    const snapshot = JSON.parse(_pasitSignature(pasitNotes.value))
    await api('/api/pasit', {
      method: 'PUT',
      body: JSON.stringify({ notes: snapshot })
    })
    _pasitLastServerSig = _pasitSignature(snapshot)
    if (_pasitSignature(pasitNotes.value) === _pasitLastServerSig) {
      _pasitDirty = false
    }
  } catch {} finally {
    _pasitSaving = false
    if (_pasitDirty && !pasitDrag.value?.active) {
      clearTimeout(_pasitSaveTimer)
      _pasitSaveTimer = setTimeout(pushPasitToServer, 250)
    }
  }
}

const schedulePasitSync = (immediate = false) => {
  _pasitDirty = true
  clearTimeout(_pasitSaveTimer)
  if (immediate) {
    pushPasitToServer()
  } else {
    _pasitSaveTimer = setTimeout(pushPasitToServer, 350)
  }
}

const pullPasitFromServer = async (force = false) => {
  if (!force && (pasitDrag.value?.active || pasitEditingId.value || _pasitDirty || _pasitSaving)) return
  try {
    const res = await api('/api/pasit')
    const remoteNotes = Array.isArray(res?.notes) ? res.notes : null
    if (!remoteNotes) return
    const remoteSig = _pasitSignature(remoteNotes)
    if (!force && remoteSig === _pasitLastServerSig) return
    if (remoteSig !== _pasitSignature(pasitNotes.value)) {
      pasitNotes.value = remoteNotes
      normalizePasitCoords()
      try {
        localStorage.setItem('bn_pasit_notes_v1', remoteSig)
      } catch {}
    }
    _pasitLastServerSig = remoteSig
  } catch {}
}

watch(pasitNotes, (val) => {
  const sig = _pasitSignature(val)
  try {
    localStorage.setItem('bn_pasit_notes_v1', sig)
  } catch {}
  if (sig !== _pasitLastServerSig) {
    schedulePasitSync(false)
  }
}, { deep: true })

setTimeout(() => {
  pullPasitFromServer(true)
}, 120)

const addPasitNote = () => {
  const tilts = [-3, -1.5, 0, 1.5, 3]
  const id = 'pasit-' + Date.now() + '-' + Math.floor(Math.random() * 1000)
  const idx = pasitNotes.value.length
  const note = {
    id,
    text: '',
    color: 'yellow',
    size: 'md',
    fontSize: 'md',
    fontStyle: 'hand',
    rotate: tilts[idx % tilts.length],
    x: 40 + ((idx * 38) % 520),
    y: 40 + ((idx * 34) % 320)
  }
  pasitNotes.value.push(note)
  pasitEditingId.value = id
}

const startPasitEdit = (noteId) => {
  pasitEditingId.value = noteId
  if (typeof nextTick === 'function') {
    nextTick(() => {
      const el = document.querySelector('.pasit-card .pasit-textarea')
      if (el && typeof el.focus === 'function') el.focus()
    })
  }
}

const deletePasitNote = (id) => {
  pasitNotes.value = pasitNotes.value.filter(n => n.id !== id)
  if (pasitEditingId.value === id) pasitEditingId.value = null
}

const rotatePasitNote = (note, delta) => {
  const next = (Number(note.rotate) || 0) + delta
  note.rotate = next > 12 ? -12 : (next < -12 ? 12 : next)
}

const getPasitColorObj = (colorId) => {
  return pasitColors.find(c => c.id === colorId) || pasitColors[0]
}

const getClientXY = (ev) => {
  if (ev.touches && ev.touches.length) {
    return { x: ev.touches[0].clientX, y: ev.touches[0].clientY }
  }
  if (ev.changedTouches && ev.changedTouches.length) {
    return { x: ev.changedTouches[0].clientX, y: ev.changedTouches[0].clientY }
  }
  return { x: ev.clientX, y: ev.clientY }
}

const startPasitDrag = (ev, note) => {
  if (ev.button !== undefined && ev.button !== 0) return
  if (pasitEditingId.value === note.id) return
  const pt = getClientXY(ev)
  if (!Number.isFinite(pt.x) || !Number.isFinite(pt.y)) return

  const idx = pasitNotes.value.findIndex(n => n.id === note.id)
  if (idx !== -1 && idx !== pasitNotes.value.length - 1) {
    const [moved] = pasitNotes.value.splice(idx, 1)
    pasitNotes.value.push(moved)
  }

  pasitDrag.value = {
    active: true,
    id: note.id,
    offsetX: pt.x - (Number(note.x) || 32),
    offsetY: pt.y - (Number(note.y) || 32)
  }
}

const onPasitPointerMove = (ev) => {
  if (!pasitDrag.value.active) return
  const note = pasitNotes.value.find(n => n.id === pasitDrag.value.id)
  if (!note) return
  const pt = getClientXY(ev)
  if (!Number.isFinite(pt.x) || !Number.isFinite(pt.y)) return

  if (ev.cancelable) ev.preventDefault()

  const boardEl = pasitBoardRef.value
  const boardW = boardEl ? boardEl.clientWidth : window.innerWidth
  const boardH = boardEl ? boardEl.clientHeight : (window.innerHeight - 64)

  const maxX = Math.max(16, boardW - 180)
  const maxY = Math.max(16, boardH - 120)

  const nextX = Math.round(pt.x - pasitDrag.value.offsetX)
  const nextY = Math.round(pt.y - pasitDrag.value.offsetY)

  note.x = Math.min(maxX, Math.max(12, nextX))
  note.y = Math.min(maxY, Math.max(12, nextY))
}

const stopPasitDrag = () => {
  if (pasitDrag.value.active) {
    pasitDrag.value.active = false
    pasitDrag.value.id = null
  }
}

const mobileTab = ref('pages')
if (typeof watch === 'function') {
  watch(mobileTab, (tab) => {
    if (tab === 'pages' && activePage.value?.id) {
      syncTreeExpansionForTarget(activePage.value, null)
      nextTick(() => {
        const rowEl = document.querySelector(`.page-item[data-page-id="${activePage.value.id}"]`)
        if (rowEl && typeof rowEl.scrollIntoView === 'function') {
          rowEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
        }
      })
    }
  })
}

const formatInlineMarkdown = (rawText) => {
  if (!rawText) return ''
  let out = String(rawText)
  out = out.replace(/`([^`]+)`/g, '<code>$1</code>')
  out = out.replace(/\*\*([^*]+?)\*\*/g, '<strong>$1</strong>')
  out = out.replace(/(?<!\*)\*([^*\n]+?)\*(?!\*)/g, '<em>$1</em>')
  out = out.replace(/~~([^~]+?)~~/g, '<del>$1</del>')
  return out
}

const saveStatus = ref('Guardado')
const darkMode = ref(readStorageJSON('bn_dark', true) !== false)

const iconChoices = ['📁', '📚', '🔒', '🎸', '⚙️', '🏠', '📌', '🧠', '🔥', '💾']
const newSpaceName = ref('')
const newSpaceIcon = ref('📁')
const showNewSpaceIcons = ref(false)
const spacesExpanded = ref(false)
const spaceSearchQuery = ref('')

const filteredSpaces = computed(() => {
  const q = (spaceSearchQuery.value || '').trim().toLowerCase()
  const list = Array.isArray(spaces.value) ? spaces.value : []
  if (!q) return list
  return list.filter(sp => `${sp.icon || ''} ${sp.name || ''}`.toLowerCase().includes(q))
})
const sidebarPagesExpanded = ref(true)
const sidebarTagsExpanded = ref(false)
const sidebarTemplatesExpanded = ref(false)

const filteredTags = computed(() => {
  const q = (tagSearchQuery.value || '').trim().toLowerCase().replace(/^#/, '')
  const list = Array.isArray(allTags.value) ? allTags.value : []
  if (!q) return list
  return list.filter(t => String(t).toLowerCase().includes(q))
})
const tagSearchQuery = ref('')
const editingSpaceId = ref(null)
const editSpaceName = ref('')
const editSpaceIcon = ref('📁')

const targetSpaceId = ref(1)
const copyTargetSpaceId = ref(1)
const selectMode = ref(false)
const selectedPageIds = ref([])

const selectedCount = computed(() => selectedPageIds.value.length)

const isPageSelected = (id) => selectedPageIds.value.includes(Number(id))

const toggleSelectPage = (id) => {
  const nid = Number(id)
  const idx = selectedPageIds.value.indexOf(nid)
  if (idx >= 0) {
    selectedPageIds.value.splice(idx, 1)
  } else {
    selectedPageIds.value.push(nid)
  }
  if (!selectedPageIds.value.length) {
    selectMode.value = false
  }
}

const toggleSelectMode = () => {
  selectMode.value = !selectMode.value
  if (!selectMode.value) {
    selectedPageIds.value = []
  } else if (activePage.value?.id && !isPageSelected(activePage.value.id)) {
    selectedPageIds.value = [Number(activePage.value.id)]
  }
}

const selectAllInCurrentSpace = () => {
  const baseList = (typeof filteredPages !== 'undefined' && Array.isArray(filteredPages.value) && filteredPages.value.length)
    ? filteredPages.value
    : (Array.isArray(pages.value) ? pages.value : [])
  const scoped = (activeSpaceId.value && activeSpaceId.value !== 'all' && baseList.some(x => x && x.space_id !== undefined))
    ? baseList.filter(x => String(x.space_id) === String(activeSpaceId.value))
    : baseList
  const ids = scoped.map(x => Number(x.id)).filter(n => !Number.isNaN(n))
  selectedPageIds.value = ids
  selectMode.value = ids.length > 0
}

const clearSelection = () => {
  selectedPageIds.value = []
  selectMode.value = false
}

const bulkMoveToSpace = async () => {
  const ids = [...selectedPageIds.value]
  if (!ids.length || !targetSpaceId.value) return
  const dest = Number(targetSpaceId.value)
  saveStatus.value = `Moviendo ${ids.length}...`
  for (const id of ids) {
    const pg = pages.value.find(x => Number(x.id) === Number(id))
    if (pg) {
      await api(`/api/pages/${pg.id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id: dest,
          parent_id: null,
          clear_parent: true,
          content: pg.content,
          status: pg.status,
          start_date: pg.start_date,
          due_date: pg.due_date,
          verified: pg.verified,
          pinned: pg.pinned
        })
      })
    }
  }
  saveStatus.value = 'Movidas'
  clearSelection()
  await loadPages()
}

const bulkCopyToSpace = async () => {
  const ids = [...selectedPageIds.value]
  const chosen = copyTargetSpaceId.value || targetSpaceId.value
  if (!ids.length || !chosen) return
  const dest = Number(chosen)
  saveStatus.value = `Copiando ${ids.length}...`
  for (const id of ids) {
    await api(`/api/pages/${id}/copy`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target_space_id: dest })
    })
  }
  saveStatus.value = 'Copiadas'
  clearSelection()
  await loadPages()
}

const duplicateSingleInPlace = async (pg) => {
  if (!pg?.id) return
  const sameSpaceId = Number(pg.space_id || (spaces.value[0]?.id || 1))
  saveStatus.value = 'Duplicando...'
  const dup = await api(`/api/pages/${pg.id}/copy`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ target_space_id: sameSpaceId })
  })
  saveStatus.value = 'Duplicada'
  pageContext.value.open = false
  await loadPages()
  if (dup) openPage(dup)
}

const bulkDuplicatePages = async () => {
  const ids = [...selectedPageIds.value]
  if (!ids.length) return
  saveStatus.value = `Duplicando ${ids.length}...`
  for (const id of ids) {
    const pg = pages.value.find(x => Number(x.id) === Number(id))
    const dest = Number(pg?.space_id || (spaces.value[0]?.id || 1))
    await api(`/api/pages/${id}/copy`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target_space_id: dest })
    })
  }
  saveStatus.value = 'Duplicadas'
  clearSelection()
  await loadPages()
}

const bulkDeletePages = async () => {
  const ids = [...selectedPageIds.value]
  if (!ids.length) return

  const branchMap = new Map()
  for (const id of ids) {
    const root = pages.value.find(x => Number(x.id) === Number(id))
    if (root) branchMap.set(Number(root.id), root)
    for (const d of getDescendantPages(id)) {
      branchMap.set(Number(d.id), d)
    }
  }
  const allAffected = [...branchMap.values()]
  const lockedNodes = allAffected.filter(n => isNodeLocked(n))
  if (lockedNodes.length > 0) {
    const names = lockedNodes.map(n => `• ${n.title || 'Sin título'}`).join('\n')
    alert(`No se puede completar el borrado porque hay nodo(s) con el candado cerrado (🔒):\n\n${names}`)
    return
  }

  const extraCount = Math.max(0, allAffected.length - ids.length)
  const confirmMsg = extraCount > 0
    ? `⚠️ Vas a eliminar ${ids.length} página(s) seleccionada(s) junto con ${extraCount} nodo(s) descendiente(s) (${allAffected.length} páginas en total).\n\n¿Confirmas la eliminación en cascada?`
    : `¿Eliminar ${ids.length} página(s) seleccionada(s)?`

  if (!confirm(confirmMsg)) return
  saveStatus.value = `Eliminando ${allAffected.length}...`
  const deletedIds = new Set(allAffected.map(n => Number(n.id)))
  for (const id of ids) {
    if (!pages.value.some(x => Number(x.id) === Number(id))) continue
    await api(`/api/pages/${id}`, { method: 'DELETE' })
  }
  for (const id of deletedIds) {
    delete histories.value[id]
  }
  const prevActive = activePage.value
  const wasActiveDeleted = Boolean(prevActive && deletedIds.has(Number(prevActive.id)))
  saveStatus.value = 'Eliminadas'
  clearSelection()
  await loadPages()
  if (wasActiveDeleted) {
    const nextFocus = findFocusTargetAfterDelete(deletedIds, prevActive?.parent_id ?? null, prevActive?.space_id ?? null)
    if (nextFocus) {
      await openPage(nextFocus)
    } else {
      activePage.value = null
      mobileTab.value = 'pages'
    }
  }
}

const showKeysModal = ref(false)
const apiKeys = ref([])
const newKeyName = ref('')
const generatedKey = ref('')
const keyCopied = ref(false)

const editorRef = ref(null)
const searchInputRef = ref(null)
const fileInputRef = ref(null)

const tableMenuOpen = ref(false)
const tableRows = ref(3)
const tableCols = ref(3)
const hoverRow = ref(0)
const hoverCol = ref(0)
const gridMaxRows = 8
const gridMaxCols = 8

const pageContext = ref({ open: false, page: null, x: 0, y: 0 })
const zoneMenu = ref({ open: false, x: 0, y: 0 })

const draggingPageId = ref(null)
const dragTargetPageId = ref(null)
const dragTargetSpaceId = ref(null)
const dragDropRoot = ref(false)
const dragSpaceMode = ref('move')
const dragGhost = ref({ active: false, title: '', suffix: '', x: 0, y: 0 })
const showDragGhost = (title, x, y, suffix = '') => {
  dragGhost.value = { active: true, title, suffix, x, y }
}

const moveDragGhost = (x, y) => {
  if (!dragGhost.value.active) return
  dragGhost.value.x = x
  dragGhost.value.y = y
}

const hideDragGhost = () => {
  if (typeof dragGhost !== 'undefined' && dragGhost?.value) {
    dragGhost.value.active = false
    dragGhost.value.text = ''
    dragGhost.value.suffix = ''
  }
  if (typeof draggingKanbanId !== 'undefined') draggingKanbanId.value = null
  if (typeof dragOverKanbanCol !== 'undefined') dragOverKanbanCol.value = null
  if (typeof dragOverKanbanCardId !== 'undefined') dragOverKanbanCardId.value = null
}


let longPressTimer = null
let suppressNextClick = false
let prevMobileTabBeforeDrag = null

const draggingKanbanId = ref(null)
const dragOverKanbanCol = ref(null)
const dragOverKanbanCardId = ref(null)
const dragOverKanbanBefore = ref(true)

const MAX_HISTORY = 300
const histories = ref({})
let lastTypingSnapshotAt = 0
let saveTimer = null
let searchTimer = null

const statusLabel = (st) => {
  const map = { todo: 'Pendiente', doing: 'En curso', done: 'Hecho' }
  return map[st] || st || 'Pendiente'
}

const todayISO = () => {
  const d = new Date()
  const dd = String(d.getDate()).padStart(2, '0')
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const yyyy = String(d.getFullYear())
  return `${dd}/${mm}/${yyyy}`
}

const sanitizeHTML = (html) => {
  return html
    .replace(/<\s*(script|iframe|object|embed|form)[^>]*>[\s\S]*?<\/\s*\1\s*>/gi, '')
    .replace(/<\s*(script|iframe|object|embed|button)[^>]*\/?>/gi, '')
    .replace(/\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)/gi, '')
    .replace(/(href|src)\s*=\s*("|')\s*javascript:[^"']*("|')/gi, '$1=$2#$3')
}

const getHist = (id) => {
  if (!id) return { undo: [], redo: [] }
  if (!histories.value[id]) histories.value[id] = { undo: [], redo: [] }
  return histories.value[id]
}

const canUndo = computed(() => activePage.value ? (histories.value[activePage.value.id]?.undo.length || 0) > 0 : false)
const canRedo = computed(() => activePage.value ? (histories.value[activePage.value.id]?.redo.length || 0) > 0 : false)

const recordUndo = (pageId, content, start, end, force = false) => {
  if (!pageId) return
  const h = getHist(pageId)
  const last = h.undo[h.undo.length - 1]
  if (last && last.content === content) return
  const now = Date.now()
  if (!force && last && now - lastTypingSnapshotAt < 450) {
    lastTypingSnapshotAt = now
    return
  }
  h.undo.push({ content, start, end })
  if (h.undo.length > MAX_HISTORY) h.undo.shift()
  h.redo = []
  lastTypingSnapshotAt = now
}

const undoEdit = async () => {
  if (!activePage.value) return
  const h = getHist(activePage.value.id)
  if (!h.undo.length) return
  const el = editorRef.value
  h.redo.push({
    content: activePage.value.content,
    start: el?.selectionStart ?? activePage.value.content.length,
    end: el?.selectionEnd ?? activePage.value.content.length
  })
  if (h.redo.length > MAX_HISTORY) h.redo.shift()
  const prev = h.undo.pop()
  activePage.value.content = prev.content
  tableMenuOpen.value = false
  scheduleSave()
  await nextTick()
  if (el) {
    el.focus()
    el.setSelectionRange(Math.min(prev.start, prev.content.length), Math.min(prev.end, prev.content.length))
  }
}

const redoEdit = async () => {
  if (!activePage.value) return
  const h = getHist(activePage.value.id)
  if (!h.redo.length) return
  const el = editorRef.value
  h.undo.push({
    content: activePage.value.content,
    start: el?.selectionStart ?? activePage.value.content.length,
    end: el?.selectionEnd ?? activePage.value.content.length
  })
  if (h.undo.length > MAX_HISTORY) h.undo.shift()
  const next = h.redo.pop()
  activePage.value.content = next.content
  tableMenuOpen.value = false
  scheduleSave()
  await nextTick()
  if (el) {
    el.focus()
    el.setSelectionRange(Math.min(next.start, next.content.length), Math.min(next.end, next.content.length))
  }
}

const buildMarkdownTable = (rows, cols) => {
  const rCount = Math.max(1, Math.min(30, Number(rows) || 1))
  const cCount = Math.max(1, Math.min(12, Number(cols) || 1))
  const headers = Array.from({ length: cCount }, (_, i) => `Col ${i + 1}`)
  const sep = Array.from({ length: cCount }, () => '---')
  const body = Array.from({ length: rCount }, (_, rIdx) =>
    `| ${Array.from({ length: cCount }, (__, cIdx) => `F${rIdx + 1}C${cIdx + 1}`).join(' | ')} |`
  )
  return `\n| ${headers.join(' | ')} |\n| ${sep.join(' | ')} |\n${body.join('\n')}\n`
}

const api = async (url, options = {}) => {
  const res = await fetch(url, options)
  if (res.status === 204) return null
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

const draggingSpaceId = ref(null)
const dragOverSpaceId = ref(null)
const dragOverSpaceBefore = ref(true)
const spaceGhost = ref({ active: false, title: '', x: 0, y: 0 })

const applySavedSpaceOrder = (list) => {
  try {
    const saved = JSON.parse(localStorage.getItem('bn_spaces_order') || '[]')
    if (!Array.isArray(saved) || !saved.length) return list
    const rank = new Map(saved.map((id, idx) => [Number(id), idx]))
    return [...list].sort((a, b) => {
      const ra = rank.has(Number(a.id)) ? rank.get(Number(a.id)) : 999999
      const rb = rank.has(Number(b.id)) ? rank.get(Number(b.id)) : 999999
      return ra - rb
    })
  } catch (_) {
    return list
  }
}

const persistSpaceOrder = () => {
  writeStorageJSON('bn_spaces_order', spaces.value.map(s => Number(s.id)))
}

const reorderSpaces = (srcId, tgtId, before = true) => {
  if (!srcId || !tgtId || srcId === tgtId) return
  const list = spaces.value
  const fromIdx = list.findIndex(s => Number(s.id) === Number(srcId))
  const toIdx = list.findIndex(s => Number(s.id) === Number(tgtId))
  if (fromIdx === -1 || toIdx === -1) return
  const [moved] = list.splice(fromIdx, 1)
  const nextToIdx = list.findIndex(s => Number(s.id) === Number(tgtId))
  const insertAt = before ? nextToIdx : nextToIdx + 1
  list.splice(insertAt, 0, moved)
  persistSpaceOrder()
}

const onSpaceTouchStart = (e, sp) => {
  logDragDebug('space:touchstart', `id=${sp?.id}`)
  e.stopPropagation()
  const t = e.touches?.[0]
  if (!t) return
  draggingSpaceId.value = sp.id
  dragOverSpaceId.value = null
  dragOverSpaceBefore.value = true
  spaceGhost.value = { active: true, title: `${sp.icon || '📁'} ${sp.name}`, x: t.clientX, y: t.clientY }
}

const onSpaceTouchMove = (e) => {
  if (!draggingSpaceId.value) return
  const t = e.touches?.[0]
  if (!t) return
  spaceGhost.value.x = t.clientX
  spaceGhost.value.y = t.clientY
  const hit = document.elementFromPoint(t.clientX, t.clientY)
  const rowEl = hit?.closest('[data-space-id]')
  if (rowEl) {
    const sid = Number(rowEl.getAttribute('data-space-id'))
    if (sid !== Number(draggingSpaceId.value)) {
      dragOverSpaceId.value = sid
    if (sid) {
      lastTouchSpaceTarget = sid
      lastTouchSpaceBefore = dragOverSpaceBefore.value
    }
      const rect = rowEl.getBoundingClientRect()
      dragOverSpaceBefore.value = t.clientY < rect.top + rect.height / 2
    } else {
      dragOverSpaceId.value = null
    }
  } else {
    dragOverSpaceId.value = null
  }
}

const onSpaceTouchEnd = () => {
  logDragDebug('space:touchend', `tgt=${dragOverSpaceId?.value}`)
  const srcId = draggingSpaceId.value
  const tgtId = dragOverSpaceId.value
  const before = dragOverSpaceBefore.value
  draggingSpaceId.value = null
  dragOverSpaceId.value = null
  spaceGhost.value.active = false
  if (srcId && tgtId) reorderSpaces(srcId, tgtId, before)
}

const onSpaceDragStart = (e, sp) => {
  logDragDebug('space:dragstart', `id=${sp?.id}`)
  draggingSpaceId.value = sp.id
  e.dataTransfer?.setData('text/plain', String(sp.id))
}

const onSpaceDrop = (tgtId, e = null) => {
  logDragDebug('space:drop', `tgt=${tgtId}`)
  if (e?.preventDefault) e.preventDefault()
  const dtId = Number(e?.dataTransfer?.getData?.('text/plain') || 0)
  const srcId = draggingSpaceId.value || (dtId || null)
  const before = dragOverSpaceBefore.value
  draggingSpaceId.value = null
  dragOverSpaceId.value = null
  if (typeof spaceGhost !== 'undefined' && spaceGhost?.value) spaceGhost.value.active = false
  if (typeof hideDragGhost === 'function') hideDragGhost()
  if (srcId && tgtId) reorderSpaces(srcId, tgtId, before)
}

const loadSpaces = async () => {
  const raw = await api('/api/spaces')
  spaces.value = applySavedSpaceOrder(raw || [])
  if (spaces.value.length > 0) {
    if (!spaces.value.some(s => Number(s.id) === Number(targetSpaceId.value))) {
      targetSpaceId.value = spaces.value[0].id
    }
    if (!spaces.value.some(s => Number(s.id) === Number(copyTargetSpaceId.value))) {
      copyTargetSpaceId.value = spaces.value[0].id
    }
  }
  if (Array.isArray(spaces.value) && spaces.value.length) {
    const inf = spaces.value.find(s => Number(s.id) === 9 || String(s.name || '').toLowerCase().includes('informes villagarc'))
    if (inf && (String(activeSpaceId.value) === '9' || String(activeSpaceId.value) === 'all')) {
      activeSpaceId.value = inf.id
    }
  }
}


const FIRST_SYNC_KEY = 'bn_first_sync_from_server_v1'
const hasInitialServerSync = () => {
  try { return localStorage.getItem(FIRST_SYNC_KEY) === '1' } catch { return true }
}
const markInitialServerSyncDone = () => {
  try { localStorage.setItem(FIRST_SYNC_KEY, '1') } catch {}
}

const loadPages = async () => {
  const params = new URLSearchParams()
  if (searchQuery.value) params.set('q', searchQuery.value)
  if (activeSpaceId.value && activeSpaceId.value !== 'all') params.set('space_id', activeSpaceId.value)
  if (selectedTag.value) params.set('tag', selectedTag.value)
  const rawPages = await api(`/api/pages?${params.toString()}`)
  const serverList = Array.isArray(rawPages) ? rawPages : []
  if (!hasInitialServerSync()) {
    try {
      localStorage.removeItem(MANUAL_PAGE_ORDER_KEY)
      if (typeof TL_PERSIST_KEY !== 'undefined') localStorage.removeItem(TL_PERSIST_KEY)
      if (typeof tlRangesState !== 'undefined') tlRangesState.value = {}
    } catch {}
    pages.value = serverList
    markInitialServerSyncDone()
  } else {
    pages.value = applyManualPageOrder(serverList)
  }
  if (activePage.value) {
    const found = pages.value.find(p => p.id === activePage.value.id)
    if (!found && pages.value.length > 0) {
      activePage.value = { ...pages.value[0] }
      getHist(activePage.value.id)
    } else if (!found) {
      activePage.value = null
    }
  } else if (pages.value.length > 0) {
    activePage.value = { ...pages.value[0] }
    getHist(activePage.value.id)
  }
}

const treePages = computed(() => {
  const list = filteredPages.value || []
  if (searchQuery.value.trim() || selectedTag.value || parsedSearch.value.statusFilter || parsedSearch.value.verifiedFilter !== null || parsedSearch.value.pinnedFilter !== null || parsedSearch.value.dateFilter) {
    return list.map(p => ({ ...p, depth: 0 }))
  }
  const byId = new Map(list.map(p => [p.id, p]))
  const parseSubpageSortTs = (pg) => {
  const txt = `${pg?.title || ''} ${pg?.content || ''}`
  const m = txt.match(/(\d{2})\/(\d{2})\/(\d{4})(?:[\s·T]+(\d{2}):(\d{2}))?/)
  if (m) {
    const [, d, mo, y, hh = '00', mm = '00'] = m
    const t = Date.parse(`${y}-${mo}-${d}T${hh}:${mm}:00`)
    if (!Number.isNaN(t)) return t
  }
  const ts = Date.parse(pg?.updated_at || pg?.created_at || '')
  return Number.isNaN(ts) ? 0 : ts
}
    const childrenMap = new Map()
  const roots = []

  for (const p of list) {
    if (p.parent_id && byId.has(p.parent_id) && p.parent_id !== p.id) {
      if (!childrenMap.has(p.parent_id)) childrenMap.set(p.parent_id, [])
      childrenMap.get(p.parent_id).push(p)
    } else {
      roots.push(p)
    }
  }

  const out = []
  const visited = new Set()
  const walk = (node, depth) => {
    if (visited.has(node.id)) return
    visited.add(node.id)
    out.push({ ...node, depth })
    const kids = childrenMap.get(node.id) || []
    for (const kid of kids) {
      walk(kid, depth + 1)
    }
  }
  for (const r of roots) walk(r, 0)
  for (const p of list) {
    if (!visited.has(p.id)) walk(p, 0)
  }
  return out
})

const createSpace = async () => {
  if (!newSpaceName.value.trim()) return
  await api('/api/spaces', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: newSpaceName.value.trim(), icon: newSpaceIcon.value.trim() || '📁' })
  })
  newSpaceName.value = ''
  await loadSpaces()
}

const startEditSpace = (sp) => {
  editingSpaceId.value = sp.id
  editSpaceName.value = sp.name
  editSpaceIcon.value = sp.icon || '📁'
}

const saveEditSpace = async (sp) => {
  if (!editSpaceName.value.trim()) return
  await api(`/api/spaces/${sp.id}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: editSpaceName.value.trim(), icon: editSpaceIcon.value.trim() || '📁' })
  })
  editingSpaceId.value = null
  await loadSpaces()
}

const deleteSpace = async (sp) => {
  if (spaces.value.length <= 1) return
  if (!confirm(`¿Eliminar el espacio "${sp.name}"? Sus páginas pasarán a otro espacio.`)) return
  await api(`/api/spaces/${sp.id}`, { method: 'DELETE' })
  if (String(activeSpaceId.value) === String(sp.id)) {
    activeSpaceId.value = 'all'
  }
  if (editingSpaceId.value === sp.id) editingSpaceId.value = null
  await Promise.all([loadSpaces(), loadPages()])
}

const createPage = async (presetStatus = 'todo', presetDue = '', parentId = null, templateContent = '') => {
  const targetSpace = activeSpaceId.value !== 'all' ? Number(activeSpaceId.value) : (spaces.value[0]?.id || 1)
  const tagLine = selectedTag.value ? `\n\n#${selectedTag.value}` : ''
  const defaultBody = templateContent || (parentId ? '# Nueva subpágina\n\n' : '# Nueva página\n\n')
  const created = await api('/api/pages', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      space_id: targetSpace,
      parent_id: parentId,
      content: `${defaultBody}${tagLine}`,
      status: presetStatus,
      due_date: presetDue || todayISO()
    })
  })
  await loadPages()
  activePage.value = created
  getHist(created.id)
  workspaceView.value = 'doc'
  mobileTab.value = 'editor'
  await nextTick()
  editorRef.value?.focus()
}


const collapsedSubpageIds = ref([])
const manuallyExpandedSubpageIds = ref([])

const pageHasSubpages = (pageId) => {
  if (!pageId || !Array.isArray(pages.value)) return false
  return pages.value.some(x => x && x.id !== pageId && String(x.parent_id) === String(pageId))
}

const syncSubpageCollapseState = () => {
  if (!Array.isArray(pages.value)) return
  const activeParentIds = []
  const seen = new Set()
  for (const item of pages.value) {
    if (!item || !item.parent_id || item.id === item.parent_id) continue
    const pid = item.parent_id
    if (pageHasSubpages(pid) && !seen.has(pid)) {
      seen.add(pid)
      activeParentIds.push(pid)
    }
  }
  manuallyExpandedSubpageIds.value = manuallyExpandedSubpageIds.value.filter(id => activeParentIds.includes(id))
  collapsedSubpageIds.value = activeParentIds.filter(id => !manuallyExpandedSubpageIds.value.includes(id))
}

const isSubpageGroupCollapsed = (pageId) => {
  if (!pageHasSubpages(pageId)) return false
  return !manuallyExpandedSubpageIds.value.includes(pageId)
}

const autoExpandedSubpageIds = ref([])

const toggleSubpageGroup = (pageId) => {
  if (!pageId || !pageHasSubpages(pageId)) return
  autoExpandedSubpageIds.value = autoExpandedSubpageIds.value.filter(id => Number(id) !== Number(pageId))
  if (manuallyExpandedSubpageIds.value.includes(pageId)) {
    manuallyExpandedSubpageIds.value = manuallyExpandedSubpageIds.value.filter(id => id !== pageId)
    if (!collapsedSubpageIds.value.includes(pageId)) {
      collapsedSubpageIds.value = [...collapsedSubpageIds.value, pageId]
    }
  } else {
    manuallyExpandedSubpageIds.value = [...manuallyExpandedSubpageIds.value, pageId]
    collapsedSubpageIds.value = collapsedSubpageIds.value.filter(id => id !== pageId)
  }
}

const syncTreeExpansionForTarget = (targetPage, prevPage = null) => {
  if (!targetPage || !Array.isArray(pages.value)) return
  const byId = new Map(pages.value.map(x => [String(x.id), x]))

  // Si venimos de una subpágina hacia su padre, contraer el padre si fue abierto automáticamente
  if (prevPage && prevPage.parent_id && Number(prevPage.parent_id) === Number(targetPage.id)) {
    const parentId = targetPage.id
    if (autoExpandedSubpageIds.value.some(id => Number(id) === Number(parentId))) {
      autoExpandedSubpageIds.value = autoExpandedSubpageIds.value.filter(id => Number(id) !== Number(parentId))
      manuallyExpandedSubpageIds.value = manuallyExpandedSubpageIds.value.filter(id => Number(id) !== Number(parentId))
      if (!collapsedSubpageIds.value.some(id => Number(id) === Number(parentId))) {
        collapsedSubpageIds.value = [...collapsedSubpageIds.value, parentId]
      }
    }
  }

  // Si abrimos una subpágina/nieta, expandir toda su cadena de ancestros en el árbol izquierdo
  let curParentId = targetPage.parent_id ? String(targetPage.parent_id) : ''
  const seen = new Set()
  while (curParentId && !seen.has(curParentId)) {
    seen.add(curParentId)
    const parentObj = byId.get(curParentId)
    if (!parentObj) break
    const pid = parentObj.id
    const wasCollapsed = isSubpageGroupCollapsed(pid)
    collapsedSubpageIds.value = collapsedSubpageIds.value.filter(id => Number(id) !== Number(pid))
    if (!manuallyExpandedSubpageIds.value.some(id => Number(id) === Number(pid))) {
      manuallyExpandedSubpageIds.value = [...manuallyExpandedSubpageIds.value, pid]
      if (wasCollapsed && !autoExpandedSubpageIds.value.some(id => Number(id) === Number(pid))) {
        autoExpandedSubpageIds.value = [...autoExpandedSubpageIds.value, pid]
      }
    }
    curParentId = parentObj.parent_id ? String(parentObj.parent_id) : ''
  }
}

const isPageHiddenByCollapse = (pg) => {
  if (!pg || !pg.parent_id || !Array.isArray(pages.value)) return false
  const byId = new Map(pages.value.map(x => [String(x.id), x]))
  let curParentId = String(pg.parent_id)
  const seen = new Set()
  while (curParentId && !seen.has(curParentId)) {
    const parentObj = byId.get(curParentId)
    if (!parentObj || !pageHasSubpages(parentObj.id)) break
    if (isSubpageGroupCollapsed(parentObj.id)) return true
    seen.add(curParentId)
    curParentId = parentObj.parent_id ? String(parentObj.parent_id) : ''
  }
  return false
}

if (typeof watch === 'function') {
  watch(pages, () => {
    syncSubpageCollapseState()
  }, { deep: true, immediate: true })
}


const getDirectSubpages = (pageId) => {
  if (!pageId || !Array.isArray(pages.value)) return []
  return pages.value.filter(x => x && x.parent_id === pageId)
}
const onSubpageSelectChange = (e) => {
  const val = e?.target?.value
  if (!val) return
  const target = pages.value.find(x => String(x.id) === String(val))
  if (target) openPage(target)
  e.target.value = ''
}





const notionSubpagesForActive = () => {
  const cur = activePage.value
  if (!cur || cur.id === null || cur.id === undefined || !Array.isArray(pages.value)) return []
  const pid = String(cur.id).trim()
  const direct = pages.value.filter(
    item => item && String(item.id).trim() !== pid && String(item.parent_id ?? '').trim() === pid
  )
  const ts = (pg) => {
    const txt = `${pg?.title || ''} ${pg?.content || ''}`
    const m = txt.match(/(\d{2})\/(\d{2})\/(\d{4})(?:[\s·T]+(\d{2}):(\d{2}))?/)
    if (m) {
      const [, d, mo, y, hh = '00', mm = '00'] = m
      const t = Date.parse(`${y}-${mo}-${d}T${hh}:${mm}:00`)
      if (!Number.isNaN(t)) return t
    }
    const raw = String(pg?.updated_at || pg?.created_at || '').trim()
    if (raw) {
      const t = Date.parse(raw.includes('T') ? raw : raw.replace(' ', 'T'))
      if (!Number.isNaN(t)) return t
    }
    return 0
  }
  return [...direct].sort((a, b) => {
    const diff = ts(b) - ts(a)
    if (diff !== 0) return diff
    return Number(b?.id || 0) - Number(a?.id || 0)
  })
}

const subpageCountFor = (pageId) => {
  if (pageId === null || pageId === undefined || !Array.isArray(pages.value)) return 0
  const pid = String(pageId).trim()
  return pages.value.filter(item => item && String(item.id).trim() !== pid && String(item.parent_id ?? '').trim() === pid).length
}

const getParentPageForActive = () => {
  const cur = activePage.value
  if (!cur || cur.parent_id === null || cur.parent_id === undefined || cur.parent_id === '') return null
  if (!Array.isArray(pages.value)) return null
  const pid = String(cur.parent_id).trim()
  if (!pid || pid === String(cur.id).trim()) return null
  return pages.value.find(item => item && String(item.id).trim() === pid) || null
}

const openPage = async (p) => {
  if (suppressNextClick) {
    suppressNextClick = false
    return
  }
  const prevPage = activePage.value ? { ...activePage.value } : null
  const isSamePage = Boolean(activePage.value && p && Number(activePage.value.id) === Number(p.id))
  if (p?.space_id && String(activeSpaceId.value) !== 'all' && Number(activeSpaceId.value) !== Number(p.space_id)) {
    activeSpaceId.value = p.space_id
  }
  syncTreeExpansionForTarget(p, prevPage)
  activePage.value = { ...p }
  if (p.space_id) targetSpaceId.value = p.space_id
  if (typeof nextTick === 'function') {
    nextTick(() => {
      const rowEl = document.querySelector(`.page-item[data-page-id="${p.id}"]`)
      if (rowEl && typeof rowEl.scrollIntoView === 'function') {
        rowEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
      }
    })
  }
  getHist(p.id)
  tableMenuOpen.value = false
  pageContext.value.open = false
  zoneMenu.value.open = false
  workspaceView.value = 'doc'
  if (!isSamePage) {
    editorMode.value = 'preview'
    manualModeLock.value = false
  }
  mobileTab.value = 'editor'
  if (p?.id && typeof api === 'function') {
    api(`/api/pages/${p.id}`).then((fresh) => {
      if (fresh && activePage.value && Number(activePage.value.id) === Number(fresh.id)) {
        activePage.value = { ...activePage.value, ...fresh }
      }
    }).catch(() => {})
  }
}


const getStartISOForInput = (p) => {
  if (!p) return ''
  return formatDateObjToISO(getStartTimelineDate(p))
}

const getDueISOForInput = (p) => {
  if (!p) return ''
  return formatDateObjToISO(getDueTimelineDate(p))
}


const syncPageRangeImmediate = (pageObj, startStr, dueStr) => {
  if (!pageObj) return
  saveTlRange(pageObj.id, startStr, dueStr)
  pageObj.start_date = startStr
  pageObj.due_date = dueStr
  if (typeof pages !== 'undefined' && Array.isArray(pages.value)) {
    const idx = pages.value.findIndex((item) => String(item.id) === String(pageObj.id))
    if (idx !== -1) {
      pages.value[idx] = { ...pages.value[idx], start_date: startStr, due_date: dueStr }
    }
  }
  if (typeof activePage !== 'undefined' && activePage.value && String(activePage.value.id) === String(pageObj.id)) {
    activePage.value.start_date = startStr
    activePage.value.due_date = dueStr
  }
}


const syncPageDatesEverywhere = (pageObj, startVal, dueVal, updatedFromApi = null) => {
  if (!pageObj) return
  const nextStart = updatedFromApi && updatedFromApi.start_date !== undefined ? updatedFromApi.start_date : startVal
  const nextDue = updatedFromApi && updatedFromApi.due_date !== undefined ? updatedFromApi.due_date : dueVal

  if (nextStart !== undefined) pageObj.start_date = nextStart
  if (nextDue !== undefined) pageObj.due_date = nextDue

  if (typeof pages !== 'undefined' && Array.isArray(pages.value)) {
    const idx = pages.value.findIndex((item) => String(item.id) === String(pageObj.id))
    if (idx !== -1) {
      pages.value[idx] = {
        ...pages.value[idx],
        ...(updatedFromApi || {}),
        ...(nextStart !== undefined ? { start_date: nextStart } : {}),
        ...(nextDue !== undefined ? { due_date: nextDue } : {}),
      }
    }
  }

  if (typeof activePage !== 'undefined' && activePage.value && String(activePage.value.id) === String(pageObj.id)) {
    if (nextStart !== undefined) activePage.value.start_date = nextStart
    if (nextDue !== undefined) activePage.value.due_date = nextDue
    if (updatedFromApi && updatedFromApi.updated_at !== undefined) {
      activePage.value.updated_at = updatedFromApi.updated_at
    }
  }

  if (typeof tlRangesState !== 'undefined' && tlRangesState.value && pageObj.id !== undefined) {
    const k = String(pageObj.id)
    const prev = tlRangesState.value[k] || {}
    tlRangesState.value = {
      ...tlRangesState.value,
      [k]: {
        ...prev,
        ...(nextStart !== undefined ? { start: nextStart } : {}),
        ...(nextDue !== undefined ? { due: nextDue } : {}),
      }
    }
  }
}

const onStartDateRangeChange = async (pageObj, isoVal) => {
  if (!pageObj || !isoVal) return
  const parsedStart = parseAnyDateObj(isoVal)
  if (!parsedStart) return
  const startMid = toLocalMidnight(parsedStart)
  const curDue = getDueTimelineDate(pageObj)
  const dueMid = curDue < startMid ? startMid : curDue
  const startStr = formatDateDDMMYYYY(formatDateObjToISO(startMid))
  const dueStr = formatDateDDMMYYYY(formatDateObjToISO(dueMid))
  syncPageRangeImmediate(pageObj, startStr, dueStr); syncPageDatesEverywhere(pageObj, startStr, dueStr)
  if (typeof savePageObj === 'function') {
    await savePageObj(pageObj)
  }
  syncPageRangeImmediate(pageObj, startStr, dueStr); syncPageDatesEverywhere(pageObj, startStr, dueStr)
}

const onEndDateRangeChange = async (pageObj, isoVal) => {
  if (!pageObj || !isoVal) return
  const parsedDue = parseAnyDateObj(isoVal)
  if (!parsedDue) return
  const dueMid = toLocalMidnight(parsedDue)
  const curStart = getStartTimelineDate(pageObj)
  const startMid = curStart > dueMid ? dueMid : curStart
  const startStr = formatDateDDMMYYYY(formatDateObjToISO(startMid))
  const dueStr = formatDateDDMMYYYY(formatDateObjToISO(dueMid))
  syncPageRangeImmediate(pageObj, startStr, dueStr); syncPageDatesEverywhere(pageObj, startStr, dueStr)
  if (typeof savePageObj === 'function') {
    await savePageObj(pageObj)
  }
  syncPageRangeImmediate(pageObj, startStr, dueStr); syncPageDatesEverywhere(pageObj, startStr, dueStr)
}

const onCalendarDateChange = async (pageObj, isoVal) => {
  if (!pageObj) return
  pageObj.due_date = formatDateDDMMYYYY(isoVal)
  await savePageObj(pageObj)
}

let _saveQueue = Promise.resolve()
const savePageObj = (p, opts = {}) => {
  if (!p) return Promise.resolve()
  _saveQueue = _saveQueue.catch(() => {}).then(async () => {
  if (!p) return
  saveStatus.value = 'Guardando...'
  const updated = await api(`/api/pages/${p.id}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      space_id: p.space_id,
      parent_id: p.parent_id,
      clear_parent: Boolean(opts.clearParent),
      content: p.content,
      status: p.status,
      start_date: p.start_date,
      due_date: p.due_date,
      verified: p.verified,
      pinned: p.pinned,
      locked: Boolean(p.locked)
    })
  })
  if (activePage.value && activePage.value.id === p.id) {
    activePage.value.title = updated.title
    activePage.value.space_id = updated.space_id
    activePage.value.parent_id = updated.parent_id
    activePage.value.status = updated.status
    if (updated.start_date !== undefined) activePage.value.start_date = updated.start_date
    if (updated.due_date !== undefined) activePage.value.due_date = updated.due_date
    syncPageDatesEverywhere(p, p.start_date, p.due_date, updated)
    activePage.value.verified = updated.verified
    activePage.value.pinned = updated.pinned
    activePage.value.locked = Boolean(updated.locked)
    activePage.value.tags = updated.tags
    activePage.value.updated_at = updated.updated_at
  }
  saveStatus.value = 'Guardado'
  await loadPages()
  })
  return _saveQueue
}

const movePageToSpace = async (pageObj, destSpaceId) => {
  if (!pageObj || !destSpaceId) return
  const nextSpace = Number(destSpaceId)
  pageObj.space_id = nextSpace
  pageObj.parent_id = null
  await savePageObj(pageObj, { clearParent: true })
  pageContext.value.open = false
}

const copyPageToSpace = async (pageObj, destSpaceId) => {
  if (!pageObj || !destSpaceId) return
  saveStatus.value = 'Copiando...'
  const copied = await api(`/api/pages/${pageObj.id}/copy`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ target_space_id: Number(destSpaceId) })
  })
  saveStatus.value = 'Copiada'
  pageContext.value.open = false
  await loadPages()
  openPage(copied)
}

const shareMenuOpen = ref(false)
const shareModalOpen = ref(false)
const shareTargetPage = ref(null)
const shareFormats = ref(['md']) // 'raw' excluyente; 'md' y 'pdf' combinables
const shareDest = ref('download') // 'download' | 'whatsapp' | 'email'

const isRawSelected = computed(() => shareFormats.value.includes('raw'))
const canExecuteShare = computed(() => {
  if (!shareTargetPage.value || !shareFormats.value.length || !shareDest.value) return false
  if (isRawSelected.value && shareDest.value === 'download') return false
  return true
})

const isFormatSelected = (fmt) => shareFormats.value.includes(fmt)

const toggleShareFormat = (fmt) => {
  const cur = [...shareFormats.value]
  if (fmt === 'raw') {
    if (cur.includes('raw')) {
      shareFormats.value = []
    } else {
      shareFormats.value = ['raw']
      if (shareDest.value === 'download') {
        shareDest.value = 'whatsapp'
      }
    }
    return
  }

  const withoutRaw = cur.filter(x => x !== 'raw')
  if (withoutRaw.includes(fmt)) {
    shareFormats.value = withoutRaw.filter(x => x !== fmt)
  } else {
    shareFormats.value = [...withoutRaw, fmt]
  }
}

const selectShareDest = (dest) => {
  if (dest === 'download' && isRawSelected.value) return
  shareDest.value = dest
}

const openShareModal = (p) => {
  if (!p) return
  shareTargetPage.value = p
  shareFormats.value = ['md']
  shareDest.value = 'download'
  shareModalOpen.value = true
}

const downloadRawText = (p) => {
  if (!p) return
  const safeName = (p.title || 'pagina').replace(/[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+/g, '_') + '.txt'
  const blob = new Blob([p.content || ''], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = safeName
  a.click()
  URL.revokeObjectURL(url)
}

const getFormatLabel = (fmt) => {
  if (fmt === 'pdf') return 'PDF'
  if (fmt === 'raw') return 'Texto plano'
  return 'Markdown (.md)'
}

const buildMarkdownFile = (p) => {
  const safeBase = (p.title || 'nota').replace(/[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+/g, '_')
  const content = p.content || buildShareText(p) || ''
  return new File([content], `${safeBase}.md`, { type: 'text/markdown;charset=utf-8' })
}

const escapePdfText = (str) =>
  String(str || '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^\x20-\x7E]/g, ' ')
    .replace(/\\/g, '\\\\')
    .replace(/\(/g, '\\(')
    .replace(/\)/g, '\\)')

const buildPdfFile = (p) => {
  const safeBase = (p.title || 'nota').replace(/[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+/g, '_')
  const rawLines = `${p.title || 'Nota de BearNotes'}\n\n${buildShareText(p) || p.content || ''}`
    .split(/\r?\n/)
    .slice(0, 48)
    .map(l => l.slice(0, 88))

  const textOps = ['BT', '/F1 11 Tf', '50 750 Td', '14 TL']
  rawLines.forEach((line, idx) => {
    const esc = escapePdfText(line)
    if (idx === 0) textOps.push(`(${esc}) Tj`)
    else textOps.push(`T* (${esc}) Tj`)
  })
  textOps.push('ET')
  const streamContent = textOps.join('\n')

  const objs = [
    '1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n',
    '2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n',
    '3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n',
    `4 0 obj\n<< /Length ${streamContent.length} >>\nstream\n${streamContent}\nendstream\nendobj\n`,
    '5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n',
  ]

  let pdf = '%PDF-1.4\n'
  const offsets = [0]
  for (const obj of objs) {
    offsets.push(pdf.length)
    pdf += obj
  }
  const xrefStart = pdf.length
  pdf += `xref\n0 ${objs.length + 1}\n`
  pdf += '0000000000 65535 f \n'
  for (let i = 1; i < offsets.length; i++) {
    pdf += `${String(offsets[i]).padStart(10, '0')} 00000 n \n`
  }
  pdf += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xrefStart}\n%%EOF`

  return new File([pdf], `${safeBase}.pdf`, { type: 'application/pdf' })
}

const triggerFileDownload = (file) => {
  const url = URL.createObjectURL(file)
  const a = document.createElement('a')
  a.href = url
  a.download = file.name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

const buildShareFiles = (p, { includeMd = false, includePdf = false, dest = '' } = {}) => {
  if (!p) return []
  const files = []
  const safeBase = (p.title || 'nota').replace(/[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+/g, '_')

  if (includeMd) {
    const mdContent = p.content || buildShareText(p) || ''
    const mdFilename = dest === 'email' ? `${safeBase}.txt` : `${safeBase}.md`
    const mdMime = dest === 'email' ? 'text/plain;charset=utf-8' : 'application/octet-stream'
    files.push(new File([mdContent], mdFilename, { type: mdMime }))
  }

  if (includePdf) {
    const rawLines = `${p.title || 'Nota de BearNotes'}\n\n${buildShareText(p) || p.content || ''}`
      .split(/\r?\n/)
      .slice(0, 48)
      .map(l => l.slice(0, 88))

    const escPdf = (s) =>
      String(s || '')
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .replace(/[^\x20-\x7E]/g, ' ')
        .replace(/\\/g, '\\\\')
        .replace(/\(/g, '\\(')
        .replace(/\)/g, '\\)')

    const ops = ['BT', '/F1 11 Tf', '50 750 Td', '14 TL']
    rawLines.forEach((line, i) => {
      const esc = escPdf(line)
      ops.push(i === 0 ? `(${esc}) Tj` : `T* (${esc}) Tj`)
    })
    ops.push('ET')
    const stream = ops.join('\n')

    const objs = [
      '1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n',
      '2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n',
      '3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n',
      `4 0 obj\n<< /Length ${stream.length} >>\nstream\n${stream}\nendstream\nendobj\n`,
      '5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n',
    ]

    let pdf = '%PDF-1.4\n'
    const offsets = [0]
    for (const obj of objs) {
      offsets.push(pdf.length)
      pdf += obj
    }
    const xrefStart = pdf.length
    pdf += `xref\n0 ${objs.length + 1}\n`
    pdf += '0000000000 65535 f \n'
    for (let i = 1; i < offsets.length; i++) {
      pdf += `${String(offsets[i]).padStart(10, '0')} 00000 n \n`
    }
    pdf += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xrefStart}\n%%EOF`
    files.push(new File([pdf], `${safeBase}.pdf`, { type: 'application/pdf' }))
  }

  return files
}

const cleanupShareFiles = (files, objectUrls = []) => {
  for (const u of objectUrls) {
    try { URL.revokeObjectURL(u) } catch (_) {}
  }
  objectUrls.length = 0
  if (Array.isArray(files)) files.length = 0
}

const triggerTempFileDownload = (file, objectUrls = []) => {
  const isPdf = file.name.toLowerCase().endsWith('.pdf') || file.type === 'application/pdf'
  const blobToDownload = isPdf
    ? new Blob([file], { type: 'application/octet-stream' })
    : file
  const url = URL.createObjectURL(blobToDownload)
  objectUrls.push(url)
  const a = document.createElement('a')
  a.href = url
  a.download = file.name
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => {
    try { URL.revokeObjectURL(url) } catch (_) {}
  }, 1500)
}

const executeShareAction = async () => {
  const p = shareTargetPage.value
  const fmts = [...shareFormats.value]
  const dest = shareDest.value
  if (!p || !fmts.length || !dest) return
  if (fmts.includes('raw') && dest === 'download') return

  shareModalOpen.value = false

  const hasMd = fmts.includes('md')
  const hasPdf = fmts.includes('pdf')
  const hasTxt = fmts.includes('txt')
  const hasRaw = fmts.includes('raw')

  const labels = fmts.map(getFormatLabel).join(' + ')
  const bodyContent = hasRaw ? (p.content || '') : buildShareText(p)
  const finalMessage = bodyContent ? `${bodyContent}\n\n[${labels}]` : `[${labels}]`

  let generatedFiles = []
  const tempUrls = []

  if (!hasRaw && (hasMd || hasPdf || hasTxt)) {
    generatedFiles = buildShareFiles(p, { includeMd: hasMd, includePdf: hasPdf, includeTxt: hasTxt, dest })
  }

  if (dest === 'download') {
    generatedFiles.forEach((file, idx) => {
      setTimeout(() => triggerTempFileDownload(file, tempUrls), idx * 220)
    })
    setTimeout(() => cleanupShareFiles(generatedFiles, tempUrls), generatedFiles.length * 220 + 1000)
    return
  }

  if (dest === 'whatsapp') {
    const url = `https://wa.me/?text=${encodeURIComponent(finalMessage)}`
    window.open(url, '_blank', 'noopener,noreferrer')
    cleanupShareFiles(generatedFiles, tempUrls)
    return
  }

  if (dest === 'email' && (hasMd || hasTxt) && finalMessage && navigator?.clipboard?.writeText) {
    try { await navigator.clipboard.writeText(finalMessage) } catch (_) {}
  }

  if (generatedFiles.length && typeof navigator !== 'undefined' && typeof navigator.share === 'function') {
    try {
      if (!navigator.canShare || navigator.canShare({ files: generatedFiles })) {
        await navigator.share({
          title: p.title || 'Nota de BearNotes',
          text: finalMessage || p.title || 'Nota compartida',
          files: generatedFiles,
        })
        cleanupShareFiles(generatedFiles, tempUrls)
        return
      }
    } catch (err) {
      cleanupShareFiles(generatedFiles, tempUrls)
      if (err && err.name === 'AbortError') return
    }
  }

  if (dest === 'email') {
    const subject = encodeURIComponent(`${p.title || 'Nota de BearNotes'} (${labels})`)
    const body = encodeURIComponent(finalMessage)
    window.location.href = `mailto:?subject=${subject}&body=${body}`
  }

  cleanupShareFiles(generatedFiles, tempUrls)
}

const buildShareText = (p) => {
  if (!p) return ''
  const title = (p.title || 'Nota').trim()
  const body = (p.content || '').trim()
  return body ? `${title}\n\n${body}` : title
}

const sharePageWhatsApp = (p) => {
  if (!p) return
  const textToShare = buildShareText(p)
  const url = `https://wa.me/?text=${encodeURIComponent(textToShare)}`
  window.open(url, '_blank', 'noopener,noreferrer')
}

const sharePageEmail = (p) => {
  if (!p) return
  const subject = encodeURIComponent(p.title || 'Nota de BearNotes')
  const body = encodeURIComponent(buildShareText(p))
  window.location.href = `mailto:?subject=${subject}&body=${body}`
}

const exportPagePDF = (p) => {
  if (!p) return
  const [pdfFile] = buildShareFiles(p, { includeMd: false, includePdf: true })
  if (!pdfFile) return
  const tempUrls = []
  triggerTempFileDownload(pdfFile, tempUrls)
  setTimeout(() => cleanupShareFiles([pdfFile], tempUrls), 1600)
}

const downloadSingleMarkdown = (p) => {
  if (!p) return
  const safeName = (p.title || 'pagina').replace(/[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+/g, '_') + '.md'
  const blob = new Blob([p.content || ''], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = safeName
  a.click()
  URL.revokeObjectURL(url)
}

const scheduleSave = () => {
  saveStatus.value = 'Escribiendo...'
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    if (activePage.value) savePageObj(activePage.value)
  }, 500)
}

const onContentInput = () => {
  if (activePage.value) {
    const pos = editorRef.value?.selectionStart ?? activePage.value.content.length
    recordUndo(activePage.value.id, activePage.value.content, pos, pos, false)
  }
  scheduleSave()
}

const isNodeLocked = (pg) => {
  if (!pg || pg.id == null) return false
  const live = (pages.value || []).find(item => Number(item.id) === Number(pg.id))
  return Boolean(live ? live.locked : pg.locked)
}

const toggleNodeLock = async (pg) => {
  if (!pg || pg.id == null) return
  const live = (pages.value || []).find(item => Number(item.id) === Number(pg.id)) || pg
  const nextLocked = !Boolean(live.locked)
  live.locked = nextLocked
  if (activePage.value && Number(activePage.value.id) === Number(live.id)) {
    activePage.value.locked = nextLocked
  }
  if (pageContext.value?.page && Number(pageContext.value.page.id) === Number(live.id)) {
    pageContext.value.page.locked = nextLocked
  }
  await savePageObj(live)
}

const movePageHierarchy = async (sourceId, targetParentId) => {
  if (!sourceId || sourceId === targetParentId) return
  const src = pages.value.find(p => p.id === sourceId)
  if (!src || isNodeLocked(src)) return
  src.parent_id = targetParentId
  await savePageObj(src, { clearParent: targetParentId === null })
}

let lastTouchPageTarget = null
let lastTouchSpaceTarget = null
let lastTouchSpaceBefore = true
let lastTouchKanbanCol = null
let lastTouchKanbanCard = null
let lastTouchKanbanBefore = true

const onTouchHandleStart = (e, p) => {
  if (isNodeLocked(p)) {
    e.stopPropagation()
    return
  }
  logDragDebug('page:touchstart', `id=${p?.id}`)
  e.stopPropagation()
  const t = e.touches?.[0]
  if (!t) return
  prevMobileTabBeforeDrag = mobileTab.value
  draggingPageId.value = p.id
  dragTargetPageId.value = null
  dragTargetSpaceId.value = null
  dragDropRoot.value = false
  dragGhost.value = { active: true, title: p.title || 'Página', x: t.clientX, y: t.clientY }
}

const onTouchHandleMove = (e) => {
  if (!draggingPageId.value) return
  const t = e.touches?.[0]
  if (!t) return
  dragGhost.value.x = t.clientX
  dragGhost.value.y = t.clientY

  const hit = document.elementFromPoint(t.clientX, t.clientY)
  if (!hit) return

  const navBtn = hit.closest('.m-nav button')
  if (navBtn && navBtn.textContent?.includes('Principal')) {
    mobileTab.value = 'spaces'
  }

  const spaceEl = hit.closest('[data-space-id]')
  if (spaceEl) {
    dragTargetSpaceId.value = Number(spaceEl.getAttribute('data-space-id'))
    dragTargetPageId.value = null
    dragDropRoot.value = false
    return
  }
  dragTargetSpaceId.value = null

  if (hit.closest('[data-drop-root="true"]')) {
    dragDropRoot.value = true
    dragTargetPageId.value = null
    return
  }
  dragDropRoot.value = false

  const itemEl = hit.closest('[data-page-id]')
  if (itemEl) {
    const tid = Number(itemEl.getAttribute('data-page-id'))
    const resolvedTid = tid !== draggingPageId.value ? tid : null
    dragTargetPageId.value = resolvedTid
    if (resolvedTid) lastTouchPageTarget = resolvedTid
    logDragDebug('page:move', `hit=${hit.tagName}.${(hit.className || '').toString().split(' ')[0]} tid=${tid}`)
  } else {
    dragTargetPageId.value = null
    logDragDebug('page:move', `hit=${hit.tagName}.${(hit.className || '').toString().split(' ')[0]} tid=NONE`)
  }
}

const onTouchHandleEnd = async () => {
  if (deferCleanupTimer) { clearTimeout(deferCleanupTimer); deferCleanupTimer = null }
  const srcId = draggingPageId.value
  const tgtPageId = dragTargetPageId.value || lastTouchPageTarget
  lastTouchPageTarget = null
  logDragDebug('page:touchend', `src=${srcId} p=${tgtPageId} s=${dragTargetSpaceId?.value} r=${dragDropRoot?.value}`)
  const tgtSpaceId = dragTargetSpaceId.value
  const toRoot = dragDropRoot.value
  const mode = dragSpaceMode.value

  draggingPageId.value = null
  dragTargetPageId.value = null
  dragTargetSpaceId.value = null
  dragDropRoot.value = false
  hideDragGhost()

  if (!srcId) return
  const srcPage = pages.value.find(p => p.id === srcId)
  if (isNodeLocked(srcPage)) return

  if (tgtSpaceId && srcPage) {
    if (mode === 'copy') {
      await copyPageToSpace(srcPage, tgtSpaceId)
    } else {
      await movePageToSpace(srcPage, tgtSpaceId)
    }
    if (prevMobileTabBeforeDrag) mobileTab.value = prevMobileTabBeforeDrag
    prevMobileTabBeforeDrag = null
    return
  }

  if (prevMobileTabBeforeDrag) {
    mobileTab.value = prevMobileTabBeforeDrag
    prevMobileTabBeforeDrag = null
  }

  if (toRoot) {
    await movePageHierarchy(srcId, null)
  } else if (tgtPageId && tgtPageId !== srcId) {
    const list = pages.value || []
    const fromI = list.findIndex(x => Number(x.id) === Number(srcId))
    const toI = list.findIndex(x => Number(x.id) === Number(tgtPageId))
    if (fromI !== -1 && toI !== -1) {
      const [mItem] = list.splice(fromI, 1)
      const nextTo = list.findIndex(x => Number(x.id) === Number(tgtPageId))
      list.splice(nextTo, 0, mItem)
      syncManualOrderFromPages()
    }
    await movePageHierarchy(srcId, tgtPageId)
  }
}


const MANUAL_PAGE_ORDER_KEY = 'bn_manual_page_order_v1'
const readManualPageOrder = () => {
  try {
    const raw = localStorage.getItem(MANUAL_PAGE_ORDER_KEY)
    const arr = raw ? JSON.parse(raw) : []
    return Array.isArray(arr) ? arr.map(Number) : []
  } catch { return [] }
}
const writeManualPageOrder = (ids) => {
  try {
    localStorage.setItem(MANUAL_PAGE_ORDER_KEY, JSON.stringify((ids || []).map(Number)))
  } catch {}
}
const syncManualOrderFromPages = () => {
  if (Array.isArray(pages?.value) && pages.value.length) {
    writeManualPageOrder(pages.value.map(p => Number(p.id)))
  }
}

const applyManualPageOrder = (list) => {
  return Array.isArray(list) ? list : []
}
 () => {
  if (Array.isArray(pages?.value) && pages.value.length) {
    writeManualPageOrder(pages.value.map(p => Number(p.id)))
  }
}

const reorderKanbanPages = (itemId, targetStatus, targetCardId = null, insertBefore = true) => {
  const list = pages.value
  const fromIdx = list.findIndex(p => p.id === itemId)
  if (fromIdx === -1) return null
  const [moved] = list.splice(fromIdx, 1)
  moved.status = targetStatus

  if (targetCardId && targetCardId !== itemId) {
    const tIdx = list.findIndex(p => p.id === targetCardId)
    if (tIdx !== -1) {
      const insertIdx = insertBefore ? tIdx : tIdx + 1
      list.splice(insertIdx, 0, moved)
      syncManualOrderFromPages()
      return moved
    }
  }

  const colLastIdx = (() => {
    for (let i = list.length - 1; i >= 0; i--) {
      if (list[i].status === targetStatus) return i + 1
    }
    return list.length
  })()
  list.splice(colLastIdx, 0, moved)
  syncManualOrderFromPages()
  return moved
}

const onKanbanTouchStart = (e, item) => {
  logDragDebug('kb:touchstart', `id=${item?.id}`)
  e.stopPropagation()
  clearTimeout(longPressTimer)
  const t = e.touches?.[0]
  if (!t) return
  draggingKanbanId.value = item.id
  dragOverKanbanCol.value = item.status
  dragOverKanbanCardId.value = null
  dragOverKanbanBefore.value = true
  showDragGhost(item.title || 'Tarjeta', t.clientX, t.clientY , dragOverKanbanCol.value || '')
}

const onKanbanTouchMove = (e) => {
  if (!draggingKanbanId.value) return
  const t = e.touches?.[0]
  if (!t) return
  moveDragGhost(t.clientX, t.clientY)
  const hit = document.elementFromPoint(t.clientX, t.clientY)
  const colEl = hit?.closest('[data-kanban-col]')
  if (colEl) {
    const cVal = colEl.getAttribute('data-kanban-col')
    dragOverKanbanCol.value = cVal
    if (cVal) lastTouchKanbanCol = cVal
    if (dragGhost.value.active) dragGhost.value.suffix = dragOverKanbanCol.value || ''
  }
  const cardEl = hit?.closest('[data-kanban-card-id]')
  if (cardEl) {
    const cid = Number(cardEl.getAttribute('data-kanban-card-id'))
    if (cid !== draggingKanbanId.value) {
      dragOverKanbanCardId.value = cid
      dragOverKanbanBefore.value = isBeforeElementCenter(cardEl, t.clientY)
    } else {
      dragOverKanbanCardId.value = null
    }
  } else {
    dragOverKanbanCardId.value = null
  }
}



let deferCleanupTimer = null
const forceCleanupAllDrags = () => {
  if (deferCleanupTimer) clearTimeout(deferCleanupTimer)
  deferCleanupTimer = setTimeout(() => {
    runForceCleanupAllDrags()
  }, 0)
}
const runForceCleanupAllDrags = () => {
  try {
    if (typeof hideDragGhost === 'function') hideDragGhost()
    if (typeof dragGhost !== 'undefined' && dragGhost?.value) {
      dragGhost.value.active = false
      dragGhost.value.text = ''
      dragGhost.value.suffix = ''
    }
    if (typeof draggingPageId !== 'undefined') draggingPageId.value = null
    if (typeof dragTargetPageId !== 'undefined') dragTargetPageId.value = null
    if (typeof dragTargetSpaceId !== 'undefined') dragTargetSpaceId.value = null
    if (typeof dragDropRoot !== 'undefined') dragDropRoot.value = false
    if (typeof draggingKanbanId !== 'undefined') draggingKanbanId.value = null
    if (typeof dragOverKanbanCol !== 'undefined') dragOverKanbanCol.value = null
    if (typeof dragOverKanbanCardId !== 'undefined') dragOverKanbanCardId.value = null
    if (typeof draggingSpaceId !== 'undefined') draggingSpaceId.value = null
    if (typeof dragOverSpaceId !== 'undefined') dragOverSpaceId.value = null
    if (typeof draggedTemplateIdx !== 'undefined') draggedTemplateIdx.value = null
    if (typeof dragOverTemplateIdx !== 'undefined') dragOverTemplateIdx.value = null
  } catch {}
}

const onKanbanTouchEnd = async () => {
  if (deferCleanupTimer) { clearTimeout(deferCleanupTimer); deferCleanupTimer = null }
  const itemId = draggingKanbanId.value
  const targetStatus = dragOverKanbanCol.value || lastTouchKanbanCol
  lastTouchKanbanCol = null
  logDragDebug('kb:touchend', `id=${itemId} col=${targetStatus} card=${dragOverKanbanCardId?.value}`)
  const targetCardId = dragOverKanbanCardId.value
  const insertBefore = dragOverKanbanBefore.value
  draggingKanbanId.value = null
  dragOverKanbanCol.value = null
  dragOverKanbanCardId.value = null
  hideDragGhost()
  if (!itemId || !targetStatus) return
  const card = reorderKanbanPages(itemId, targetStatus, targetCardId, insertBefore)
  if (card) await savePageObj(card)
}

const onKanbanCardTouchStart = (e, item) => {
  if (e.target.closest('.k-drag-handle')) return
  const t = e.touches?.[0]
  if (!t) return
  clearTimeout(longPressTimer)
  longPressTimer = setTimeout(() => {
    suppressNextClick = true
    openPageContext(item, t.clientX, t.clientY)
  }, 520)
}

const onKanbanCardClick = (item) => {
  if (suppressNextClick) {
    suppressNextClick = false
    return
  }
  openPage(item)
}

const onKanbanDragStart = (e, item) => {
  logDragDebug('kb:dragstart', `id=${item?.id} st=${item?.status}`)
  draggingKanbanId.value = item.id
  e.dataTransfer?.setData('text/plain', String(item.id))
}

const onKanbanDrop = async (targetStatus, e = null) => {
  logDragDebug('kb:drop', `col=${targetStatus} card=${dragOverKanbanCardId?.value}`)
  if (e?.preventDefault) e.preventDefault()
  const dtId = Number(e?.dataTransfer?.getData?.('text/plain') || 0)
  const itemId = draggingKanbanId.value || (dtId || null)
  const targetCardId = dragOverKanbanCardId.value
  const insertBefore = dragOverKanbanBefore.value
  draggingKanbanId.value = null
  dragOverKanbanCol.value = null
  dragOverKanbanCardId.value = null
  if (typeof hideDragGhost === 'function') hideDragGhost()
  if (!itemId || !targetStatus) return
  const card = reorderKanbanPages(itemId, targetStatus, targetCardId, insertBefore)
  if (card) await savePageObj(card)
}

const openPageContext = (p, clientX, clientY) => {
  const w = window.innerWidth
  const h = window.innerHeight
  if (p.space_id) targetSpaceId.value = p.space_id
  pageContext.value = {
    open: true,
    page: { ...p },
    x: Math.min(clientX, w - 230),
    y: Math.min(clientY, h - 300)
  }
  zoneMenu.value.open = false
}

const onPageTouchStart = (e, p) => {
  if (e.target.closest('.drag-handle') || e.target.closest('.subpage-plus')) return
  const t = e.touches?.[0]
  if (!t) return
  clearTimeout(longPressTimer)
  longPressTimer = setTimeout(() => {
    suppressNextClick = true
    openPageContext(p, t.clientX, t.clientY)
  }, 520)
}

const cancelLongPress = () => {
  clearTimeout(longPressTimer)
}

const openZoneMenu = (clientX, clientY) => {
  const w = window.innerWidth
  const h = window.innerHeight
  zoneMenu.value = {
    open: true,
    x: Math.min(clientX, w - 220),
    y: Math.min(clientY, h - 240)
  }
  pageContext.value.open = false
}

const onZoneTouchStart = (e) => {
  const t = e.touches?.[0]
  if (!t) return
  clearTimeout(longPressTimer)
  longPressTimer = setTimeout(() => {
    openZoneMenu(t.clientX, t.clientY)
  }, 520)
}

const insertCustomTable = async (rows, cols) => {
  const el = editorRef.value
  if (!el || !activePage.value) return
  await nextTick()
  const content = activePage.value.content
  const s = el.selectionStart ?? content.length
  const e = el.selectionEnd ?? content.length
  recordUndo(activePage.value.id, content, s, e, true)
  const tbl = buildMarkdownTable(rows, cols)
  activePage.value.content = content.slice(0, s) + tbl + content.slice(e)
  tableMenuOpen.value = false
  zoneMenu.value.open = false
  scheduleSave()
  await nextTick()
  el.focus()
  const cpos = s + '\n| Col 1 |'.length
  el.setSelectionRange(cpos, cpos)
}

const applyFormatAction = async (action) => {
  const el = editorRef.value
  if (!el || !activePage.value) return
  if (action.type === 'openTableMenu') {
    zoneMenu.value.open = false
    tableMenuOpen.value = true
    return
  }
  await nextTick()

  const content = activePage.value.content
  const selStart = el.selectionStart ?? content.length
  const selEnd = el.selectionEnd ?? content.length
  const hasSel = selEnd > selStart
  const selectedText = content.slice(selStart, selEnd)

  recordUndo(activePage.value.id, content, selStart, selEnd, true)

  let nextContent = content
  let nextStart = selStart
  let nextEnd = selEnd

  if (action.type === 'wrap') {
    const inner = hasSel ? selectedText : (action.placeholder || '')
    const rep = action.before + inner + action.after
    if (hasSel && action.before && action.after && selectedText.startsWith(action.before) && selectedText.endsWith(action.after) && selectedText.length > action.before.length + action.after.length) {
      const un = selectedText.slice(action.before.length, selectedText.length - action.after.length)
      nextContent = content.slice(0, selStart) + un + content.slice(selEnd)
      nextStart = selStart
      nextEnd = selStart + un.length
    } else {
      nextContent = content.slice(0, selStart) + rep + content.slice(selEnd)
      nextStart = selStart + action.before.length
      nextEnd = nextStart + inner.length
    }
  } else if (action.type === 'linePrefix') {
    const lineStart = content.lastIndexOf('\n', selStart - 1) + 1
    const lineEndIdx = content.indexOf('\n', selEnd)
    const blockEnd = lineEndIdx === -1 ? content.length : lineEndIdx
    const lines = content.slice(lineStart, blockEnd).split('\n')
    const outLines = lines.map(line => {
      if (action.prefix.startsWith('#')) {
        const cleaned = line.replace(/^#{1,6}\s+/, '')
        return line.startsWith(action.prefix) ? cleaned : action.prefix + cleaned
      }
      return line.startsWith(action.prefix) ? line.slice(action.prefix.length) : action.prefix + line
    })
    const rep = outLines.join('\n')
    nextContent = content.slice(0, lineStart) + rep + content.slice(blockEnd)
    nextStart = lineStart
    nextEnd = lineStart + rep.length
  } else if (action.type === 'link') {
    const label = hasSel ? selectedText : 'texto'
    const rep = `[${label}](https://)`
    nextContent = content.slice(0, selStart) + rep + content.slice(selEnd)
    if (hasSel) {
      nextStart = selStart + label.length + 3
      nextEnd = nextStart + 'https://'.length
    } else {
      nextStart = selStart + 1
      nextEnd = nextStart + label.length
    }
  } else if (action.type === 'color') {
    const color = (action.color || '').trim()
    const inner = hasSel ? selectedText : (action.placeholder || 'texto')
    const sameOpen = color ? `<span style="color:${color}">` : ''
    const anySpanMatch = selectedText.match(/^<span\s+style="color:[^"]+">([\s\S]*?)<\/span>$/i)
    if (!color) {
      const un = anySpanMatch ? anySpanMatch[1] : selectedText
      nextContent = content.slice(0, selStart) + un + content.slice(selEnd)
      nextStart = selStart
      nextEnd = nextStart + un.length
    } else if (hasSel && selectedText.startsWith(sameOpen) && selectedText.endsWith('</span>') && selectedText.length > sameOpen.length + 7) {
      const un = selectedText.slice(sameOpen.length, selectedText.length - 7)
      nextContent = content.slice(0, selStart) + un + content.slice(selEnd)
      nextStart = selStart
      nextEnd = nextStart + un.length
    } else {
      const cleanInner = anySpanMatch ? anySpanMatch[1] : inner
      const rep = `${sameOpen}${cleanInner}</span>`
      nextContent = content.slice(0, selStart) + rep + content.slice(selEnd)
      nextStart = selStart + sameOpen.length
      nextEnd = nextStart + cleanInner.length
    }
  } else if (action.type === 'align') {
    const align = (action.align || 'left').trim()
    const lineStart = content.lastIndexOf('\n', selStart - 1) + 1
    const lineEndIdx = content.indexOf('\n', selEnd)
    const blockEnd = lineEndIdx === -1 ? content.length : lineEndIdx
    const block = content.slice(lineStart, blockEnd)
    const openTag = `<div style="text-align:${align}">`
    const closeTag = `</div>`
    const existingMatch = block.match(/^<div\s+style="text-align:(left|center|right|justify)">([\s\S]*?)<\/div>$/i)
    let rep
    if (existingMatch && existingMatch[1].toLowerCase() === align.toLowerCase()) {
      rep = existingMatch[2]
    } else {
      const innerBlock = existingMatch ? existingMatch[2] : (block || (action.placeholder || 'texto'))
      rep = `${openTag}${innerBlock}${closeTag}`
    }
    nextContent = content.slice(0, lineStart) + rep + content.slice(blockEnd)
    nextStart = lineStart
    nextEnd = lineStart + rep.length
  } else if (action.type === 'insert') {
    nextContent = content.slice(0, selStart) + action.text + content.slice(selEnd)
    const off = action.cursorOffset ?? action.text.length
    nextStart = selStart + off
    nextEnd = nextStart
  }

  activePage.value.content = nextContent
  tableMenuOpen.value = false
  zoneMenu.value.open = false
  scheduleSave()
  await nextTick()
  el.focus()
  el.setSelectionRange(nextStart, nextEnd)
}

const onEditorPaste = async (e) => {
  if (!activePage.value) return
  const items = e.clipboardData?.items
  if (!items) return

  for (const item of items) {
    if (item.type && item.type.startsWith('image/')) {
      e.preventDefault()
      const blob = item.getAsFile()
      if (!blob) return
      const ext = item.type.split('/')[1]?.split('+')[0] || 'png'
      const file = new File([blob], `pegado.${ext}`, { type: item.type })

      saveStatus.value = 'Subiendo imagen...'
      const fd = new FormData()
      fd.append('file', file)
      fd.append('page_id', String(activePage.value.id))

      const res = await fetch('/api/upload', { method: 'POST', body: fd })

if (!res.ok) {
        saveStatus.value = 'Error al subir'
        return
      }
      const info = await res.json()
      await applyFormatAction({ type: 'insert', text: `\n![${info.original}](${info.url})\n` })
      saveStatus.value = 'Guardado'
      return
    }
  }
}

const isFileDraggingOver = ref(false)
let dragDepth = 0

const hasExternalFiles = (e) => {
  const dt = e?.dataTransfer
  if (!dt) return false
  if (dt.files && dt.files.length > 0) return true
  if (dt.items && Array.from(dt.items).some((it) => it.kind === 'file')) return true
  const types = Array.from(dt.types || [])
  return types.includes('Files') || types.includes('public.file-url')
}

const extractDroppedFiles = (dt) => {
  if (!dt) return []
  if (dt.files && dt.files.length > 0) return Array.from(dt.files)
  if (dt.items && dt.items.length > 0) {
    return Array.from(dt.items)
      .filter((it) => it.kind === 'file')
      .map((it) => (typeof it.getAsFile === 'function' ? it.getAsFile() : null))
      .filter(Boolean)
  }
  return []
}


const ingestFilesToNote = async (fileList) => {
  if (!activePage.value) {
    saveStatus.value = 'Abre una nota para adjuntar'
    return
  }
  const files = Array.from(fileList || []).filter((f) => f && typeof f.arrayBuffer === 'function')
  if (!files.length) {
    saveStatus.value = 'Sin archivo válido'
    return
  }

  for (const file of files) {
    const safeOrigName = (file.name && file.name.trim()) ? file.name.trim() : `adjunto-${Date.now()}`
    saveStatus.value = `Subiendo ${safeOrigName}...`

    try {
      const buf = await file.arrayBuffer()
      const cleanFile = new File([buf], safeOrigName, {
        type: file.type || 'application/octet-stream',
        lastModified: file.lastModified || Date.now(),
      })

      const fd = new FormData()
      fd.append('file', cleanFile, safeOrigName)
      fd.append('page_id', String(activePage.value.id))

      const res = await fetch('/api/upload', { method: 'POST', body: fd })
      if (!res.ok) {
        const errText = (await res.text().catch(() => '')).trim()
        saveStatus.value = `Error al subir (${res.status}${errText ? ': ' + errText.slice(0, 40) : ''})`
        continue
      }
      const info = await res.json()
      const url = info.url || ''
      const label = info.original || safeOrigName
      if (!url) {
        saveStatus.value = 'Error al subir: sin URL'
        continue
      }

      const safeUrl = encodeURI(url)
      const cleanLabel = label.replace(/[\r\n]+/g, ' ').trim()
      const lower = (cleanLabel + ' ' + safeUrl).toLowerCase()
      const mime = (cleanFile.type || '').toLowerCase()

      const isVideo = Boolean(info.is_video)
        || mime.startsWith('video/')
        || /\.(mp4|mov|m4v|webm|mkv|avi|3gp)(?:$|[?#\s])/i.test(lower)

      const isAudio = Boolean(info.is_audio)
        || mime.startsWith('audio/')
        || /\.(mp3|m4a|m4b|wav|ogg|oga|flac|aac|opus|wma|aiff)(?:$|[?#\s])/i.test(lower)

      const isImg = Boolean(info.is_image)
        || mime.startsWith('image/')
        || /\.(png|jpe?g|gif|webp|heic|heif|bmp|svg|avif)(?:$|[?#\s])/i.test(lower)

      const isEpub = /\.epub(?:$|[?#\s])/i.test(lower)

      const snippet = isImg
        ? `\n![${cleanLabel}](${safeUrl})\n`
        : isVideo
          ? `\n[🎬 ${cleanLabel}](${safeUrl})\n`
          : isAudio
            ? `\n[🎵 ${cleanLabel}](${safeUrl})\n`
            : isEpub
              ? `\n[📚 ${cleanLabel}](${safeUrl})\n`
              : `\n[📎 ${cleanLabel}](${safeUrl})\n`

      await applyFormatAction({ type: 'insert', text: snippet })
      saveStatus.value = 'Guardado'
    } catch (err) {
      saveStatus.value = `Error al subir (${err?.message || 'red'})`
    }
  }
}

const onEditorDragEnter = (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  dragDepth += 1
  if (activePage.value) isFileDraggingOver.value = true
}

const onEditorDragOver = (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
  if (activePage.value) isFileDraggingOver.value = true
}

const onEditorDragLeave = (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) isFileDraggingOver.value = false
}

const onEditorDrop = async (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  e.stopPropagation()
  dragDepth = 0
  isFileDraggingOver.value = false
  const files = extractDroppedFiles(e.dataTransfer)
  if (files.length > 0) {
    await ingestFilesToNote(files)
  }
}

const onWindowDragOver = (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
}

const onWindowDrop = async (e) => {
  if (!hasExternalFiles(e)) return
  e.preventDefault()
  dragDepth = 0
  isFileDraggingOver.value = false
  if (activePage.value) {
    const files = extractDroppedFiles(e.dataTransfer)
    if (files.length > 0) await ingestFilesToNote(files)
  }
}

  onMounted(async () => {
    pullTemplatesFromServer(true)
    document.addEventListener('visibilitychange', () => { if (!document.hidden) pullTemplatesFromServer(false) })
    window.addEventListener('focus', () => pullTemplatesFromServer(false))
    setInterval(() => {
      if (!document.hidden) pullTemplatesFromServer(false)
    }, 3000)
    spacesExpanded.value = false
    sidebarPagesExpanded.value = true
    sidebarTagsExpanded.value = false
    sidebarTemplatesExpanded.value = false
    showNewSpaceIcons.value = false
    window.addEventListener('dragover', onWindowDragOver)
    window.addEventListener('drop', onWindowDrop)

    const syncAsyncState = async (openFirstIfEmpty = false) => {
      try {
        await Promise.all([
          typeof loadSpaces === 'function' ? loadSpaces() : Promise.resolve(),
          typeof loadPages === 'function' ? loadPages() : Promise.resolve(),
        ])
        if (openFirstIfEmpty && !activePage.value && Array.isArray(pages.value) && pages.value.length > 0) {
          const firstRoot = pages.value.find(pg => !pg.parent_id) || pages.value[0]
          if (firstRoot) await openPage(firstRoot)
        } else if (!manualModeLock.value && activePage.value && Array.isArray(pages.value)) {
          const updated = pages.value.find(pg => Number(pg.id) === Number(activePage.value.id))
          if (updated && updated.updated_at !== activePage.value.updated_at) {
            activePage.value = { ...activePage.value, ...updated }
          }
        }
      } catch (_) {}
    }

    await syncAsyncState(true)
    setInterval(() => {
      if (!document.hidden) void syncAsyncState(false)
    }, 5000)
  })

onBeforeUnmount(() => {
  if (typeof _livePollTimer !== 'undefined' && _livePollTimer) {
    clearInterval(_livePollTimer)
    _livePollTimer = null
  }
  window.removeEventListener('dragover', onWindowDragOver)
  window.removeEventListener('drop', onWindowDrop)
})

const onEditorKeydown = (e) => {
  const isMod = e.ctrlKey || e.metaKey
  if (isMod && e.key.toLowerCase() === 's') {
    e.preventDefault()
    clearTimeout(saveTimer)
    if (activePage.value) savePageObj(activePage.value)
    return
  }
  if (isMod && e.key.toLowerCase() === 'z') {
    e.preventDefault()
    if (e.shiftKey) redoEdit()
    else undoEdit()
    return
  }
  if (isMod && e.key.toLowerCase() === 'y') {
    e.preventDefault()
    redoEdit()
    return
  }
  if (e.key === 'Enter' && !e.shiftKey && !e.altKey && !e.isComposing && activePage.value) {
    e.preventDefault()
    void applyFormatAction({ type: 'insert', text: '<br>\n', cursorOffset: 5 })
    return
  }
  if (e.key === 'Escape') {
    tableMenuOpen.value = false
    pageContext.value.open = false
    zoneMenu.value.open = false
  }
}

const onGlobalKeydown = (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    mobileTab.value = 'pages'
    nextTick(() => searchInputRef.value?.focus())
  }
}

const attachmentCount = (page) => {
  if (!page || typeof page !== 'object') return 0
  const text = `${page.content || ''}\n${page.attachments_text || ''}`
  const matches = text.match(/\/api\/uploads\/[^\s)\]"']+/gi) || []
  const normalized = matches.map(m => {
    try { return decodeURIComponent(m) } catch { return m }
  })
  return new Set(normalized).size
}

const hasAttachments = (page) => attachmentCount(page) > 0

const triggerImport = () => fileInputRef.value?.click()


const getDescendantPages = (rootId) => {
  if (!rootId || !Array.isArray(pages.value)) return []
  const result = []
  const seen = new Set([String(rootId)])
  const queue = [String(rootId)]
  while (queue.length > 0) {
    const curId = queue.shift()
    for (const item of pages.value) {
      if (!item) continue
      const itemId = String(item.id)
      const parentId = item.parent_id !== null && item.parent_id !== undefined ? String(item.parent_id) : ''
      if (parentId === curId && !seen.has(itemId)) {
        seen.add(itemId)
        result.push(item)
        queue.push(itemId)
      }
    }
  }
  return result
}

const findFocusTargetAfterDelete = (deletedIds, preferredParentId = null, preferredSpaceId = null) => {
  if (!Array.isArray(pages.value) || pages.value.length === 0) return null
  const remaining = pages.value.filter(p => p && !deletedIds.has(Number(p.id)))
  if (!remaining.length) return null

  const byId = new Map(remaining.map(p => [Number(p.id), p]))

  // 1. Subir por la cadena de ancestros hasta encontrar el primer nodo padre superviviente
  let curParentId = preferredParentId !== null && preferredParentId !== undefined ? Number(preferredParentId) : null
  const visited = new Set()
  while (curParentId && !visited.has(curParentId)) {
    visited.add(curParentId)
    if (byId.has(curParentId)) return byId.get(curParentId)
    const orig = pages.value.find(p => p && Number(p.id) === curParentId)
    curParentId = orig && orig.parent_id !== null && orig.parent_id !== undefined ? Number(orig.parent_id) : null
  }

  // 2. Si no tenia padre superviviente, buscar el primer nodo raiz (padre) en su mismo espacio o activo
  const targetSpace = preferredSpaceId !== null && preferredSpaceId !== undefined
    ? Number(preferredSpaceId)
    : (activeSpaceId.value !== 'all' ? Number(activeSpaceId.value) : null)

  const sameSpaceRoots = remaining.filter(p => !p.parent_id && (targetSpace === null || Number(p.space_id) === targetSpace))
  if (sameSpaceRoots.length > 0) return sameSpaceRoots[0]

  const anyRoots = remaining.filter(p => !p.parent_id)
  if (anyRoots.length > 0) return anyRoots[0]

  return remaining[0]
}

const deletePageById = async (pageId) => {
  if (!pageId) return
  const target = Array.isArray(pages.value) ? pages.value.find(x => Number(x.id) === Number(pageId)) : null
  const preferredParentId = target?.parent_id ?? null
  const preferredSpaceId = target?.space_id ?? null
  const descendants = getDescendantPages(pageId)
  const branch = target ? [target, ...descendants] : descendants

  const lockedNodes = branch.filter(n => isNodeLocked(n))
  if (lockedNodes.length > 0) {
    const names = lockedNodes.map(n => `• ${n.title || 'Sin título'}`).join('\n')
    alert(`No se puede eliminar porque hay nodo(s) con el candado cerrado (🔒):\n\n${names}\n\nAbre primero su candado si deseas eliminar esta rama.`)
    return
  }

  const title = target?.title || 'esta página'
  let msg = `¿Eliminar "${title}"?`
  if (descendants.length > 0) {
    const preview = descendants.slice(0, 6).map(d => `• ${d.title || 'Sin título'}`).join('\n')
    const extra = descendants.length > 6 ? `\n... y ${descendants.length - 6} más` : ''
    msg = `⚠️ "${title}" tiene ${descendants.length} nodo(s) dependiente(s) (hijos/nietos):\n\n${preview}${extra}\n\nAl eliminar este nodo se eliminarán también TODOS sus descendientes.\n\n¿Deseas continuar y eliminar toda la rama?`
  }

  if (!confirm(msg)) return

  await api(`/api/pages/${pageId}`, { method: 'DELETE' })
  const deletedIds = new Set(branch.map(n => Number(n.id)))
  deletedIds.add(Number(pageId))
  for (const id of deletedIds) {
    delete histories.value[id]
  }
  const wasActiveDeleted = Boolean(activePage.value && deletedIds.has(Number(activePage.value.id)))
  pageContext.value.open = false
  await loadPages()

  if (wasActiveDeleted) {
    const nextFocus = findFocusTargetAfterDelete(deletedIds, preferredParentId, preferredSpaceId)
    if (nextFocus) {
      await openPage(nextFocus)
    } else {
      activePage.value = null
      mobileTab.value = 'pages'
    }
  }
}
const deletePage = async () => {
  if (!activePage.value) return
  await deletePageById(activePage.value.id)
}

const openKeysModal = async () => {
  generatedKey.value = ''
  keyCopied.value = false
  apiKeys.value = await api('/api/keys')
  showKeysModal.value = true
}

const copySecretValue = async (text) => {
  const val = String(text || '').trim()
  if (!val) return false
  try {
    if (navigator.clipboard && window.isSecureContext && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(val)
      return true
    }
  } catch {}
  try {
    const ta = document.createElement('textarea')
    ta.value = val
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.top = '-9999px'
    ta.style.left = '-9999px'
    document.body.appendChild(ta)
    ta.select()
    ta.setSelectionRange(0, val.length)
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return !!ok
  } catch {
    return false
  }
}

const copyGeneratedKey = async () => {
  if (!generatedKey.value) return
  const ok = await copySecretValue(generatedKey.value)
  if (ok) {
    keyCopied.value = true
    setTimeout(() => { keyCopied.value = false }, 2200)
  }
}

const createApiKey = async () => {
  const res = await api('/api/keys', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: newKeyName.value || 'Token personal' })
  })
  newKeyName.value = ''
  keyCopied.value = false
  generatedKey.value = res.secret_key
  apiKeys.value = await api('/api/keys')
}

const deleteApiKey = async (id) => {
  await api(`/api/keys/${id}`, { method: 'DELETE' })
  apiKeys.value = await api('/api/keys')
}

const quickFilterPreset = ref('')

const parsedSearch = computed(() => {
  const raw = (searchQuery.value || '').trim()
  let statusFilter = ''
  let verifiedFilter = null
  let pinnedFilter = null
  let dateFilter = ''
  let tagFilter = selectedTag.value || ''
  const textTerms = []

  const tokens = raw.split(/\s+/).filter(Boolean)
  for (const tok of tokens) {
    const lower = tok.toLowerCase()
    if (lower.startsWith('#') && lower.length > 1) {
      tagFilter = tok.slice(1)
    } else if (lower.startsWith('estado:') || lower.startsWith('status:')) {
      const val = lower.split(':')[1] || ''
      if (['todo', 'pendiente'].includes(val)) statusFilter = 'todo'
      else if (['doing', 'curso', 'encurso', 'en_curso'].includes(val)) statusFilter = 'doing'
      else if (['done', 'hecho'].includes(val)) statusFilter = 'done'
    } else if (lower.startsWith('verificada:') || lower.startsWith('verified:')) {
      const val = lower.split(':')[1] || ''
      if (['si', 'sí', 'true', '1'].includes(val)) verifiedFilter = true
      else if (['no', 'false', '0'].includes(val)) verifiedFilter = false
    } else if (lower.startsWith('fijada:') || lower.startsWith('pinned:')) {
      const val = lower.split(':')[1] || ''
      if (['si', 'sí', 'true', '1'].includes(val)) pinnedFilter = true
      else if (['no', 'false', '0'].includes(val)) pinnedFilter = false
    } else if (lower.startsWith('fecha:') || lower.startsWith('date:')) {
      dateFilter = (tok.split(':')[1] || '').trim()
    } else {
      textTerms.push(tok)
    }
  }

  return {
    textQuery: textTerms.join(' ').trim(),
    tagFilter,
    statusFilter,
    verifiedFilter,
    pinnedFilter,
    dateFilter
  }
})

const filteredPages = computed(() => {
  const { tagFilter, statusFilter, verifiedFilter, pinnedFilter, dateFilter } = parsedSearch.value
  return applyManualPageOrder(pages.value || []).filter(pg => {
    if (tagFilter && !(pg.tags || []).some(t => t.toLowerCase() === tagFilter.toLowerCase())) {
      return false
    }
    if (statusFilter && pg.status !== statusFilter) {
      return false
    }
    if (verifiedFilter !== null && Boolean(pg.verified) !== verifiedFilter) {
      return false
    }
    if (pinnedFilter !== null && Boolean(pg.pinned) !== pinnedFilter) {
      return false
    }
    if (dateFilter && !(pg.due_date || pg.updated_at || '').startsWith(dateFilter)) {
      return false
    }
    return true
  })
})

const toggleSearchToken = (token) => {
  const parts = (searchQuery.value || '').split(/\s+/).filter(Boolean)
  const idx = parts.findIndex(x => x.toLowerCase() === token.toLowerCase())
  if (idx >= 0) {
    parts.splice(idx, 1)
  } else {
    parts.push(token)
  }
  searchQuery.value = parts.join(' ')
}

const clearAllFilters = () => {
  searchQuery.value = ''
  selectedTag.value = ''
  quickFilterPreset.value = ''
  loadPages()
}

watch(searchQuery, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(async () => {
    const params = new URLSearchParams()
    if (parsedSearch.value.textQuery) params.set('q', parsedSearch.value.textQuery)
    if (activeSpaceId.value && activeSpaceId.value !== 'all') params.set('space_id', activeSpaceId.value)
    if (parsedSearch.value.tagFilter) params.set('tag', parsedSearch.value.tagFilter)
    const qPages = await api(`/api/pages?${params.toString()}`)
    pages.value = typeof applyManualPageOrder === 'function' ? applyManualPageOrder(qPages || []) : (qPages || [])
  }, 180)
})

watch(darkMode, v => localStorage.setItem('bn_dark', v))

const allTags = computed(() => {
  const set = new Set()
  pages.value.forEach(p => (p.tags || []).forEach(t => set.add(t)))
  return Array.from(set).sort()
})

const pageStats = computed(() => {
  const raw = activePage.value?.content || ''
  const words = raw.trim() ? raw.trim().split(/\s+/).length : 0
  const mins = Math.max(1, Math.ceil(words / 200))
  return { words, mins }
})

const renderedMarkdown = computed(() => {
  if (!activePage.value) return ('').replace(/(<h[1-6][^>]*>|<li[^>]*>|<p[^>]*>)([\s\S]*?)(<\/h[1-6]>|<\/li>|<\/p>)/g, (_, openT, body, closeT) => openT + formatInlineMarkdown(body) + closeT)
  const withWikiLinks = (activePage.value.content || '').replace(
    /\[\[([^\]]+)\]\]/g,
    (_, targetTitle) => {
      const clean = targetTitle.trim()
      return `<a href="#wiki-${encodeURIComponent(clean.toLowerCase())}" class="wiki-link" data-wiki-title="${clean.replace(/"/g, '&quot;')}">${clean}</a>`
    }
  )
  const withTags = withWikiLinks.replace(
    /(^|\s)(#[a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+(?:\/[a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+)*)/g,
    '$1<span class="tag-pill">$2</span>'
  )
  let html = sanitizeHTML(marked.parse(withTags))
  html = html.replace(
    /<a\b([^>]*\bhref="([^"]+\.(?:mp3|m4a|m4b|wav|ogg|oga|flac|aac|opus)(?:\?[^"]*)?)"[^>]*)>([\s\S]*?)<\/a>/gi,
    (_, attrs, href, inner) => `<a${attrs} target="_blank" rel="noopener noreferrer">${inner}</a><div class="audio-embed-wrap"><audio controls preload="metadata" src="${href}"></audio></div>`
  )
  let tIdx = 0
  return html.replace(/<input([^>]*type=["']checkbox["'][^>]*)>/gi, (_, attrs) => {
    const cleanedAttrs = attrs.replace(/\sdisabled(?:=["'][^"']*["'])?/gi, '')
    const idx = tIdx++
    return `<input${cleanedAttrs} class="preview-task-chk" data-task-idx="${idx}">`
  })
})

const toggleMarkdownTaskAt = async (targetIdx) => {
  if (!activePage.value) return
  const raw = activePage.value.content || ''
  const lines = raw.split('\n')
  let inFence = false
  let currentTask = 0
  let changed = false

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (/^\s*(```|~~~)/.test(line)) {
      inFence = !inFence
      continue
    }
    if (inFence) continue

    const m = line.match(/^(\s*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\]\s*.*)$/)
    if (m) {
      if (currentTask === targetIdx) {
        const nextMark = m[2].toLowerCase() === 'x' ? ' ' : 'x'
        lines[i] = `${m[1]}${nextMark}${m[3]}`
        changed = true
        break
      }
      currentTask++
    }
  }

  if (!changed) return
  const nextContent = lines.join('\n')
  recordUndo(activePage.value.id, raw, raw.length, raw.length, true)
  activePage.value.content = nextContent
  clearTimeout(saveTimer)
  await savePageObj(activePage.value)
}

const onPreviewClick = async (e) => {
  const chk = e.target.closest('input.preview-task-chk')
  if (chk) {
    const idx = Number(chk.getAttribute('data-task-idx'))
    if (!Number.isNaN(idx)) {
      await toggleMarkdownTaskAt(idx)
    }
    return
  }

  const link = e.target.closest('.wiki-link')
  if (!link) return
  e.preventDefault()
  const titleTarget = (link.getAttribute('data-wiki-title') || '').toLowerCase()
  const match = pages.value.find(p => (p.title || '').toLowerCase() === titleTarget)
  if (match) openPage(match)
}

const safeGetRangeDates = (p) => {
  try {
    if (typeof getPageRangeDates === 'function') return getPageRangeDates(p)
  } catch {}
  return { start: null, due: null, startLabel: '', dueLabel: '' }
}

const safeGetUrgencyInfo = (p) => {
  try {
    if (typeof getTimelineUrgencyInfo === 'function') return getTimelineUrgencyInfo(p)
  } catch {}
  return { phase: 'green', pct: 0, colorHex: '#10b981', bgTint: 'rgba(16, 185, 129, 0.20)' }
}

const getUrgencyColorRank = (p) => {
  const info = safeGetUrgencyInfo(p)
  const phase = String(info?.phase || '').toLowerCase()
  if (phase === 'red') return 1
  if (phase === 'orange') return 2
  if (phase === 'green') return 3
  if (phase === 'upcoming' || phase === 'blue') return 4
  return 5
}

const toSortTimestamp = (val, fallbackObj) => {
  try {
    if (val instanceof Date && Number.isFinite(val.getTime())) return val.getTime()
    if (typeof val === 'number' && Number.isFinite(val)) return val
    if (typeof val === 'string' && val.trim()) {
      const s = val.trim()
      if (typeof parseAnyDateObj === 'function') {
        const p = parseAnyDateObj(s)
        if (p instanceof Date && Number.isFinite(p.getTime())) return p.getTime()
      }
      const dmy = s.match(/^(\d{1,2})[\/\-](\d{1,2})[\/\-](\d{4})$/)
      if (dmy) {
        const dt = new Date(Number(dmy[3]), Number(dmy[2]) - 1, Number(dmy[1]))
        if (Number.isFinite(dt.getTime())) return dt.getTime()
      }
      const parsed = Date.parse(s)
      if (Number.isFinite(parsed)) return parsed
    }
    if (fallbackObj instanceof Date && Number.isFinite(fallbackObj.getTime())) {
      return fallbackObj.getTime()
    }
  } catch {}
  return Number.MAX_SAFE_INTEGER
}

const sortPagesByColorAndDate = (list, order = 'asc') => {
  if (!Array.isArray(list)) return []
  const dir = order === 'desc' ? -1 : 1
  return [...list].sort((a, b) => {
    const ra = getUrgencyColorRank(a)
    const rb = getUrgencyColorRank(b)
    if (ra !== rb) return ra - rb

    const raDate = safeGetRangeDates(a)
    const rbDate = safeGetRangeDates(b)

    const dueA = toSortTimestamp(raDate?.due ?? a?.due_date ?? raDate?.dueLabel, raDate?.due)
    const dueB = toSortTimestamp(rbDate?.due ?? b?.due_date ?? rbDate?.dueLabel, rbDate?.due)
    if (dueA !== dueB) return (dueA - dueB) * dir

    const startA = toSortTimestamp(raDate?.start ?? a?.start_date ?? raDate?.startLabel, raDate?.start)
    const startB = toSortTimestamp(rbDate?.start ?? b?.start_date ?? rbDate?.startLabel, rbDate?.start)
    if (startA !== startB) return (startA - startB) * dir

    return ((Number(a?.id) || 0) - (Number(b?.id) || 0)) * dir
  })
}

const kbCardRange = (item) => {
  try {
    if (typeof getPageRangeDates === 'function') {
      const r = getPageRangeDates(item)
      if (r && typeof r === 'object') {
        return {
          startLabel: r.startLabel || '',
          dueLabel: r.dueLabel || '',
          start: r.start || null,
          due: r.due || null
        }
      }
    }
  } catch {}
  const d = item?.due_date ? String(item.due_date).slice(0, 10) : ''
  return { startLabel: d, dueLabel: d, start: null, due: null }
}

const kbCardUrgency = (item) => {
  try {
    if (typeof getTimelineUrgencyInfo === 'function') {
      const u = getTimelineUrgencyInfo(item)
      if (u && typeof u === 'object') {
        return {
          phase: u.phase || 'green',
          pct: Number.isFinite(Number(u.pct)) ? Number(u.pct) : 0,
          colorHex: u.colorHex || '#10b981',
          bgTint: u.bgTint || 'rgba(16, 185, 129, 0.20)'
        }
      }
    }
  } catch {}
  return { phase: 'green', pct: 0, colorHex: '#10b981', bgTint: 'rgba(16, 185, 129, 0.20)' }
}

const kanbanColumns = computed(() => {
  if (typeof tlRangesState !== 'undefined' && tlRangesState) {
    void tlRangesState.value
  }
  const base = Array.isArray(filteredPages?.value) ? filteredPages.value : []
  const byManualThenDefault = (list) => sortPagesByColorAndDate(list, 'asc')
  return [
    { id: 'todo', label: 'Pendiente', items: byManualThenDefault(base.filter(p => p && p.status === 'todo')) },
    { id: 'doing', label: 'En curso', items: byManualThenDefault(base.filter(p => p && p.status === 'doing')) },
    { id: 'done', label: 'Hecho', items: byManualThenDefault(base.filter(p => p && p.status === 'done')) }
  ]
})

const setPageStatus = async (page, status) => {
  page.status = status
  await savePageObj(page)
}

const calendarSortOrder = ref('desc')

const toggleCalendarSortOrder = () => {
  calendarSortOrder.value = calendarSortOrder.value === 'asc' ? 'desc' : 'asc'
}

const getChronologicalSortKey = (p) => {
  const r = typeof getPageRangeDates === 'function' ? getPageRangeDates(p) : null
  const dueTs = Number.isFinite(r?.due?.getTime?.()) ? r.due.getTime() : Number.MAX_SAFE_INTEGER
  const startTs = Number.isFinite(r?.start?.getTime?.()) ? r.start.getTime() : dueTs
  return { dueTs, startTs, idNum: Number(p?.id) || 0 }
}

const sortPagesChronologically = (list, order = 'asc') => {
  const dir = order === 'desc' ? -1 : 1
  return [...list].sort((a, b) => {
    const ka = getChronologicalSortKey(a)
    const kb = getChronologicalSortKey(b)
    if (ka.dueTs !== kb.dueTs) return (ka.dueTs - kb.dueTs) * dir
    if (ka.startTs !== kb.startTs) return (ka.startTs - kb.startTs) * dir
    return (ka.idNum - kb.idNum) * dir
  })
}

const calendarPages = computed(() => {
  void tlRangesState.value
  return sortPagesByColorAndDate(filteredPages.value, 'asc')
})

const timelineSortOrder = ref('asc')
const timelineZoom = ref('days')
const timelineScrollRef = ref(null)

const toggleTimelineSortOrder = () => {
  timelineSortOrder.value = timelineSortOrder.value === 'asc' ? 'desc' : 'asc'
}

const parseAnyDateObj = (raw) => {
  if (!raw) return null
  const s = String(raw).trim()
  const dmy = s.match(/^(\d{2})\/(\d{2})\/(\d{4})$/)
  if (dmy) return new Date(Number(dmy[3]), Number(dmy[2]) - 1, Number(dmy[1]))
  const iso = s.match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (iso) return new Date(Number(iso[1]), Number(iso[2]) - 1, Number(iso[3]))
  return null
}

const toLocalMidnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate())

const addDaysLocal = (d, days) => {
  const copy = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  copy.setDate(copy.getDate() + days)
  return copy
}

const diffDaysLocal = (a, b) => {
  const msPerDay = 86400000
  const utcA = Date.UTC(a.getFullYear(), a.getMonth(), a.getDate())
  const utcB = Date.UTC(b.getFullYear(), b.getMonth(), b.getDate())
  return Math.round((utcA - utcB) / msPerDay)
}

const fmtShortDay = (d) => {
  const dias = ['Dom', 'Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb']
  const dd = String(d.getDate()).padStart(2, '0')
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  return `${dias[d.getDay()]} ${dd}/${mm}`
}

const fmtMonthLabel = (d) => {
  const meses = ['Ene', 'Feb', 'Mar', 'Abr', 'May', 'Jun', 'Jul', 'Ago', 'Sep', 'Oct', 'Nov', 'Dic']
  return `${meses[d.getMonth()]} ${d.getFullYear()}`
}

const timelineDayWidth = computed(() => {
  if (timelineZoom.value === 'months') return 28
  if (timelineZoom.value === 'weeks') return 56
  return 92
})

const timelineRange = computed(() => {
  const today = toLocalMidnight(parseAnyDateObj(todayISO()) || new Date())
  let minD = addDaysLocal(today, -14)
  let maxD = addDaysLocal(today, 45)

  for (const p of filteredPages.value) {
    const dt = parseAnyDateObj(p.due_date || p.updated_at?.slice(0, 10))
    if (dt) {
      const m = toLocalMidnight(dt)
      if (m < minD) minD = addDaysLocal(m, -5)
      if (m > maxD) maxD = addDaysLocal(m, 10)
    }
  }

  const totalDays = Math.max(30, diffDaysLocal(maxD, minD) + 1)
  const days = []
  for (let i = 0; i < totalDays; i++) {
    const cur = addDaysLocal(minD, i)
    const isToday = diffDaysLocal(cur, today) === 0
    days.push({
      index: i,
      dateObj: cur,
      label: fmtShortDay(cur),
      monthLabel: fmtMonthLabel(cur),
      isToday,
      isWeekend: cur.getDay() === 0 || cur.getDay() === 6
    })
  }

  const todayOffsetPx = diffDaysLocal(today, minD) * timelineDayWidth.value
  return { startDate: minD, totalDays, days, todayOffsetPx }
})

const timelineTrackWidthPx = computed(() =>
  timelineRange.value.totalDays * timelineDayWidth.value
)

const TL_PERSIST_KEY = 'bearnotes_tl_ranges_v1'
const tlRangesState = ref((() => {
  try { return JSON.parse(localStorage.getItem(TL_PERSIST_KEY) || '{}') || {} }
  catch { return {} }
})())
const saveTlRange = (id, startStr, dueStr) => {
  if (id === undefined || id === null) return
  const next = { ...tlRangesState.value, [String(id)]: { start: startStr, due: dueStr } }
  tlRangesState.value = next
  try { localStorage.setItem(TL_PERSIST_KEY, JSON.stringify(next)) } catch {}
}

const draggingTimelinePageId = ref(null)
const dragTimelineMode = ref(null) // 'move' | 'resize-left' | 'resize-right'
const dragTimelineDeltaDays = ref(0)
let tlDragStartX = 0
let tlDragBaseStart = null
let tlDragBaseDue = null
let tlDragMoved = false

const formatDateObjToISO = (d) => {
  const yyyy = d.getFullYear()
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  return `${yyyy}-${mm}-${dd}`
}


const getTimelineUrgencyInfo = (p) => {
  try {
    const effStart = typeof getEffectiveStartDate === 'function' ? getEffectiveStartDate(p) : null
    const effDue = typeof getEffectiveDueDate === 'function' ? getEffectiveDueDate(p) : null
    const range = typeof getPageRangeDates === 'function' ? getPageRangeDates(p) : null

    const isDraggingThis = typeof draggingTimelinePageId !== 'undefined'
      && draggingTimelinePageId.value !== null
      && String(draggingTimelinePageId.value) === String(p?.id)

    const sObj = isDraggingThis && effStart instanceof Date
      ? effStart
      : (range?.start || (typeof getStartTimelineDate === 'function' ? getStartTimelineDate(p) : new Date()))
    const eObj = isDraggingThis && effDue instanceof Date
      ? effDue
      : (range?.due || (typeof getDueTimelineDate === 'function' ? getDueTimelineDate(p) : sObj))

    const startMid = toLocalMidnight(sObj instanceof Date ? sObj : (parseAnyDateObj(sObj) || new Date()))
    const dueMid = toLocalMidnight(eObj instanceof Date ? eObj : (parseAnyDateObj(eObj) || startMid))
    const todayRaw = parseAnyDateObj(typeof todayISO === 'function' ? todayISO() : new Date()) || new Date()
    const todayMid = toLocalMidnight(todayRaw)
    const dayMs = 86400000

    const sTime = Number.isFinite(startMid?.getTime?.()) ? startMid.getTime() : todayMid.getTime()
    const dTime = Number.isFinite(dueMid?.getTime?.()) ? Math.max(sTime, dueMid.getTime()) : sTime
    const tTime = Number.isFinite(todayMid?.getTime?.()) ? todayMid.getTime() : sTime

    const daysToStart = Math.round((sTime - tTime) / dayMs)
    const remainingDays = Math.round((dTime - tTime) / dayMs)
    const totalSpanDays = Math.max(1, Math.round((dTime - sTime) / dayMs))
    const elapsedDays = Math.round((tTime - sTime) / dayMs)

    if (tTime < sTime) {
      const startLabel = daysToStart === 1
        ? 'falta 1 día para comenzar'
        : `faltan ${daysToStart} días para comenzar`
      return {
        pct: 0,
        phase: 'upcoming',
        colorHex: '#38bdf8',
        bgTint: 'rgba(56, 189, 248, 0.18)',
        remainingDays,
        daysToStart,
        countdownLabel: startLabel
      }
    }

    let pct = Math.round((elapsedDays / totalSpanDays) * 100)
    if (tTime <= sTime) {
      pct = 1
    } else if (tTime >= dTime) {
      pct = 100
    } else {
      pct = Math.max(1, Math.min(100, pct))
    }

    let phase = 'green'
    let colorHex = '#10b981'
    let bgTint = 'rgba(16, 185, 129, 0.20)'
    if (pct >= 75 || remainingDays <= 1) {
      phase = 'red'
      colorHex = '#ef4444'
      bgTint = 'rgba(239, 68, 68, 0.22)'
    } else if (pct >= 40) {
      phase = 'orange'
      colorHex = '#f97316'
      bgTint = 'rgba(249, 115, 22, 0.22)'
    }

    let countdownLabel = ''
    if (remainingDays > 1) {
      countdownLabel = `falta ${remainingDays} días para vencimiento`
    } else if (remainingDays === 1) {
      countdownLabel = 'falta 1 día para vencimiento'
    } else if (remainingDays === 0) {
      countdownLabel = 'vence hoy'
    } else {
      const overdue = Math.abs(remainingDays)
      countdownLabel = `vencido hace ${overdue} ${overdue === 1 ? 'día' : 'días'}`
    }

    return {
      pct,
      phase,
      colorHex,
      bgTint,
      remainingDays,
      daysToStart: 0,
      countdownLabel
    }
  } catch {
    return {
      pct: 0,
      phase: 'green',
      colorHex: '#10b981',
      bgTint: 'rgba(16, 185, 129, 0.20)',
      remainingDays: 0,
      daysToStart: 0,
      countdownLabel: ''
    }
  }
}


const getStartTimelineDate = (p) => {
  const entry = tlRangesState.value?.[String(p.id)]
  const rawStart = parseAnyDateObj(p.start_date || entry?.start)
  if (rawStart) return toLocalMidnight(rawStart)
  const rawDue = parseAnyDateObj(p.due_date || entry?.due)
  if (rawDue) return toLocalMidnight(rawDue)
  const rawUpd = parseAnyDateObj(p.updated_at?.slice(0, 10))
  if (rawUpd) return toLocalMidnight(rawUpd)
  return toLocalMidnight(parseAnyDateObj(todayISO()) || new Date())
}

const getDueTimelineDate = (p) => {
  const start = getStartTimelineDate(p)
  const entry = tlRangesState.value?.[String(p.id)]
  const rawDue = parseAnyDateObj(p.due_date || entry?.due)
  if (!rawDue) return start
  const dueMid = toLocalMidnight(rawDue)
  return dueMid < start ? start : dueMid
}

const getEffectiveStartDate = (p) => {
  const baseStart = getStartTimelineDate(p)
  const baseDue = getDueTimelineDate(p)
  if (draggingTimelinePageId.value === p.id) {
    if (dragTimelineMode.value === 'resize-left') {
      const candidate = addDaysLocal(baseStart, dragTimelineDeltaDays.value)
      return candidate > baseDue ? baseDue : candidate
    }
    if (dragTimelineMode.value === 'move') {
      return addDaysLocal(baseStart, dragTimelineDeltaDays.value)
    }
  }
  return baseStart
}

const getEffectiveDueDate = (p) => {
  const baseStart = getStartTimelineDate(p)
  const baseDue = getDueTimelineDate(p)
  if (draggingTimelinePageId.value === p.id) {
    if (dragTimelineMode.value === 'resize-right') {
      const candidate = addDaysLocal(baseDue, dragTimelineDeltaDays.value)
      return candidate < baseStart ? baseStart : candidate
    }
    if (dragTimelineMode.value === 'move') {
      return addDaysLocal(baseDue, dragTimelineDeltaDays.value)
    }
  }
  return baseDue
}

const onTimelinePointerMove = (e) => {
  if (draggingTimelinePageId.value === null) return
  const dx = e.clientX - tlDragStartX
  if (Math.abs(dx) > 4) tlDragMoved = true
  dragTimelineDeltaDays.value = Math.round(dx / timelineDayWidth.value)
}

const finishTimelinePointerDrag = async () => {
  const pageId = draggingTimelinePageId.value
  if (pageId === null) return
  window.removeEventListener('pointermove', onTimelinePointerMove)
  window.removeEventListener('pointerup', finishTimelinePointerDrag)
  window.removeEventListener('pointercancel', finishTimelinePointerDrag)

  const mode = dragTimelineMode.value
  const delta = dragTimelineDeltaDays.value
  const moved = tlDragMoved
  const baseStart = tlDragBaseStart
  const baseDue = tlDragBaseDue

  draggingTimelinePageId.value = null
  dragTimelineMode.value = null
  dragTimelineDeltaDays.value = 0
  tlDragBaseStart = null
  tlDragBaseDue = null

  const pool = (typeof pages !== 'undefined' && pages.value ? pages.value : filteredPages.value)
  const targetPage = pool.find((item) => item.id === pageId)
  if (!targetPage) {
    tlDragMoved = false
    return
  }

  if (!moved || delta === 0) {
    if (!moved) openPage(targetPage)
    setTimeout(() => { tlDragMoved = false }, 0)
    return
  }

  let finalStart = null
  let finalDue = null
  if (mode === 'resize-left' && baseStart && baseDue) {
    let nextStart = addDaysLocal(baseStart, delta)
    if (nextStart > baseDue) nextStart = baseDue
    finalStart = formatDateDDMMYYYY(formatDateObjToISO(nextStart))
    finalDue = formatDateDDMMYYYY(formatDateObjToISO(baseDue))
  } else if (mode === 'resize-right' && baseStart && baseDue) {
    let nextDue = addDaysLocal(baseDue, delta)
    if (nextDue < baseStart) nextDue = baseStart
    finalStart = formatDateDDMMYYYY(formatDateObjToISO(baseStart))
    finalDue = formatDateDDMMYYYY(formatDateObjToISO(nextDue))
  } else if (mode === 'move' && baseStart && baseDue) {
    const nextStart = addDaysLocal(baseStart, delta)
    const nextDue = addDaysLocal(baseDue, delta)
    finalStart = formatDateDDMMYYYY(formatDateObjToISO(nextStart))
    finalDue = formatDateDDMMYYYY(formatDateObjToISO(nextDue))
  }

  if (finalStart && finalDue) {
    syncPageRangeImmediate(targetPage, finalStart, finalDue)
    if (typeof savePageObj === 'function') {
      await savePageObj(targetPage)
    }
    syncPageRangeImmediate(targetPage, finalStart, finalDue)
  }

  setTimeout(() => { tlDragMoved = false }, 0)
}

const beginTimelineDrag = (e, p, mode) => {
  if (e.button !== undefined && e.button !== 0) return
  e.preventDefault()
  draggingTimelinePageId.value = p.id
  dragTimelineMode.value = mode
  dragTimelineDeltaDays.value = 0
  tlDragStartX = e.clientX
  tlDragMoved = false
  tlDragBaseStart = getStartTimelineDate(p)
  tlDragBaseDue = getDueTimelineDate(p)
  window.addEventListener('pointermove', onTimelinePointerMove)
  window.addEventListener('pointerup', finishTimelinePointerDrag)
  window.addEventListener('pointercancel', finishTimelinePointerDrag)
}

const handleTimelineBarClick = (p) => {
  if (!tlDragMoved) {
    openPage(p)
  }
}

watch(workspaceView, async (val) => {
  if (val === 'timeline') {
    timelineZoom.value = 'days'
    await nextTick()
    scrollTimelineToToday()
  }
})

const getPageTimelineStyle = (p) => {
  const start = getEffectiveStartDate(p)
  const end = getEffectiveDueDate(p)
  const dayW = timelineDayWidth.value
  const leftDays = Math.max(0, diffDaysLocal(start, timelineRange.value.startDate))
  const spanDays = Math.max(1, diffDaysLocal(end, start) + 1)
  const wPx = Math.max(dayW, spanDays * dayW)
  return {
    left: `${leftDays * dayW}px`,
    width: `${wPx}px`,
    minWidth: `${wPx}px`
  }
}

const scrollTimelineToToday = () => {
  const el = timelineScrollRef.value
  if (!el) return
  const target = Math.max(0, timelineRange.value.todayOffsetPx - el.clientWidth * 0.35)
  el.scrollTo({ left: target, behavior: 'smooth' })
}

const timelinePages = computed(() => {
  return [...filteredPages.value].sort((a, b) =>
    compareDatesChronologically(
      a.due_date || a.updated_at?.slice(0, 10),
      b.due_date || b.updated_at?.slice(0, 10),
      timelineSortOrder.value
    )
  )
})

onMounted(async () => {
  window.addEventListener('keydown', onGlobalKeydown)
  window.addEventListener('touchend', forceCleanupAllDrags, { passive: true })
  window.addEventListener('touchcancel', forceCleanupAllDrags, { passive: true })
  window.addEventListener('pointerup', forceCleanupAllDrags, { passive: true })
  window.addEventListener('pointercancel', forceCleanupAllDrags, { passive: true })
  window.addEventListener('dragend', forceCleanupAllDrags, { passive: true })
  window.addEventListener('blur', forceCleanupAllDrags, { passive: true })
  await Promise.all([loadSpaces(), loadPages()])

  let _lastSyncAt = 0
  const syncFromServerOnFocus = async () => {
    if (document.visibilityState === 'hidden') return
    if (draggingKanbanId.value || draggingTimelinePageId.value !== null) return
    const now = Date.now()
    if (now - _lastSyncAt < 2500) return
    _lastSyncAt = now
    try {
      await Promise.all([loadSpaces(), loadPages()])
    } catch {}
  }

  let _livePollTimer = null
  const _isUserActivelyTyping = () => {
    const el = document.activeElement
    if (!el) return false
    const tag = (el.tagName || '').toLowerCase()
    if (tag === 'input' && (el.type || '').toLowerCase() === 'date') return false
    return tag === 'input' || tag === 'textarea' || tag === 'select' || Boolean(el.isContentEditable)
  }
  const _pagesSignature = (arr) => {
    if (!Array.isArray(arr)) return ''
    return arr.map(p => [
      p.id, p.space_id, p.parent_id, p.title, p.status,
      p.start_date || '', p.due_date || '', p.updated_at || '',
      p.verified ? 1 : 0, p.pinned ? 1 : 0
    ].join('|')).join('~')
  }
  const _syncRangesFromServer = (arr) => {
    if (typeof tlRangesState === 'undefined' || !tlRangesState.value || !Array.isArray(arr)) return
    const nextMap = { ...tlRangesState.value }
    let changed = false
    for (const p of arr) {
      if (!p || p.id === undefined) continue
      const k = String(p.id)
      const prev = nextMap[k] || {}
      const s = p.start_date || prev.start || ''
      const d = p.due_date || prev.due || ''
      if (prev.start !== s || prev.due !== d) {
        nextMap[k] = { ...prev, start: s, due: d }
        changed = true
      }
    }
    if (changed) tlRangesState.value = nextMap
  }
  const pollServerChanges = async () => {
    if (document.visibilityState === 'hidden') return
    if (draggingKanbanId.value || draggingTimelinePageId.value !== null) return
    if (_isUserActivelyTyping()) return
    try {
      const params = new URLSearchParams()
      if (searchQuery.value) params.set('q', searchQuery.value)
      if (activeSpaceId.value && activeSpaceId.value !== 'all') params.set('space_id', activeSpaceId.value)
      if (selectedTag.value) params.set('tag', selectedTag.value)
      await pullPasitFromServer()
      const rawPages = await api(`/api/pages?${params.toString()}`)
      const serverList = Array.isArray(rawPages) ? rawPages : []
      const ordered = typeof applyManualPageOrder === 'function' ? applyManualPageOrder(serverList) : serverList
      if (_pagesSignature(ordered) !== _pagesSignature(pages.value)) {
        pages.value = ordered
        _syncRangesFromServer(ordered)
        if (activePage.value) {
          const freshActive = ordered.find(item => Number(item.id) === Number(activePage.value.id))
          if (freshActive && !_isUserActivelyTyping()) {
            activePage.value = { ...activePage.value, ...freshActive }
          }
        }
      }
    } catch {}
  }
  _livePollTimer = window.setInterval(pollServerChanges, 1500)

  window.addEventListener('focus', syncFromServerOnFocus)
  document.addEventListener('visibilitychange', syncFromServerOnFocus)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
  window.removeEventListener('touchend', forceCleanupAllDrags)
  window.removeEventListener('touchcancel', forceCleanupAllDrags)
  window.removeEventListener('pointerup', forceCleanupAllDrags)
  window.removeEventListener('pointercancel', forceCleanupAllDrags)
  window.removeEventListener('dragend', forceCleanupAllDrags)
  window.removeEventListener('blur', forceCleanupAllDrags)
})
</script>

<template>
  <div :class="['bn-root', darkMode ? 'dark' : 'light', focusMode ? 'focus-on' : '']" @click="pageContext.open = false; zoneMenu.open = false">
    <div class="top-search-filters-bar">
      <div class="top-search-main">
        <span class="top-search-ico">🔎</span>
        <input
          ref="searchInputRef"
          v-model="searchQuery"
          type="search"
          class="top-search-input"
          placeholder="Buscar notas (#etiqueta, estado:, fijada:, fecha:...)"
          title="Usa #etiqueta, estado:todo|doing|done, verificada:si|no, fijada:si|no o fecha:YYYY-MM-DD"
        />
        <button
          v-if="searchQuery || selectedTag"
          type="button"
          class="tiny-btn"
          @click="clearAllFilters"
        >Limpiar</button>
        <span class="top-search-count">{{ filteredPages.length }} res.</span>
      </div>
      <div class="quick-filter-chips">
        <button
          type="button"
          :class="['q-chip', searchQuery.toLowerCase().includes('estado:todo') ? 'on' : '']"
          @click="toggleSearchToken('estado:todo')"
        >Pendiente</button>
        <button
          type="button"
          :class="['q-chip', searchQuery.toLowerCase().includes('estado:doing') ? 'on' : '']"
          @click="toggleSearchToken('estado:doing')"
        >En curso</button>
        <button
          type="button"
          :class="['q-chip', searchQuery.toLowerCase().includes('estado:done') ? 'on' : '']"
          @click="toggleSearchToken('estado:done')"
        >Hecho</button>
        <button
          type="button"
          :class="['q-chip', searchQuery.toLowerCase().includes('verificada:si') ? 'on' : '']"
          @click="toggleSearchToken('verificada:si')"
        >✅ Verificadas</button>
        <button
          type="button"
          :class="['q-chip', searchQuery.toLowerCase().includes('fijada:si') ? 'on' : '']"
          @click="toggleSearchToken('fijada:si')"
        >📌 Fijadas</button>
        <button
          v-for="tg in allTags.slice(0, 6)"
          :key="tg"
          type="button"
          :class="['q-chip', (searchQuery.toLowerCase().includes(('#' + tg).toLowerCase()) || selectedTag === tg) ? 'on' : '']"
          @click="toggleSearchToken('#' + tg)"
        >#{{ tg }}</button>
        <!-- Chivato de depuración de arrastre (descomentar si hace falta):
        <span class="q-chip on" style="font-family: ui-monospace, monospace; font-size: 0.72rem; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{{ dragDebugMsg }}</span>
        -->
      </div>
    </div>

    <div class="bn-shell">
      <aside :class="['col-spaces', (mobileTab === 'pages' || mobileTab === 'extras') ? 'm-show' : '', mobileTab === 'spaces' ? 'm-spaces-mode' : '', mobileTab === 'pages' ? 'm-pages-mode' : '']">
        <div class="col-head">
          <span class="brand">🐻 BearNotes</span>
          <div class="head-actions">
            <button class="icon-btn" title="API Keys" @click="openKeysModal">🔑</button>
            <button class="icon-btn" title="Tema" @click="darkMode = !darkMode">{{ darkMode ? '☀️' : '🌙' }}</button>
            <button type="button" class="m-btn m-go-view-btn" @click="mobileTab = 'editor'" title="Ir a Vista">✏️ Vista →</button>
          </div>
        </div>

        <div class="col-scroll">
          <div class="m-only-sp-notes m-show-in-spaces" :class="{ 'm-hide-in-extras': mobileTab === 'extras' }">
          <button type="button" class="spaces-collapse-btn" @click="spacesExpanded = !spacesExpanded" :aria-expanded="spacesExpanded"><span class="label-caps" style="margin:0;padding:0;border:none;">ESPACIOS ({{ spaces.length }})</span><span class="collapse-chevron">{{ spacesExpanded ? '▾' : '▸' }}</span></button>
          <div v-show="spacesExpanded" class="spaces-collapsible-body" :style="getCollapsibleBodyStyle('spaces')">
          <div class="search-wrap space-search-wrap">
            <input
              v-model="spaceSearchQuery"
              type="search"
              placeholder="Buscar espacio..."
              class="search-box"
            />
            <button
              v-if="spaceSearchQuery"
              type="button"
              class="clear-search"
              @click="spaceSearchQuery = ''"
            >×</button>
          </div>
          <button :class="['side-btn', activeSpaceId === 'all' ? 'active' : '']" @click="(async () => { activeSpaceId = 'all'; editorMode = 'preview'; manualModeLock = false; await loadPages(); mobileTab = 'pages' })()">
            <span>🌐 Todos los espacios</span>
          </button>

          <template v-for="sp in filteredSpaces" :key="sp.id">
            <div v-if="editingSpaceId === sp.id" class="edit-space-box">
              <div class="edit-space-top">
                <input v-model="editSpaceIcon" class="icon-input" maxlength="4" />
                <input v-model="editSpaceName" class="mini-input" @keyup.enter="saveEditSpace(sp)" />
              </div>
              <div class="icon-picker-row">
                <button v-for="ic in iconChoices" :key="ic" type="button" class="ic-pick" @click="editSpaceIcon = ic">{{ ic }}</button>
              </div>
              <div class="edit-space-btns">
                <button class="primary-sm" @click="saveEditSpace(sp)">Guardar</button>
                <button class="tiny-btn" @click="editingSpaceId = null">Cancelar</button>
              </div>
            </div>

            <div
              v-else
              :data-space-id="sp.id"
              :class="[
                'space-item-row',
                String(activeSpaceId) === String(sp.id) ? 'active' : '',
                dragTargetSpaceId === sp.id ? 'space-drop-target' : '',
                draggingSpaceId === sp.id ? 'dragging' : '',
                dragOverSpaceId === sp.id ? (dragOverSpaceBefore ? 'space-drop-before' : 'space-drop-after') : ''
              ]"
              draggable="true"
              @dragstart="onSpaceDragStart($event, sp)"

              @dragover.prevent="dragOverSpaceId = sp.id; dragOverSpaceBefore = isBeforeElementCenter($event.currentTarget, $event.clientY)"
              @drop.prevent="onSpaceDrop(sp.id, $event)"
            >
              <button
                type="button"
                class="space-drag-handle"
                title="Arrastrar para reordenar espacio"
                @click.stop
                @touchstart="onSpaceTouchStart($event, sp)"
                @touchmove.prevent="onSpaceTouchMove($event)"
                @touchend="onSpaceTouchEnd"
                @touchcancel="onSpaceTouchEnd"
              >⠿</button>
              <button
                type="button"
                class="space-main-btn"
                @click="(async () => { activeSpaceId = sp.id; sidebarPagesExpanded = true; editorMode = 'preview'; manualModeLock = false; await loadPages(); mobileTab = 'pages' })()"
              >
                <span>{{ sp.icon }} {{ sp.name }}</span>
              </button>
              <div class="space-row-actions">
                <button type="button" class="mini-act" title="Renombrar / icono" @click.stop="startEditSpace(sp)">✏️</button>
                <button
                  v-if="spaces.length > 1"
                  type="button"
                  class="mini-act"
                  title="Eliminar espacio"
                  @click.stop="deleteSpace(sp)"
                >🗑️</button>
              </div>
            </div>
          </template>
          </div>

          <div v-show="spacesExpanded" class="create-space-box">
            <div class="create-space-row">
              <button
                type="button"
                class="icon-toggle-btn"
                title="Elegir o cambiar icono"
                @click.stop="showNewSpaceIcons = !showNewSpaceIcons"
              >{{ newSpaceIcon || '📁' }}</button>
              <input v-model="newSpaceName" placeholder="Nuevo espacio..." class="mini-input" @keyup.enter="createSpace" />
              <button class="plus-sm" @click="createSpace" title="Crear espacio">+</button>
            </div>
            <div v-if="showNewSpaceIcons" class="icon-picker-row">
              <button
                v-for="ic in iconChoices"
                :key="ic"
                type="button"
                :class="['ic-pick', newSpaceIcon === ic ? 'sel' : '']"
                @click="newSpaceIcon = ic; showNewSpaceIcons = false"
              >{{ ic }}</button>
            </div>
          </div>

            <div class="tpl-section-head">
          </div>
          <div class="m-only-sp-notes" :class="{ 'm-show-in-pages': mobileTab === 'pages' }">
          <button type="button" class="spaces-collapse-btn" @click="sidebarPagesExpanded = !sidebarPagesExpanded" :aria-expanded="sidebarPagesExpanded">
            <span class="label-caps" style="margin:0;padding:0;border:none;">ARCHIVOS / NOTAS ({{ treePages.length }})</span>
            <span class="collapse-chevron">{{ sidebarPagesExpanded ? '▾' : '▸' }}</span>
          </button>
          <div v-show="sidebarPagesExpanded" class="sidebar-pages-drawer" :style="getCollapsibleBodyStyle('pages')">
        <div class="pages-top">
          <div class="search-wrap">
            <input ref="searchInputRef" v-model="searchQuery" type="search" placeholder="Buscar (Ctrl+K)..." class="search-box" />
            <button v-if="searchQuery" type="button" class="clear-search" @click="searchQuery = ''">×</button>
          </div>
          <button
            type="button"
            :class="['select-mode-btn', selectMode ? 'on' : '']"
            @click="toggleSelectMode"
            title="Seleccionar varias páginas"
          >☑️ {{ selectMode ? selectedCount : '' }}</button>
          <button class="new-page-btn" @click="createPage()" title="Nueva página">+</button>
        </div>

        <div v-if="selectMode || selectedCount > 0" class="bulk-bar">
          <div class="bulk-top" style="display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:nowrap;">
            <strong style="white-space:nowrap;">{{ selectedCount }} sel.</strong>
            <div style="display:flex;align-items:center;gap:4px;flex-shrink:0;">
              <button type="button" class="tiny-btn" style="padding:2px 6px;white-space:nowrap;" @click="selectAllInCurrentSpace" title="Seleccionar todas las páginas del espacio" aria-label="Seleccionar todas las páginas del espacio">☑️ Todas</button>
              <button type="button" class="tiny-btn" style="padding:2px 6px;white-space:nowrap;" @click="clearSelection" title="Cancelar selección" aria-label="Cancelar selección">✖️</button>
            </div>
          </div>
          <div class="bulk-actions">
            <select v-model="targetSpaceId" class="mini-sel bulk-sel" title="Espacio destino para mover">
              <option v-for="s in spaces" :key="s.id" :value="s.id">Mover → {{ s.icon }} {{ s.name }}</option>
            </select>
            <button type="button" class="tiny-btn" :disabled="!selectedCount" @click="bulkMoveToSpace">Mover a</button>
          </div>
          <div class="bulk-actions">
            <select v-model="copyTargetSpaceId" class="mini-sel bulk-sel" title="Espacio destino para copiar">
              <option v-for="s in spaces" :key="s.id" :value="s.id">Copiar → {{ s.icon }} {{ s.name }}</option>
            </select>
            <button type="button" class="tiny-btn" :disabled="!selectedCount" @click="bulkDuplicatePages">Duplicar</button>
            <button type="button" class="tiny-btn" :disabled="!selectedCount" @click="bulkCopyToSpace">Copiar a</button>
            <button type="button" class="tiny-btn danger-btn" :disabled="!selectedCount" @click="bulkDeletePages">Eliminar</button>
          </div>
        </div>

        <div v-if="draggingPageId" class="drag-toolbar">
          <button
            type="button"
            data-drop-root="true"
            :class="['root-drop-zone', dragDropRoot ? 'over' : '']"
          >
            ⬆️ Raíz
          </button>
          <button
            type="button"
            :class="['mode-pill', dragSpaceMode === 'move' ? 'on' : '']"
            @touchstart.stop
            @click.stop="dragSpaceMode = 'move'"
          >Mover a espacio</button>
          <button
            type="button"
            :class="['mode-pill', dragSpaceMode === 'copy' ? 'on' : '']"
            @touchstart.stop
            @click.stop="dragSpaceMode = 'copy'"
          >Copiar a espacio</button>
        </div>

        <div class="col-scroll">
          <div
            v-for="p in treePages"
            :key="p.id"
            :data-page-id="p.id"
            :class="[
              'page-item',
              `depth-${Math.min(p.depth || 0, 3)}`,
              (p.depth || 0) >= 2 ? 'is-grandchild' : '',
              activePage?.id === p.id ? 'selected' : '',
              draggingPageId === p.id ? 'dragging' : '',
              dragTargetPageId === p.id ? 'drop-target' : ''
            ]"
            :style="{ paddingLeft: `${10 + p.depth * 14}px` }"
            @click="openPage(p)"
            @contextmenu.prevent="openPageContext(p, $event.clientX, $event.clientY)"
            @touchstart="onPageTouchStart($event, p)"
            @touchend="cancelLongPress"
            @touchmove="cancelLongPress"
          
            v-show="!isPageHiddenByCollapse(p)">
            <div class="page-item-row">
              <input
                v-if="selectMode"
                type="checkbox"
                class="page-chk"
                :checked="isPageSelected(p.id)"
                @click.stop="toggleSelectPage(p.id)"
              />
              <button
                type="button"
                :class="['drag-handle', isNodeLocked(p) ? 'is-locked' : '']"
                :title="isNodeLocked(p) ? 'Bloqueado (mantén pulsado para abrir el candado)' : 'Arrastrar con el dedo sobre otra página o espacio'"
                @click.stop
                @touchstart="onTouchHandleStart($event, p)"
                @touchmove.prevent="onTouchHandleMove($event)"
                @touchend="onTouchHandleEnd"
                @touchcancel="onTouchHandleEnd"
              >{{ isNodeLocked(p) ? '🔒' : '⠿' }}</button>

              <div class="page-item-title">
                <span v-if="p.pinned">📌 </span>
                <span v-if="p.depth > 0" class="sub-branch">↳ </span>
                <span v-if="p.verified" title="Verificada">✅ </span><span v-if="hasAttachments(p)" class="attach-clip-badge" :title="attachmentCount(p) + (attachmentCount(p) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(p) }}</span>📎</span><sup v-if="subpageCountFor(p.id) > 0" class="subpage-count-sup" :title="subpageCountFor(p.id) + (subpageCountFor(p.id) === 1 ? ' subpágina' : ' subpáginas')">{{ subpageCountFor(p.id) }}</sup><span class="page-title-text">{{ p.title || 'Sin título' }}</span>
              </div>

              <button v-if="pageHasSubpages(p.id)" type="button" class="subpage-tri-btn" :title="isSubpageGroupCollapsed(p.id) ? 'Mostrar subpáginas' : 'Ocultar subpáginas'" @click.stop="toggleSubpageGroup(p.id)">{{ isSubpageGroupCollapsed(p.id) ? '▸' : '▾' }}</button>
                <button
                type="button"
                class="subpage-plus"
                title="Crear subpágina"
                @click.stop="createPage('todo', todayISO(), p.id)"
              >+</button>
            </div>
            <div class="page-item-meta">
              <span class="pill-status">{{ statusLabel(p.status) }}</span>
              <span>{{ formatDateDDMMYYYY(formatDateObjToISO(getStartTimelineDate(p))) }}</span>
            </div>
          </div>
          <div v-if="!treePages.length" class="empty-msg">Sin páginas.</div>
        </div>
          </div>

          </div>
        </div>
          <div class="m-only-tags mobile-tags-after-notes" :class="{ 'm-show-in-pages': mobileTab === 'pages' }">
            <button
              type="button"
              class="spaces-collapse-btn"
              @click="sidebarTagsExpanded = !sidebarTagsExpanded"
              :aria-expanded="sidebarTagsExpanded"
            >
              <span class="label-caps" style="margin:0;padding:0;border:none;">ETIQUETAS ({{ allTags.length }})</span>
              <span class="collapse-chevron">{{ sidebarTagsExpanded ? '▾' : '▸' }}</span>
            </button>
            <div v-show="sidebarTagsExpanded" class="tags-collapsible-body" :style="getCollapsibleBodyStyle('tags')">
              <div class="search-wrap tag-search-wrap">
                <input
                  v-model="tagSearchQuery"
                  type="search"
                  placeholder="Buscar etiqueta..."
                  class="search-box"
                />
                <button
                  v-if="tagSearchQuery"
                  type="button"
                  class="clear-search"
                  @click="tagSearchQuery = ''"
                >×</button>
              </div>
              <button
                v-for="tg in filteredTags"
                :key="tg"
                :class="['side-btn', selectedTag === tg ? 'active' : '']"
                @click="(async () => { selectedTag = selectedTag === tg ? '' : tg; await loadPages(); mobileTab = 'pages' })()"
              >
                <span>#{{ tg }}</span>
              </button>
              <div v-if="!filteredTags.length" class="empty-msg">Sin etiquetas.</div>
            </div>
          </div>
          <div class="m-only-tpl-tags tpl-after-tags-section" :class="{ 'm-show-in-pages': mobileTab === 'pages', 'm-show-in-extras': mobileTab === 'extras' }">
            <div class="section-after-tags-divider"></div>
            <div class="tpl-collapse-header">
              <button
                type="button"
                class="spaces-collapse-btn"
                style="flex:1;"
                @click="sidebarTemplatesExpanded = !sidebarTemplatesExpanded"
                :aria-expanded="sidebarTemplatesExpanded"
              >
                <span class="label-caps" style="margin:0;padding:0;border:none;">PLANTILLAS RÁPIDAS ({{ quickTemplates.length }})</span>
                <span class="collapse-chevron">{{ sidebarTemplatesExpanded ? '▾' : '▸' }}</span>
              </button>

            </div>
            <div v-show="sidebarTemplatesExpanded" class="tpl-collapsible-body" :style="getCollapsibleBodyStyle('templates')">
              <div class="tpl-empty-hint">
                <button type="button" class="tiny-btn" @click="openNewTemplateForm('quick')">+ Crear plantilla</button>
                <button
                  type="button"
                  :class="['tiny-btn', showBaseInSidebar ? 'primary-sm' : '']"
                  @click="toggleBaseInSidebar"
                >{{ showBaseInSidebar ? 'Ocultar plantillas base' : 'Mostrar plantillas base' }}</button>
              </div>
              <template v-if="showBaseInSidebar">
                <div class="tpl-group-label">PLANTILLAS BASE ({{ baseQuickTemplates.length }})</div>
                <div v-if="!baseQuickTemplates.length" class="tpl-group-empty">Sin plantillas base</div>
                <div
                  v-for="btpl in baseQuickTemplates"
                  :key="'base-top-' + btpl.id"
                  class="tpl-side-row"
                >
                  <button
                    type="button"
                    class="side-btn tpl-side-main"
                    @click="createPageFromTemplate(btpl)"
                  >
                    <span>{{ btpl.icon || '📄' }} {{ btpl.label }}</span>
                  </button>
                  <button type="button" class="mini-ic-btn" title="Editar plantilla base" @click.stop="openEditTemplateForm(btpl, 'base')">✎</button>
                  <button type="button" class="mini-ic-btn danger-txt" title="Eliminar plantilla base" @click.stop="deleteQuickTemplate(btpl.id, 'base')">🗑</button>
                </div>
                <div class="tpl-group-divider" role="separator"></div>
              </template>
              <div
                v-for="(tpl, idx) in quickTemplates"
                :key="tpl.id"
                :data-tpl-idx="idx"
                :class="[
                  'tpl-side-row',
                  draggedTemplateIdx === idx ? 'is-dragging' : '',
                  dragOverTemplateIdx === idx && draggedTemplateIdx !== idx ? (dragOverTemplateBefore ? 'tpl-drop-before' : 'tpl-drop-after') : ''
                ]"
                @dragover="onTemplateDragOver(idx, $event)"
                @drop="onTemplateDrop(idx, $event)"
              >
                <span
                  class="tpl-drag-grip"
                  title="Arrastrar para reordenar"
                  @pointerdown="onTemplateGripPointerDown(idx, $event)"
                >⠿</span>
                <button
                  type="button"
                  class="side-btn tpl-side-main"
                  @click="createPageFromTemplate(tpl)"
                >
                  <span>{{ tpl.icon || '📄' }} {{ tpl.label }}</span>
                </button>
                <button type="button" class="mini-ic-btn" title="Editar plantilla" @click.stop="openEditTemplateForm(tpl)">✎</button>
                <button type="button" class="mini-ic-btn danger-txt" title="Eliminar plantilla" @click.stop="deleteQuickTemplate(tpl.id)">🗑</button>
              </div>
            
            </div>
          </div>


        <div class="col-foot">
          <input ref="fileInputRef" type="file" multiple hidden @change="async (e) => { const f = e?.target?.files; if (f?.length) await ingestFilesToNote(f); if (e?.target) e.target.value = '' }" />
                            </div>
              </div>
</aside>

      <section v-if="workspaceView !== 'doc'" :class="['col-pages', mobileTab === 'pages' ? 'm-show' : '']" style="display:none;"></section>

      <main :class="['col-main', mobileTab === 'editor' ? 'm-show' : '']">
        <header
          class="top-viewbar"
          @contextmenu.prevent="openZoneMenu($event.clientX, $event.clientY)"
          @touchstart="onZoneTouchStart"
          @touchend="cancelLongPress"
          @touchmove="cancelLongPress"
        >
          <div class="viewbar-left" style="display:flex;align-items:center;gap:6px;flex:1 1 auto;min-width:0;flex-wrap:wrap;">
            <button class="m-back" @click="mobileTab = 'pages'" title="Ir a Principal">← 🏠 Principal</button>
            <button :class="['v-btn', workspaceView === 'doc' ? 'active' : '']" @click="workspaceView = 'doc'">📄 Doc</button>
            <button :class="['v-btn', workspaceView === 'base' ? 'active' : '']" @click="workspaceView = 'base'">🗃️ Base</button>
            <button :class="['v-btn', workspaceView === 'kanban' ? 'active' : '']" @click="workspaceView = 'kanban'" style="display:inline-flex;align-items:center;gap:5px;"><svg width="15" height="15" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true" style="flex-shrink:0;border-radius:2px;"><rect x="2" y="2" width="60" height="60" rx="6" fill="#E5E7EB"/><rect x="22" y="2" width="20" height="60" fill="#9CA3AF"/><path d="M2 8C2 4.68629 4.68629 2 8 2H22V14H2V8Z" fill="#FB7185"/><rect x="22" y="2" width="20" height="12" fill="#67E8F9"/><path d="M42 2H56C59.3137 2 62 4.68629 62 8V14H42V2Z" fill="#FCD34D"/><rect x="6" y="7" width="12" height="2.5" rx="1.25" fill="#FFFFFF"/><rect x="26" y="7" width="12" height="2.5" rx="1.25" fill="#FFFFFF"/><rect x="46" y="7" width="12" height="2.5" rx="1.25" fill="#FFFFFF"/><path d="M6 20H15L18 23V34H6V20Z" fill="#FBBF24"/><path d="M15 20V23H18L15 20Z" fill="#F59E0B"/><rect x="8.5" y="25.5" width="7" height="1.6" rx="0.8" fill="#D97706"/><rect x="8.5" y="29" width="5.5" height="1.6" rx="0.8" fill="#D97706"/><path d="M27 20H36L39 23V34H27V20Z" fill="#FBBF24"/><path d="M36 20V23H39L36 20Z" fill="#F59E0B"/><rect x="29.5" y="25.5" width="7" height="1.6" rx="0.8" fill="#D97706"/><rect x="29.5" y="29" width="5.5" height="1.6" rx="0.8" fill="#D97706"/><path d="M6 42H15L18 45V56H6V42Z" fill="#FBBF24"/><path d="M15 42V45H18L15 42Z" fill="#F59E0B"/><rect x="8.5" y="47.5" width="7" height="1.6" rx="0.8" fill="#D97706"/><rect x="8.5" y="51" width="5.5" height="1.6" rx="0.8" fill="#D97706"/><path d="M48 42H57L60 45V56H48V42Z" fill="#FBBF24"/><path d="M57 42V45H60L57 42Z" fill="#F59E0B"/><rect x="50.5" y="47.5" width="7" height="1.6" rx="0.8" fill="#D97706"/><rect x="50.5" y="51" width="5.5" height="1.6" rx="0.8" fill="#D97706"/></svg><span>Kanban</span></button>
            <button :class="['v-btn', workspaceView === 'calendar' ? 'active' : '']" @click="workspaceView = 'calendar'">📅 Calendario</button>
            <button :class="['v-btn', workspaceView === 'timeline' ? 'active' : '']" @click="workspaceView = 'timeline'">⏳ Timeline</button>
            </div>
          <div class="viewbar-right-meta" style="display:flex;flex-direction:column;align-items:flex-end;gap:4px;margin-left:auto;flex-shrink:0;">
            <span class="save-label" style="flex-shrink:0;white-space:nowrap;">{{ saveStatus }}</span>
            <span v-if="activePage" class="stats-pill mobile-stats-below" style="flex-shrink:0;white-space:nowrap;">{{ pageStats.words }} pal · {{ pageStats.mins }} min</span>
          </div>

        </header>

        <template v-if="workspaceView === 'doc'">
          <template v-if="activePage">
            <div class="doc-meta-strip">
              <div class="doc-right-modes">
                <button :class="['m-btn', editorMode === 'edit' ? 'active' : '']" @click="editorMode = 'edit'; manualModeLock = true" >Editar</button>
                <button :class="['m-btn', editorMode === 'split' ? 'active' : '']" @click="editorMode = 'split'; manualModeLock = true" >Dividido</button>
                <button :class="['m-btn', editorMode === 'preview' ? 'active' : '']" @click="editorMode = 'preview'; manualModeLock = false" >Vista</button>
              </div>
              <select v-model="activePage.space_id" @change="savePageObj(activePage, { clearParent: true })" class="meta-select" title="Espacio actual">
                <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.icon }} {{ s.name }}</option>
              </select>


              <select
                v-model="activePage.parent_id"
                @change="savePageObj(activePage, { clearParent: activePage.parent_id === null || activePage.parent_id === '' })"
                class="meta-select"
                title="Página padre"
              >
                <option :value="null">Raíz (sin padre)</option>
                <option
                  v-for="cand in pages.filter(x => x.id !== activePage.id)"
                  :key="cand.id"
                  :value="cand.id"
                >↳ {{ attachmentCount(cand) > 0 ? `📎 (${attachmentCount(cand)}) ` : "" }}{{ cand.title }}</option>
              </select>

              <select v-model="activePage.status" @change="savePageObj(activePage)" class="meta-select">
                <option value="todo">Pendiente</option>
                <option value="doing">En curso</option>
                <option value="done">Hecho</option>
              </select>
              <label class="check-inline" title="Fecha de inicio">
                <span>Inicio</span>
                <input type="date" :value="getStartISOForInput(activePage)" @change="onStartDateRangeChange(activePage, $event.target.value)" class="meta-date" />
              </label>
              <label class="check-inline" title="Fecha de fin / vencimiento">
                <span>Fin</span>
                <input type="date" :value="getDueISOForInput(activePage) || dateToISOInput(activePage.due_date)" @change="onEndDateRangeChange(activePage, $event.target.value)" class="meta-date" />
              </label>
              <label class="check-inline">
                <input type="checkbox" v-model="activePage.pinned" @change="savePageObj(activePage)" /> Fijar
              </label>
              <label class="check-inline">
                <input type="checkbox" v-model="activePage.verified" @change="savePageObj(activePage)" /> Verificada
              </label>

            </div>
              <div class="viewbar-right">
                <button type="button" v-if="activePage" class="m-btn" @click="triggerImport" title="Importar / Adjuntar">📥 Adjuntar</button>
                <button
                  v-if="activePage"
                  type="button"
                  :class="['m-btn', shareModalOpen ? 'active' : '']"
                  @click="openShareModal(activePage)"
                  title="Compartir o exportar nota"
                 style="display:inline-flex;align-items:center;gap:6px;"><svg class="share-node-ico" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="18" cy="5" r="2.8" fill="currentColor" stroke="none"/><circle cx="6" cy="12" r="2.8" fill="currentColor" stroke="none"/><circle cx="18" cy="19" r="2.8" fill="currentColor" stroke="none"/><line x1="8.4" y1="10.7" x2="15.6" y2="6.3"/><line x1="8.4" y1="13.3" x2="15.6" y2="17.7"/></svg><span>Compartir</span></button>
                <button type="button" :class="['m-btn', pasitOpen ? 'active' : '']" @click="pasitOpen = !pasitOpen; if (pasitOpen) focusMode = true" title="Abrir tablón de Post-it" style="display:inline-flex;align-items:center;gap:6px;"><span style="display:inline-block;width:13px;height:13px;background:#facc15;border:1.5px solid #ca8a04;border-radius:2px;box-shadow:0 1px 2px rgba(0,0,0,.35);"></span><span>Post-it</span></button>
                <button type="button" :class="['m-btn', focusMode ? 'active' : '']" @click="focusMode = !focusMode" title="Modo foco">🎯 Foco</button>
                <a v-if="activePage" class="m-btn" href="/api/export/zip" title="Exportar ZIP">📦 ZIP</a>
                <button type="button" v-if="activePage" class="m-btn danger-action" @click="deletePage" title="Eliminar nota" aria-label="Eliminar nota">🗑️</button>
              </div>


            <div
              v-if="editorMode !== 'preview'"
              class="fmt-bar"
              @contextmenu.prevent="openZoneMenu($event.clientX, $event.clientY)"
              @touchstart="onZoneTouchStart"
              @touchend="cancelLongPress"
              @touchmove="cancelLongPress"
            >
              <button type="button" class="fmt-chip" :disabled="!canUndo" @mousedown.prevent @click="undoEdit">↶ Deshacer</button>
              <button type="button" class="fmt-chip" :disabled="!canRedo" @mousedown.prevent @click="redoEdit">↷ Rehacer</button>
              <span class="sep"></span>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'linePrefix', prefix: '# ' })">H1</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'linePrefix', prefix: '## ' })">H2</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'linePrefix', prefix: '> ' })">&gt; Cita</button>
              <span class="sep"></span>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '**', after: '**', placeholder: 'texto' })"><strong>B</strong></button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '*', after: '*', placeholder: 'texto' })"><em>I</em></button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '~~', after: '~~', placeholder: 'texto' })"><s>S</s></button>
              <select
                class="fmt-chip fmt-select"
                aria-label="Color de letra"
                title="Color de letra"
                @mousedown.stop
                @change="(e) => { applyFormatAction({ type: 'color', color: e.target.value }); e.target.value = '' }"
              >
                <option value="" disabled selected>Color</option>
                <option value="#4ade80">Verde</option>
                <option value="#fbbf24">Ámbar</option>
                <option value="#f87171">Rojo</option>
                <option value="#38bdf8">Azul</option>
                <option value="#c084fc">Violeta</option>
                <option value="clear">Quitar color</option>
              </select>
              <span class="sep"></span>
              <button type="button" class="fmt-chip" title="Alinear izquierda" @mousedown.prevent @click="applyFormatAction({ type: 'align', align: 'left' })">≡ Izq</button>
              <button type="button" class="fmt-chip" title="Centrar" @mousedown.prevent @click="applyFormatAction({ type: 'align', align: 'center' })">≣ Centro</button>
              <button type="button" class="fmt-chip" title="Alinear derecha" @mousedown.prevent @click="applyFormatAction({ type: 'align', align: 'right' })">≡ Der</button>
              <button type="button" class="fmt-chip" title="Justificar" @mousedown.prevent @click="applyFormatAction({ type: 'align', align: 'justify' })">☰ Just.</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'linePrefix', prefix: '- [ ] ' })">[ ] Tarea</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'linePrefix', prefix: '- ' })">• Lista</button>
              <span class="sep"></span>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="tableMenuOpen = !tableMenuOpen">Tabla ▾</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'link' })">Enlace</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '[[', after: ']]', placeholder: 'Título de página' })">[[Wiki]]</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'insert', text: todayISO() })">Fecha</button>
              <button type="button" class="fmt-chip" title="Salto de línea visible en vista" @mousedown.prevent @click="applyFormatAction({ type: 'insert', text: '<br>\n', cursorOffset: 5 })">↵ Salto</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '`', after: '`', placeholder: 'codigo' })">`code`</button>
              <button type="button" class="fmt-chip" @mousedown.prevent @click="applyFormatAction({ type: 'wrap', before: '```text\n', after: '\n```', placeholder: 'codigo' })">```</button>
            </div>

            <div v-if="activePage && getParentPageForActive()" class="go-parent-link-wrap">

              <button

                type="button"

                class="go-parent-link-btn"

                @mousedown.stop

                @click.stop.prevent="openPage(getParentPageForActive()); editorMode = 'preview'; manualModeLock = false"

              >

                <span>↑</span>

                <span>{{ getParentPageForActive().title || 'Padre' }}</span>

              </button>

            </div>

            <div v-if="activePage && notionSubpagesForActive().length" class="notion-subpages-box">

              <div class="notion-subpages-header">

                <span>Subpáginas ({{ notionSubpagesForActive().length }})</span>

              </div>

              <div class="notion-subpages-grid">

                <button

                  v-for="sp in notionSubpagesForActive()"

                  :key="'notion-sp-' + sp.id"

                  type="button"

                  class="notion-subpage-link"

                  @mousedown.stop

                  @click.stop.prevent="openPage(sp); editorMode = 'preview'; manualModeLock = false"

                >

                  <span class="notion-subpage-doc">📄</span>

                  <span class="notion-subpage-name">{{ sp.title || 'Sin título' }}</span>

                  <span class="notion-subpage-badge">{{ statusLabel(sp.status) }}</span>

                </button>

              </div>

            </div>




            <div :class="['doc-split', `mode-${editorMode}`, { 'is-file-drop': isFileDraggingOver }]" @dragenter="onEditorDragEnter" @dragover="onEditorDragOver" @dragleave="onEditorDragLeave" @drop="onEditorDrop">
              <div v-if="editorMode !== 'preview'" class="edit-pane">
                <textarea
                  ref="editorRef"
                  v-model="activePage.content"
                  @input="onContentInput"
                  @keydown="onEditorKeydown"
                  @paste="onEditorPaste"
                  class="doc-textarea"
                  placeholder="Escribe en Markdown... / es texto normal; usa [[Título]] para enlazar páginas o pega imágenes con Ctrl+V"
                ></textarea>

                <div v-if="tableMenuOpen" class="table-pop" @mousedown.stop @click.stop>
                  <div class="pop-head">
                    <span>Tabla</span>
                    <span>{{ hoverRow > 0 && hoverCol > 0 ? `${hoverRow}×${hoverCol}` : `${tableRows}×${tableCols}` }}</span>
                  </div>
                  <div class="grid-8" @mouseleave="hoverRow = 0; hoverCol = 0">
                    <template v-for="r in gridMaxRows" :key="r">
                      <button
                        v-for="c in gridMaxCols"
                        :key="`${r}-${c}`"
                        type="button"
                        :class="['g-cell', (hoverRow > 0 ? r <= hoverRow && c <= hoverCol : r <= tableRows && c <= tableCols) ? 'on' : '']"
                        @mouseenter="hoverRow = r; hoverCol = c; tableRows = r; tableCols = c"
                        @click="insertCustomTable(r, c)"
                      ></button>
                    </template>
                  </div>
                  <div class="manual-row">
                    <label>Filas <input v-model.number="tableRows" type="number" min="1" max="30" /></label>
                    <label>Cols <input v-model.number="tableCols" type="number" min="1" max="12" /></label>
                    <button type="button" class="primary-sm" @click="insertCustomTable(tableRows, tableCols)">Insertar</button>
                  </div>
                </div>
              </div>

              <article v-if="editorMode !== 'edit'" class="preview-pane" @click="onPreviewClick" v-html="renderedMarkdown"></article>
            </div>
          </template>
          <div v-else class="empty-msg">Crea o selecciona una página.</div>
        </template>

        <div v-else-if="workspaceView === 'base'" class="view-pad">
          <div class="view-header-row">
            <h3>Base de páginas</h3>
            <button class="primary-sm" @click="createPage()">+ Nueva fila</button>
          </div>
          <div class="table-scroll">
            <table class="base-table">
              <thead>
                <tr><th>Título</th><th>Estado</th><th>Fecha</th><th>Verificada</th><th>Acción</th></tr>
              </thead>
              <tbody>
                <tr v-for="p in pages" :key="p.id">
                  <td><span v-if="hasAttachments(p)" class="attach-clip-badge" :title="attachmentCount(p) + (attachmentCount(p) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(p) }}</span>📎</span><strong>{{ p.title }}</strong></td>
                  <td>
                    <select v-model="p.status" @change="savePageObj(p)" class="mini-sel">
                      <option value="todo">Pendiente</option>
                      <option value="doing">En curso</option>
                      <option value="done">Hecho</option>
                    </select>
                  </td>
                  <td>
                    <div style="display:flex; gap:4px; align-items:center; flex-wrap:wrap;">
                      <input type="date" title="Fecha inicio" :value="getStartISOForInput(p)" @change="onStartDateRangeChange(p, $event.target.value)" class="mini-date" />
                      <input type="date" title="Fecha fin" :value="getDueISOForInput(p) || dateToISOInput(p.due_date)" @change="onEndDateRangeChange(p, $event.target.value)" class="mini-date" />
                    </div>
                  </td>
                  <td><input type="checkbox" v-model="p.verified" @change="savePageObj(p)" /></td>
                  <td><button class="tiny-btn" @click="openPage(p)">Abrir</button></td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div v-else-if="workspaceView === 'kanban'" class="view-pad kanban-grid">
          <div
            v-for="col in kanbanColumns"
            :key="col.id"
            :data-kanban-col="col.id"
            :class="['kanban-col', dragOverKanbanCol === col.id ? 'kanban-drop-over' : '']"

            @dragleave="dragOverKanbanCol = dragOverKanbanCol === col.id ? null : dragOverKanbanCol"
            @dragover.prevent="dragOverKanbanCol = col.id"
            @drop.prevent="onKanbanDrop(col.id, $event)"
          >
            <div class="kanban-col-head">
              <span>{{ col.label }} ({{ col.items.length }})</span>
              <button class="plus-sm" @click="createPage(col.id)">+</button>
            </div>
            <div
              v-for="item in col.items"
              :key="item.id"
              :data-kanban-card-id="item.id"
              :class="[
                'kanban-card',
                draggingKanbanId === item.id ? 'dragging' : '',
                dragOverKanbanCardId === item.id ? (dragOverKanbanBefore ? 'k-drop-before' : 'k-drop-after') : ''
              ]"
              draggable="true"
              @dragstart="onKanbanDragStart($event, item)"
              @dragover.prevent="dragOverKanbanCol = col.id; dragOverKanbanCardId = item.id; dragOverKanbanBefore = isBeforeElementCenter($event.currentTarget, $event.clientY)"

              @contextmenu.prevent="openPageContext(item, $event.clientX, $event.clientY)"
              @touchstart="onKanbanCardTouchStart($event, item)"
              @touchend="cancelLongPress"
              @touchmove="cancelLongPress"
            >
              <div class="k-card-top">
                <button
                  type="button"
                  class="k-drag-handle"
                  title="Arrastrar para reordenar o mover de columna"
                  @touchstart="onKanbanTouchStart($event, item)"
                  @touchmove.prevent="onKanbanTouchMove($event)"
                  @touchend="onKanbanTouchEnd"
                  @touchcancel="onKanbanTouchEnd"
                >⠿</button>
                <div class="k-title" @click="onKanbanCardClick(item)"><span v-if="hasAttachments(item)" class="attach-clip-badge" :title="attachmentCount(item) + (attachmentCount(item) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(item) }}</span>📎</span>{{ item.title }}</div>
              </div>
              <div class="k-foot">
                <span class="k-dates" :style="{ color: kbCardUrgency(item).colorHex }">Inicio {{ kbCardRange(item).startLabel }} · Fin {{ kbCardRange(item).dueLabel }}</span>
                <span v-if="item.verified">✅</span>
              </div>
            </div>
          </div>
        </div>

        <div v-else-if="workspaceView === 'calendar'" class="view-pad">
          <div class="view-header-row">
            <h3>Calendario por fecha</h3>
            <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
              <button class="primary-sm" @click="createPage('todo', todayISO())">+ Evento hoy</button>
            </div>
          </div>
          <div class="cal-list">
            <div v-for="p in calendarPages" :key="p.id" class="cal-row" :style="{ borderLeftColor: getTimelineUrgencyInfo(p).colorHex, borderColor: getTimelineUrgencyInfo(p).colorHex, background: `linear-gradient(90deg, ${getTimelineUrgencyInfo(p).bgTint} ${getTimelineUrgencyInfo(p).pct}%, var(--bg-1, var(--bg)) ${getTimelineUrgencyInfo(p).pct}%)` }" @click="openPage(p)">
              <div style="display:flex; gap:6px; align-items:center; flex-wrap:wrap;" @click.stop>
                <label class="check-inline" title="Fecha de inicio">
                  <span>Inicio</span>
                  <input type="date" :value="getStartISOForInput(p)" @change="onStartDateRangeChange(p, $event.target.value)" class="mini-date" />
                </label>
                <label class="check-inline" title="Fecha de fin / vencimiento">
                  <span>Fin</span>
                  <input type="date" :value="getDueISOForInput(p) || dateToISOInput(p.due_date)" @change="onEndDateRangeChange(p, $event.target.value)" class="mini-date" />
                </label>
              </div>
              <span class="cal-title"><span v-if="hasAttachments(p)" class="attach-clip-badge" :title="attachmentCount(p) + (attachmentCount(p) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(p) }}</span>📎</span>{{ p.title }}</span>
              <span class="pill-status">{{ statusLabel(p.status) }}</span>
            </div>
          </div>
        </div>

        <div v-else-if="workspaceView === 'timeline'" class="view-pad tl-view-wrap">
          <div class="view-header-row">
            <div>
              <h3>Timeline</h3>
              <div class="tl-subtitle">Desliza con el dedo o ratón para ver días, semanas y meses · Hoy {{ formatDateDDMMYYYY(todayISO()) }}</div>
            </div>
            <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
              <div class="tl-zoom-group">
                <button type="button" :class="['tiny-btn', timelineZoom === 'days' ? 'active' : '']" @click="timelineZoom = 'days'">Días</button>
                <button type="button" :class="['tiny-btn', timelineZoom === 'weeks' ? 'active' : '']" @click="timelineZoom = 'weeks'">Semanas</button>
                <button type="button" :class="['tiny-btn', timelineZoom === 'months' ? 'active' : '']" @click="timelineZoom = 'months'">Meses</button>
              </div>
              <button type="button" class="tiny-btn" @click="scrollTimelineToToday">Hoy</button>
              <button class="primary-sm" @click="createPage('todo', todayISO())">+ Nueva fecha</button>
            </div>
          </div>

          <div class="tl-notion-shell">
            <div class="tl-fixed-col">
              <div class="tl-fixed-head">Elemento</div>
              <div
                v-for="p in timelinePages"
                :key="'left-' + p.id"
                class="tl-fixed-row"
                @click="openPage(p)"
              >
                <span :class="['tl-status-dot', `is-${p.status || 'todo'}`]"></span>
                <span class="tl-fixed-title"><span v-if="hasAttachments(p)" class="attach-clip-badge" :title="attachmentCount(p) + (attachmentCount(p) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(p) }}</span>📎</span>{{ p.title || 'Sin título' }}</span>
              </div>
              <div v-if="!timelinePages.length" class="empty-msg">Sin elementos.</div>
            </div>

            <div ref="timelineScrollRef" class="tl-scroll-pane">
              <div class="tl-canvas" :style="{ width: `${timelineTrackWidthPx}px` }">
                <div class="tl-scale-header" :style="{ height: '38px' }">
                  <div
                    v-for="d in timelineRange.days"
                    :key="d.index"
                    :class="['tl-day-cell', d.isToday ? 'is-today' : '', d.isWeekend ? 'is-weekend' : '']"
                    :style="{ width: `${timelineDayWidth}px` }"
                  >
                    <span class="tl-day-top">{{ d.monthLabel }}</span>
                    <span class="tl-day-main">{{ d.label }}</span>
                  </div>
                </div>

                <div class="tl-lanes-body" :style="{ height: `${Math.max(1, timelinePages.length) * 46}px` }">
                  <div class="tl-grid-bg">
                    <div
                      v-for="d in timelineRange.days"
                      :key="'bg-' + d.index"
                      :class="['tl-grid-col', d.isWeekend ? 'is-weekend' : '']"
                      :style="{ width: `${timelineDayWidth}px` }"
                    ></div>
                  </div>
                  <div
                    class="tl-lane-lines"
                  >
                    <div
                      v-for="p in timelinePages"
                      :key="'line-' + p.id"
                      class="tl-lane-row"
                    ></div>
                  </div>
                  <div
                    class="tl-today-line"
                    :style="{ left: `${timelineRange.todayOffsetPx}px` }"
                    title="Hoy"
                  ></div>
                  <div class="tl-free-layer">
                    <div
                      v-for="(p, idx) in timelinePages"
                      :key="'free-' + p.id"
                      :class="[
                        'tl-event-pill',
                        `is-${p.status || 'todo'}`,
                        `urg-${getTimelineUrgencyInfo(p).phase}`,
                        draggingTimelinePageId === p.id ? 'is-dragging' : ''
                      ]"
                      :style="{
                        ...getPageTimelineStyle(p),
                        top: `${idx * 46 + 7}px`,
                        borderColor: getTimelineUrgencyInfo(p).colorHex,
                        borderLeftColor: getTimelineUrgencyInfo(p).colorHex,
                        background: `linear-gradient(90deg, ${getTimelineUrgencyInfo(p).bgTint} ${getTimelineUrgencyInfo(p).pct}%, var(--bg-1, var(--bg)) ${getTimelineUrgencyInfo(p).pct}%)`
                      }"
                      @pointerdown.stop="beginTimelineDrag($event, p, 'move')"
                      @click="handleTimelineBarClick(p)"
                    >
                      <span
                        class="tl-resize-handle tl-resize-left"
                        title="Arrastra por la izquierda para cambiar el comienzo"
                        @pointerdown.stop.prevent="beginTimelineDrag($event, p, 'resize-left')"
                      ></span>
                      
                      <span class="tl-event-name"><span v-if="hasAttachments(p)" class="attach-clip-badge" :title="attachmentCount(p) + (attachmentCount(p) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(p) }}</span>📎</span>{{ p.title || 'Sin título' }}</span>
                      <span class="tl-urgency-meta" :style="{ color: getTimelineUrgencyInfo(p).colorHex }">{{ getTimelineUrgencyInfo(p).countdownLabel }} · {{ getTimelineUrgencyInfo(p).pct }}%</span>
                      <span
                        class="tl-resize-handle tl-resize-right"
                        title="Arrastra por la derecha para cambiar el vencimiento"
                        @pointerdown.stop.prevent="beginTimelineDrag($event, p, 'resize-right')"
                      ></span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </main>
    </div>

    <div
      v-if="pageContext.open && pageContext.page"
      class="ctx-menu"
      :style="{ left: `${pageContext.x}px`, top: `${pageContext.y}px` }"
      @click.stop
    >
      <div class="ctx-title"><span v-if="hasAttachments(pageContext?.page)" class="attach-clip-badge" :title="attachmentCount(pageContext?.page) + (attachmentCount(pageContext?.page) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(pageContext?.page) }}</span>📎</span>{{ pageContext.page.title }}</div>
      <button type="button" class="ctx-btn" @click="openPage(pageContext.page)">📄 Abrir página</button>
      <button type="button" class="ctx-btn" @click="createPage('todo', todayISO(), pageContext.page.id); pageContext.open = false">↳ Nueva subpágina</button>
      <button type="button" class="ctx-btn" @click="duplicateSingleInPlace(pageContext.page)">📑 Duplicar aquí</button>
      <button type="button" class="ctx-btn" @click="toggleNodeLock(pageContext.page); pageContext.open = false">{{ isNodeLocked(pageContext.page) ? '🔓 Abrir candado (permitir mover)' : '🔒 Cerrar candado (fijar nodo)' }}</button>
      <button
        v-if="pageContext.page.parent_id && !isNodeLocked(pageContext.page)"
        type="button"
        class="ctx-btn"
        @click="movePageHierarchy(pageContext.page.id, null); pageContext.open = false"
      >⬆️ Mover a raíz</button>
      <button type="button" class="ctx-btn" @click="setPageStatus(pageContext.page, 'todo'); pageContext.open = false">Estado: Pendiente</button>
      <button type="button" class="ctx-btn" @click="setPageStatus(pageContext.page, 'doing'); pageContext.open = false">Estado: En curso</button>
      <button type="button" class="ctx-btn" @click="setPageStatus(pageContext.page, 'done'); pageContext.open = false">Estado: Hecho</button>
      <button type="button" class="ctx-btn danger" @click="deletePageById(pageContext.page.id)">🗑️ Eliminar página</button>
    </div>

    <div
      v-if="zoneMenu.open"
      class="ctx-menu"
      :style="{ left: `${zoneMenu.x}px`, top: `${zoneMenu.y}px` }"
      @click.stop
    >
      <div class="ctx-title">Acciones rápidas de zona</div>
      <button type="button" class="ctx-btn" @click="createPage(); zoneMenu.open = false">+ Nueva página</button>
      <button type="button" class="ctx-btn" @click="tableMenuOpen = true; workspaceView = 'doc'; zoneMenu.open = false">▦ Insertar tabla</button>
      <button type="button" class="ctx-btn" @click="applyFormatAction({ type: 'insert', text: todayISO() }); zoneMenu.open = false">📅 Insertar fecha hoy</button>
      <button type="button" class="ctx-btn" @click="applyFormatAction({ type: 'linePrefix', prefix: '- [ ] ' }); zoneMenu.open = false">☑ Insertar tarea</button>
      <button type="button" class="ctx-btn" @click="focusMode = !focusMode; zoneMenu.open = false">🎯 Alternar modo foco</button>
    </div>

    <div
      v-if="dragGhost.active"
      class="drag-ghost"
      :style="{ left: `${dragGhost.x}px`, top: `${dragGhost.y}px` }"
    >
      ⠿ <span v-if="hasAttachments(dragGhost)" class="attach-clip-badge" :title="attachmentCount(dragGhost) + (attachmentCount(dragGhost) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(dragGhost) }}</span>📎</span>{{ dragGhost.title }} ({{ dragGhost.suffix || (dragSpaceMode === 'copy' ? 'Copiar' : 'Mover') }})
    </div>

    <div
      v-if="spaceGhost.active"
      class="drag-ghost"
      :style="{ left: `${spaceGhost.x}px`, top: `${spaceGhost.y}px` }"
    >
      ⠿ {{ spaceGhost.title }}
    </div>

    <div v-if="showKeysModal" class="modal-backdrop" @click.self="showKeysModal = false">
      <div class="modal-card">
        <h3>API Keys locales</h3>
        <div class="modal-row">
          <input v-model="newKeyName" placeholder="Nombre de la clave..." class="mini-input" />
          <button class="primary-sm" @click="createApiKey">Generar</button>
        </div>
        <div v-if="generatedKey" class="secret-box">
          <div class="secret-box-label">Copia tu clave (solo se muestra una vez):</div>
          <div class="secret-box-row">
            <code class="secret-key-code" @click="copyGeneratedKey">{{ generatedKey }}</code>
            <button type="button" class="primary-sm secret-copy-btn" @click="copyGeneratedKey">
              {{ keyCopied ? '✓ Copiada' : 'Copiar' }}
            </button>
          </div>
        </div>
        <div class="keys-list">
          <div v-for="k in apiKeys" :key="k.id" class="key-item">
            <span><strong>{{ k.name }}</strong> · <code>{{ k.key_prefix }}</code></span>
            <button class="tiny-btn" @click="deleteApiKey(k.id)">Borrar</button>
          </div>
        </div>
        <button class="tiny-btn" @click="showKeysModal = false">Cerrar</button>
      </div>
    </div>

    <nav
      class="m-nav"
      @contextmenu.prevent="openZoneMenu($event.clientX, $event.clientY)"
      @touchstart="onZoneTouchStart"
      @touchend="cancelLongPress"
      @touchmove="cancelLongPress"
    >
      <button :class="mobileTab === 'pages' ? 'active' : ''" @click="mobileTab = 'pages'">🏠 Principal</button>
      <button :class="mobileTab === 'editor' ? 'active' : ''" @click="mobileTab = 'editor'">✏️ Vista</button>
    </nav>

    <div v-if="showTemplateManager" class="modal-backdrop" @click.self="showTemplateManager = false">
      <div class="modal-card wide-modal">
        <h3>{{ editingTemplateId === 'new' ? 'Nueva plantilla' : 'Editar plantilla' }}</h3>
        <div style="display:flex; flex-wrap:wrap; align-items:center; gap:8px; margin-bottom:10px;">
          <span class="label-caps" style="margin:0;padding:0;border:none;">Destino:</span>
          <button
            type="button"
            :class="['tiny-btn', tplScope === 'quick' ? 'primary-sm' : '']"
            @click="openNewTemplateForm('quick')"
          >Rápida ({{ quickTemplates.length }})</button>
          <button
            type="button"
            :class="['tiny-btn', tplScope === 'base' ? 'primary-sm' : '']"
            @click="openNewTemplateForm('base')"
          >Base ({{ baseQuickTemplates.length }})</button>
          <button type="button" class="tiny-btn" @click="replaceQuickWithBaseTemplates">Reemplazar rápidas con base</button>
          <button v-if="tplScope === 'quick'" type="button" class="tiny-btn danger-txt" @click="clearQuickTemplates">Limpiar rápidas</button>
          <button v-if="tplScope === 'base'" type="button" class="tiny-btn danger-txt" @click="clearBaseTemplates">Limpiar base</button>
          <button v-if="tplScope === 'base'" type="button" class="tiny-btn" @click="restoreFactoryBaseTemplates">Restaurar fábrica</button>
        </div>
        <div class="tpl-manager-list">
          <button
            type="button"
            :class="['tiny-btn', editingTemplateId === 'new' ? 'primary-sm' : '']"
            @click="openNewTemplateForm(tplScope)"
          >+ Nueva {{ tplScope === 'base' ? 'base' : 'rápida' }}</button>
          <button
            v-for="tpl in activeTemplateList"
            :key="tpl.id"
            type="button"
            :class="['tiny-btn', editingTemplateId === tpl.id ? 'primary-sm' : '']"
            @click="openEditTemplateForm(tpl, tplScope)"
          >{{ tpl.icon }} {{ tpl.label }}</button>
        </div>

        <div class="tpl-form-fields">
          <div style="display:flex; gap:8px; align-items:center;">
            <input v-model="tplFormIcon" class="icon-input" maxlength="4" title="Icono de la plantilla" />
            <input v-model="tplFormLabel" class="mini-input" style="flex:1;" placeholder="Nombre de la plantilla..." @keydown.enter.prevent="submitTemplateWithEnter" />
            <select v-model="tplFormStatus" class="mini-sel">
              <option value="todo">Pendiente</option>
              <option value="doing">En curso</option>
              <option value="done">Hecho</option>
            </select>
          </div>
          <div class="tpl-icon-picker" role="group" aria-label="Elegir icono">
            <button
              v-for="ic in quickTemplateIcons"
              :key="ic"
              type="button"
              :class="['ic-pick', tplFormIcon === ic ? 'sel' : '']"
              @click="tplFormIcon = ic"
            >{{ ic }}</button>
          </div>
          <textarea
            v-model="tplFormContent"
            class="tpl-textarea"
            rows="7"
            placeholder="Contenido Markdown... Variables: {{fecha}}, {{hora}}, {{espacio}}"
          ></textarea>
          <label style="display:flex; align-items:center; gap:6px; font-size:13px; cursor:pointer;">
            <input type="checkbox" v-model="tplFormAlsoInBase" />
            <span>{{ tplScope === 'base' ? 'Añadir también a plantillas rápidas (barra izquierda)' : 'Añadir / actualizar también en las plantillas base' }}</span>
          </label>
        </div>

        <div class="tpl-modal-actions">
          <button
            v-if="editingTemplateId !== 'new'"
            type="button"
            class="tiny-btn danger-btn"
            @click="deleteQuickTemplate(editingTemplateId)"
          >Eliminar plantilla</button>
          <div class="tpl-modal-right">
            <button type="button" class="tiny-btn" @click="showTemplateManager = false">Cancelar</button>
            <button type="button" :class="['primary-sm', tplEnterActive ? 'is-enter-pressed' : '']" @click="saveQuickTemplateForm">Guardar</button>
          </div>
        </div>
      </div>
    </div>
  </div>

  <div v-if="shareModalOpen && shareTargetPage" class="modal-backdrop" @click.self="shareModalOpen = false">
    <div class="modal-card share-modal-card" @click.stop>
      <div class="modal-head">
        <h3>Compartir nota</h3>
        <button type="button" class="icon-btn" @click="shareModalOpen = false" title="Cerrar">✕</button>
      </div>
      <div class="share-modal-doc"><span v-if="hasAttachments(shareTargetPage)" class="attach-clip-badge" :title="attachmentCount(shareTargetPage) + (attachmentCount(shareTargetPage) === 1 ? ' adjunto' : ' adjuntos')"><span class="attach-count-circle">{{ attachmentCount(shareTargetPage) }}</span>📎</span>{{ shareTargetPage.title || 'Sin título' }}</div>

      <div class="share-group">
        <div class="share-group-title">1. Formato (.md y/o PDF, o bien Texto plano)</div>
        <div class="share-choices-row share-choices-three">
          <button
            type="button"
            :class="['share-choice-btn', isFormatSelected('md') ? 'selected' : '']"
            @click="toggleShareFormat('md')"
          >⬇ Markdown (.md)</button>
          <button
            type="button"
            :class="['share-choice-btn', isFormatSelected('pdf') ? 'selected' : '']"
            @click="toggleShareFormat('pdf')"
          >📄 PDF</button>
          <button
            type="button"
            :class="['share-choice-btn', isFormatSelected('raw') ? 'selected' : '']"
            @click="toggleShareFormat('raw')"
          >📝 Texto plano</button>
        </div>
      </div>

      <div class="share-group">
        <div class="share-group-title">2. Destino (solo uno)</div>
        <div class="share-choices-col">
          <button
            type="button"
            :disabled="isRawSelected"
            :class="['share-choice-btn', shareDest === 'download' && !isRawSelected ? 'selected' : '', isRawSelected ? 'disabled-choice' : '']"
            @click="selectShareDest('download')"
          >📥 Descarga aquí (iPad)</button>
          <button
            type="button"
            :class="['share-choice-btn', shareDest === 'whatsapp' ? 'selected' : '']"
            @click="selectShareDest('whatsapp')"
          >💬 WhatsApp</button>
          <button
            type="button"
            :class="['share-choice-btn', shareDest === 'email' ? 'selected' : '']"
            @click="selectShareDest('email')"
          >✉️ Correo electrónico</button>
        </div>
      </div>

      <div class="share-modal-foot">
        <button type="button" class="share-cancel-btn" @click="shareModalOpen = false">Cancelar</button>
        <button
          type="button"
          class="share-exec-btn"
          :disabled="!canExecuteShare"
          @click="executeShareAction"
        >Continuar / Ejecutar</button>
      </div>
    </div>
  </div>

  <div
    v-if="pasitOpen"
    class="pasit-overlay"
    @mousedown="pasitEditingId = null"
    @touchstart.passive="pasitEditingId = null"
    @keydown.esc="pasitOpen = false"
    @mousemove="onPasitPointerMove"
    @mouseup="stopPasitDrag"
    @touchmove="onPasitPointerMove"
    @touchend="stopPasitDrag"
  >
    <div class="pasit-topbar">
      <div class="pasit-brand">
        <span class="pasit-pin-badge">📌</span>
        <div>
          <div class="pasit-title">Post-it</div>
          <div class="pasit-sub">Arrastra cualquier nota para moverla · {{ pasitNotes.length }} {{ pasitNotes.length === 1 ? 'nota' : 'notas' }}</div>
        </div>
      </div>
      <div class="pasit-actions">
        <button type="button" class="pasit-add-btn" @click="addPasitNote">+ Nuevo post-it</button>
        <button type="button" class="pasit-close-btn" @click="pasitOpen = false; focusMode = false" title="Cerrar Post-it">✕ Salir</button>
      </div>
    </div>

    <div ref="pasitBoardRef" class="pasit-board">
      <div v-if="!pasitNotes.length" class="pasit-empty">
        <p>El tablón de Post-it está vacío.</p>
        <button type="button" class="pasit-add-btn" @click="addPasitNote">+ Crear primer post-it</button>
      </div>

      <div
        v-for="note in pasitNotes"
        :key="note.id"
        @touchstart.passive="pasitEditingId && pasitEditingId !== note.id ? (pasitEditingId = null) : null"
        :class="[
          'pasit-card',
          'pasit-size-' + (note.size || 'md'),
          'pasit-fsize-' + (note.fontSize || 'md'),
          'pasit-font-' + (note.fontStyle || 'hand'),
          pasitDrag.active && pasitDrag.id === note.id ? 'is-dragging' : ''
        ]"
        :style="{
          left: (note.x ?? 32) + 'px',
          top: (note.y ?? 32) + 'px',
          backgroundColor: getPasitColorObj(note.color).bg,
          borderColor: getPasitColorObj(note.color).border,
          color: getPasitColorObj(note.color).text,
          transform: 'rotate(' + (note.rotate || 0) + 'deg)'
        }"
        @mousedown="(pasitEditingId && pasitEditingId !== note.id ? (pasitEditingId = null) : null), startPasitDrag($event, note)"
        @touchstart="startPasitDrag($event, note)"
      >
        <div class="pasit-card-tape" aria-hidden="true"></div>

        <div class="pasit-card-controls" @mousedown.stop @touchstart.stop>
          <div class="pasit-colors">
            <button
              v-for="c in pasitColors"
              :key="c.id"
              type="button"
              class="pasit-dot"
              :class="{ active: (note.color || 'yellow') === c.id }"
              :style="{ backgroundColor: c.bg, borderColor: c.border }"
              :title="c.label"
              @click.stop="note.color = c.id"
            ></button>
          </div>
          <div class="pasit-tools-mini">
            <button type="button" class="pasit-mini-btn" @click.stop="rotatePasitNote(note, -3)" title="Girar izquierda">↶</button>
            <button type="button" class="pasit-mini-btn" @click.stop="rotatePasitNote(note, 3)" title="Girar derecha">↷</button>
            <button type="button" class="pasit-mini-btn danger" @click.stop="deletePasitNote(note.id)" title="Eliminar post-it">🗑</button>
          </div>
        </div>

        <div class="pasit-body" @mousedown.stop @touchstart.stop @click.stop="startPasitEdit(note.id)">
          <textarea
            v-if="pasitEditingId === note.id"
            v-model="note.text"
            class="pasit-textarea"
            :style="{ color: getPasitColorObj(note.color).text }"
            placeholder="Escribe tu nota aquí..."
            @blur="pasitEditingId = null"
          ></textarea>
          <div v-else class="pasit-text">{{ note.text || 'Pulsa para escribir...' }}</div>
        </div>

        <div class="pasit-card-footer" @mousedown.stop @touchstart.stop @click.stop>
          <select v-model="note.size" class="pasit-sel" title="Tamaño de nota">
            <option v-for="s in pasitSizes" :key="s.id" :value="s.id">{{ s.label }}</option>
          </select>
          <select v-model="note.fontSize" class="pasit-sel" title="Tamaño de letra">
            <option v-for="fs in pasitFontSizes" :key="fs.id" :value="fs.id">{{ fs.label }}</option>
          </select>
          <select v-model="note.fontStyle" class="pasit-sel" title="Tipo de letra">
            <option v-for="fn in pasitFonts" :key="fn.id" :value="fn.id">{{ fn.label }}</option>
          </select>
        </div>
      </div>
    </div>
  </div>

</template>

<style>
* { box-sizing: border-box; margin: 0; padding: 0; }
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }

.bn-root.dark {
  --bg-1: #121215;
  --bg-2: #18181d;
  --bg-3: #1f1f26;
  --border: #2c2c35;
  --text: #e6e6eb;
  --muted: #8c8c99;
  --accent: #e11d48;
  --accent-soft: rgba(225, 29, 72, 0.16);
}
.bn-root.light {
  --bg-1: #ffffff;
  --bg-2: #f6f6f8;
  --bg-3: #fafafa;
  --border: #e4e4e7;
  --text: #18181b;
  --muted: #71717a;
  --accent: #be123c;
  --accent-soft: rgba(190, 18, 60, 0.1);
}

.bn-root { height: 100dvh; display: flex; flex-direction: column; background: var(--bg-1); color: var(--text); overflow: hidden; user-select: none; -webkit-user-select: none; }
.doc-textarea, .preview-pane, input, textarea, select { user-select: text; -webkit-user-select: text; }

.bn-root.focus-on .col-spaces,
.bn-root.focus-on .col-pages,
.bn-root.focus-on .top-search-filters-bar,
.bn-root.focus-on .m-nav { display: none !important; }
.bn-root.focus-on .bn-shell { grid-template-columns: 1fr !important; }

.top-search-filters-bar { background: var(--bg-2); border-bottom: 1px solid var(--border); padding: 6px 12px; display: flex; flex-direction: column; gap: 5px; }
.top-search-main { display: flex; align-items: center; gap: 8px; }
.top-search-ico { font-size: 0.88rem; flex-shrink: 0; }
.top-search-input { flex: 1; min-width: 0; padding: 5px 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.83rem; }
.top-search-count { font-size: 0.74rem; color: var(--muted); font-weight: 600; flex-shrink: 0; }
.quick-filter-chips { display: flex; align-items: center; gap: 5px; overflow-x: auto; white-space: nowrap; padding-bottom: 1px; }
.q-chip { padding: 2px 8px; border-radius: 99px; border: 1px solid var(--border); background: var(--bg-1); color: var(--muted); font-size: 0.72rem; font-weight: 600; cursor: pointer; flex-shrink: 0; }
.q-chip:hover, .q-chip.on { background: var(--accent-soft); color: var(--accent); border-color: var(--accent); }


.bn-shell { flex: 1; display: grid; grid-template-columns: 245px minmax(0, 1fr); min-height: 0; overflow: hidden; }

.col-spaces { background: var(--bg-2); border-right: 1px solid var(--border); display: flex; flex-direction: column; min-height: 0; }
.col-head { padding: 12px 14px; border-bottom: 1px solid var(--border); display: flex; justify-content: space-between; align-items: center; font-weight: 700; }
.head-actions { display: flex; gap: 3px; }
.icon-btn { background: transparent; border: none; color: var(--text); cursor: pointer; font-size: 0.92rem; padding: 4px; border-radius: 5px; }
.icon-btn:hover { background: var(--accent-soft); }

.col-scroll { flex: 1; overflow-y: auto; padding: 8px; display: flex; flex-direction: column; gap: 3px; }
.label-caps { font-size: 0.68rem; font-weight: 700; color: var(--muted); padding: 12px 8px 4px; letter-spacing: 0.05em; }
.side-btn { display: flex; align-items: center; justify-content: space-between; padding: 7px 10px; border-radius: 6px; border: none; background: transparent; color: var(--text); font-size: 0.85rem; text-align: left; cursor: pointer; }
.side-btn:hover, .side-btn.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }

.space-item-row { display: flex; align-items: center; justify-content: space-between; gap: 3px; border-radius: 6px; padding-right: 4px; }
.space-item-row.dragging { opacity: 0.45; }
.space-item-row.space-drop-before { border-top: 2px solid var(--accent); }
.space-item-row.space-drop-after { border-bottom: 2px solid var(--accent); }
.space-drag-handle { touch-action: none; background: transparent; border: none; color: var(--muted); font-size: 0.92rem; padding: 2px 3px; cursor: grab; flex-shrink: 0; border-radius: 4px; }
.space-drag-handle:hover { color: var(--text); background: var(--bg-1); }
.space-item-row:hover, .space-item-row.active { background: var(--accent-soft); }
.space-item-row.space-drop-target { outline: 2px solid var(--accent); background: var(--accent); color: #fff; }
.space-item-row.space-drop-target .space-main-btn { color: #fff; }
.space-main-btn { flex: 1; min-width: 0; display: flex; align-items: center; padding: 7px 8px; border: none; background: transparent; color: var(--text); font-size: 0.86rem; text-align: left; cursor: pointer; }
.space-item-row.active .space-main-btn { color: var(--accent); font-weight: 600; }
.space-row-actions { display: flex; gap: 2px; }
.mini-act { background: transparent; border: none; cursor: pointer; font-size: 0.78rem; padding: 3px 4px; border-radius: 4px; opacity: 0.75; }
.mini-act:hover { opacity: 1; background: var(--bg-1); }

.create-space-box, .edit-space-box { margin-top: 6px; padding: 7px; border-radius: 8px; background: var(--bg-3); border: 1px solid var(--border); display: flex; flex-direction: column; gap: 6px; }
.create-space-row, .edit-space-top, .edit-space-btns { display: flex; gap: 4px; align-items: center; }
.icon-input { width: 36px; text-align: center; padding: 5px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); }
.mini-input { flex: 1; min-width: 0; padding: 5px 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.82rem; }
.icon-picker-row { display: flex; flex-wrap: wrap; gap: 3px; }
.ic-pick { width: 24px; height: 24px; border-radius: 4px; border: 1px solid transparent; background: var(--bg-1); cursor: pointer; font-size: 0.82rem; }
.ic-pick.sel { border-color: var(--accent); background: var(--accent-soft); }

.plus-sm, .primary-sm { padding: 5px 10px; border-radius: 6px; border: none; background: var(--accent); color: #fff; font-weight: 600; font-size: 0.8rem; cursor: pointer; }
.tiny-btn { padding: 3px 8px; border-radius: 5px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.76rem; cursor: pointer; text-decoration: none; }

.col-foot { padding: 8px; border-top: 1px solid var(--border); display: flex; gap: 6px; }
.foot-btn { flex: 1; padding: 6px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.76rem; text-align: center; text-decoration: none; cursor: pointer; }

.col-pages { background: var(--bg-3); border-right: 1px solid var(--border); display: flex; flex-direction: column; min-height: 0; }
.pages-top { padding: 9px; border-bottom: 1px solid var(--border); display: flex; gap: 6px; }
.search-wrap { position: relative; flex: 1; display: flex; align-items: center; }
.search-box { width: 100%; padding: 7px 26px 7px 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.86rem; }
.clear-search { position: absolute; right: 6px; background: transparent; border: none; color: var(--muted); font-size: 1rem; cursor: pointer; }
.new-page-btn { width: 34px; border-radius: 6px; border: none; background: var(--accent); color: #fff; font-size: 1.2rem; cursor: pointer; }
.select-mode-btn { padding: 0 8px; min-width: 34px; height: 34px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.78rem; font-weight: 700; cursor: pointer; flex-shrink: 0; }
.select-mode-btn.on { background: var(--accent-soft); color: var(--accent); border-color: var(--accent); }
.page-chk { width: 15px; height: 15px; accent-color: var(--accent); cursor: pointer; flex-shrink: 0; }
.bulk-bar { margin: 6px 8px 0; padding: 8px; border-radius: 8px; background: var(--bg-2); border: 1px solid var(--border); display: flex; flex-direction: column; gap: 6px; }
.bulk-top { display: flex; justify-content: space-between; align-items: center; font-size: 0.78rem; }
.bulk-actions { display: flex; gap: 4px; flex-wrap: wrap; align-items: center; }
.bulk-sel { flex: 1; min-width: 110px; }
.danger-btn { color: #f43f5e; border-color: rgba(244, 63, 94, 0.35); }

.drag-toolbar { margin: 6px 8px 0; display: flex; gap: 5px; align-items: center; flex-wrap: wrap; }
.root-drop-zone { padding: 6px 8px; border-radius: 6px; border: 1px dashed var(--accent); background: var(--accent-soft); color: var(--accent); font-size: 0.74rem; font-weight: 700; cursor: pointer; }
.root-drop-zone.over { background: var(--accent); color: #fff; }
.mode-pill { padding: 6px 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.72rem; font-weight: 600; cursor: pointer; }
.mode-pill.on { background: var(--accent); color: #fff; border-color: var(--accent); }

.page-item { padding: 9px 10px; border-bottom: 1px solid var(--border); cursor: pointer; transition: background 0.12s; }
.page-item.selected { background: var(--accent-soft); border-left: 3px solid var(--accent); }
.page-item.dragging { opacity: 0.45; }
.page-item.drop-target { outline: 2px solid var(--accent); background: var(--accent-soft); }

.page-item-row { display: flex; align-items: center; gap: 5px; }
.drag-handle { touch-action: none; background: transparent; border: none; color: var(--muted); font-size: 1rem; padding: 2px 4px; cursor: grab; flex-shrink: 0; border-radius: 4px; }
.drag-handle:hover { color: var(--text); background: var(--bg-2); }
.page-item-title { flex: 1; min-width: 0; font-weight: 600; font-size: 0.88rem; margin-bottom: 3px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.sub-branch { color: var(--accent); font-weight: 700; }
.subpage-plus { width: 20px; height: 20px; border-radius: 4px; border: 1px solid var(--border); background: var(--bg-1); color: var(--muted); font-size: 0.82rem; line-height: 1; cursor: pointer; flex-shrink: 0; }
.subpage-plus:hover { color: var(--accent); border-color: var(--accent); }
.page-item-meta { display: flex; justify-content: space-between; font-size: 0.73rem; color: var(--muted); padding-left: 20px; }
.pill-status { background: var(--bg-2); padding: 1px 6px; border-radius: 4px; border: 1px solid var(--border); }

.col-main { display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
.top-viewbar { padding: 8px 14px; border-bottom: 1px solid var(--border); background: var(--bg-2); display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
.viewbar-left, .viewbar-right { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
.v-btn { padding: 5px 10px; border-radius: 6px; border: 1px solid transparent; background: transparent; color: var(--muted); font-size: 0.8rem; font-weight: 600; cursor: pointer; }
.v-btn.active { background: var(--bg-1); color: var(--text); border-color: var(--border); }
.m-go-view-btn { display: none; }
.m-back { display: none; padding: 4px 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.78rem; }
.stats-pill { font-size: 0.73rem; color: var(--muted); background: var(--bg-1); padding: 3px 7px; border-radius: 5px; border: 1px solid var(--border); }

.share-menu-wrap { position: relative; display: inline-flex; }
.share-popover { position: absolute; right: 0; top: calc(100% + 6px); z-index: 65; min-width: 205px; background: var(--bg-2); border: 1px solid var(--border); border-radius: 10px; padding: 6px; box-shadow: 0 12px 28px rgba(0,0,0,0.45); display: flex; flex-direction: column; gap: 6px; }
.share-pop-sec { display: flex; flex-direction: column; gap: 2px; }
.share-pop-sec + .share-pop-sec { border-top: 1px solid var(--border); padding-top: 6px; }
.share-pop-label { font-size: 0.68rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); padding: 2px 8px; }
.share-pop-item { background: transparent; border: none; color: var(--text); text-align: left; padding: 7px 8px; border-radius: 6px; font-size: 0.82rem; cursor: pointer; }
.share-pop-item:hover { background: var(--accent-soft); color: var(--accent); }













@media (max-width: 520px) { 
  .share-choices-row { grid-template-columns: 1fr; }
}
.share-node-ico { flex-shrink: 0; display: block; }






.save-label { font-size: 0.76rem; color: var(--muted); }

.doc-meta-strip { padding: 7px 14px; border-bottom: 1px solid var(--border); display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 0.8rem; }
.space-transfer-group { display: inline-flex; align-items: center; gap: 4px; background: var(--bg-2); padding: 2px 6px; border-radius: 6px; border: 1px solid var(--border); }
.meta-select, .meta-date { padding: 4px 7px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-2); color: var(--text); font-size: 0.78rem; max-width: 155px; }
.check-inline { display: inline-flex; align-items: center; gap: 4px; color: var(--muted); }
.doc-right-modes { margin-left: auto; display: flex; gap: 4px; align-items: center; }
.m-btn { padding: 4px 8px; border-radius: 5px; border: 1px solid var(--border); background: transparent; color: var(--text); font-size: 0.76rem; cursor: pointer; }
.m-btn.active { background: var(--accent); color: #fff; border-color: var(--accent); }

.fmt-bar { display: flex; align-items: center; gap: 5px; padding: 6px 14px; background: var(--bg-3); border-bottom: 1px solid var(--border); overflow-x: auto; white-space: nowrap; }
.sep { width: 1px; height: 16px; background: var(--border); margin: 0 2px; flex-shrink: 0; }
.fmt-chip { padding: 4px 8px; border-radius: 5px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-size: 0.76rem; cursor: pointer; flex-shrink: 0; }
.fmt-chip:hover:not(:disabled) { border-color: var(--accent); color: var(--accent); }
.fmt-chip:disabled { opacity: 0.35; cursor: not-allowed; }
.fmt-select { padding-right: 6px; }

.doc-split { flex: 1; display: grid; min-height: 0; overflow: hidden; transition: outline-color .15s ease, box-shadow .15s ease; }
.audio-embed-wrap { margin: 8px 0 12px; }
.audio-embed-wrap audio { width: 100%; max-width: 420px; height: 36px; border-radius: 8px; }
.doc-split.is-file-drop { outline: 2px dashed var(--accent, #e11d48); outline-offset: -3px; background: rgba(225, 29, 72, .04); }
.doc-split.mode-edit, .doc-split.mode-preview { grid-template-columns: 1fr; }
.doc-split.mode-split { grid-template-columns: 1fr 1fr; }

.edit-pane { position: relative; display: flex; min-height: 0; height: 100%; }
.doc-textarea { width: 100%; height: 100%; padding: 20px; border: none; resize: none; outline: none; background: var(--bg-1); color: var(--text); font-family: "JetBrains Mono", ui-monospace, monospace; font-size: 0.94rem; line-height: 1.65; border-right: 1px solid var(--border); }

.table-pop { position: absolute; left: 18px; top: 12px; width: 270px; padding: 11px; border-radius: 10px; background: var(--bg-2); border: 1px solid var(--border); box-shadow: 0 12px 28px rgba(0,0,0,0.4); z-index: 25; display: flex; flex-direction: column; gap: 9px; }
.pop-head { display: flex; justify-content: space-between; font-size: 0.76rem; font-weight: 700; color: var(--muted); }
.grid-8 { display: grid; grid-template-columns: repeat(8, 1fr); gap: 4px; padding: 6px; background: var(--bg-1); border-radius: 7px; border: 1px solid var(--border); }
.g-cell { aspect-ratio: 1/1; border-radius: 3px; border: 1px solid var(--border); background: var(--bg-3); cursor: pointer; }
.g-cell.on { background: var(--accent); border-color: var(--accent); }
.manual-row { display: grid; grid-template-columns: 1fr 1fr auto; gap: 6px; align-items: end; }
.manual-row label { display: flex; flex-direction: column; gap: 3px; font-size: 0.7rem; color: var(--muted); }
.manual-row input { width: 100%; padding: 5px; border-radius: 5px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); }

.preview-pane { padding: 20px 26px; overflow-y: auto; line-height: 1.7; }
.preview-pane img { max-width: 100%; border-radius: 8px; margin: 8px 0; display: block; }
.preview-pane h1, .preview-pane h2, .preview-pane h3 { margin: 0.9em 0 0.45em; }
.preview-pane p { margin-bottom: 0.85em; }
.preview-pane ul, .preview-pane ol { margin: 0.4em 0 0.9em 1.4em; }
.preview-pane table { width: 100%; border-collapse: collapse; margin: 0.9em 0; font-size: 0.88rem; }
.preview-pane th, .preview-pane td { border: 1px solid var(--border); padding: 6px 10px; text-align: left; }
.preview-pane th { background: var(--bg-2); }
.preview-pane code { background: var(--bg-2); padding: 2px 5px; border-radius: 4px; }
.preview-pane pre { background: var(--bg-2); padding: 12px; border-radius: 8px; overflow-x: auto; margin-bottom: 0.9em; }
.tag-pill { background: var(--accent-soft); color: var(--accent); padding: 2px 8px; border-radius: 99px; font-size: 0.82em; }
.wiki-link { color: var(--accent); text-decoration: underline; text-decoration-style: dashed; font-weight: 600; cursor: pointer; }

.view-pad { flex: 1; overflow-y: auto; padding: 18px; display: flex; flex-direction: column; gap: 14px; }
.view-header-row { display: flex; justify-content: space-between; align-items: center; }
.table-scroll { overflow-x: auto; }
.base-table { width: 100%; border-collapse: collapse; font-size: 0.86rem; }
.base-table th, .base-table td { border-bottom: 1px solid var(--border); padding: 8px 10px; text-align: left; }
.mini-sel, .mini-date { padding: 4px 6px; border-radius: 5px; border: 1px solid var(--border); background: var(--bg-2); color: var(--text); }

.kanban-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 14px; align-items: start; flex-shrink: 0; }
.kanban-col { background: var(--bg-2); border: 1px solid var(--border); border-radius: 10px; padding: 10px; display: flex; flex-direction: column; gap: 8px; min-height: 180px; transition: border-color 0.12s, background 0.12s; }
.kanban-col.kanban-drop-over { border-color: var(--accent); background: var(--accent-soft); }
.kanban-col-head { display: flex; justify-content: space-between; align-items: center; font-weight: 700; font-size: 0.85rem; }
.kanban-card { background: var(--bg-1); border: 1px solid var(--border); border-radius: 8px; padding: 10px; display: flex; flex-direction: column; gap: 8px; cursor: grab; }
.kanban-card.dragging { opacity: 0.45; }
.kanban-card.k-drop-before { border-top: 3px solid var(--accent); }
.kanban-card.k-drop-after { border-bottom: 3px solid var(--accent); }
.k-card-top { display: flex; align-items: flex-start; gap: 6px; }
.k-drag-handle { touch-action: none; background: transparent; border: none; color: var(--muted); font-size: 1rem; padding: 0 3px; cursor: grab; flex-shrink: 0; border-radius: 4px; }
.k-title { flex: 1; font-weight: 600; font-size: 0.88rem; cursor: pointer; }
.k-foot { display: flex; justify-content: space-between; align-items: center; font-size: 0.75rem; color: var(--muted); padding-left: 18px; }

.cal-list { display: flex; flex-direction: column; gap: 6px; }
.cal-row { display: flex; align-items: center; gap: 12px; padding: 9px 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--bg-2); cursor: pointer; font-size: 0.86rem; }
.cal-date { font-family: monospace; color: var(--accent); font-weight: 600; }
.cal-title { flex: 1; font-weight: 600; }

.tl-subtitle { font-size: 0.76rem; color: var(--muted); margin-top: 2px; }
.tl-zoom-group { display: inline-flex; gap: 4px; align-items: center; }
.tl-zoom-group .tiny-btn.active { border-color: var(--accent); background: var(--accent-soft); color: var(--text); }
.tl-notion-shell { display: flex; background: var(--bg-2); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; min-height: 240px; }
.tl-fixed-col { width: 190px; min-width: 190px; border-right: 1px solid var(--border); background: var(--bg-2); z-index: 2; display: flex; flex-direction: column; }
.tl-fixed-head { height: 38px; display: flex; align-items: center; padding: 0 12px; font-size: 0.75rem; font-weight: 600; color: var(--muted); border-bottom: 1px solid var(--border); }
.tl-fixed-row { height: 46px; display: flex; align-items: center; gap: 8px; padding: 0 12px; border-bottom: 1px solid rgba(255,255,255,0.04); cursor: pointer; font-size: 0.84rem; }
.tl-fixed-row:hover { background: rgba(255,255,255,0.03); }
.tl-fixed-title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
.tl-status-dot { width: 8px; height: 8px; border-radius: 999px; flex: 0 0 auto; background: var(--muted); }
.tl-status-dot.is-todo { background: #f59e0b; }
.tl-status-dot.is-doing { background: var(--accent); }
.tl-status-dot.is-done { background: #10b981; }
.tl-scroll-pane { flex: 1; overflow-x: auto; overflow-y: hidden; -webkit-overflow-scrolling: touch; touch-action: pan-x pan-y; position: relative; }
.tl-canvas { position: relative; display: flex; flex-direction: column; }
.tl-scale-header { display: flex; border-bottom: 1px solid var(--border); background: var(--bg-2); }
.tl-day-cell { flex: 0 0 auto; display: flex; flex-direction: column; justify-content: center; padding: 0 6px; border-right: 1px solid rgba(255,255,255,0.05); font-variant-numeric: tabular-nums; user-select: none; }
.tl-day-cell.is-weekend { background: rgba(255,255,255,0.015); }
.tl-day-cell.is-today { background: rgba(239, 68, 68, 0.14); border-bottom: 2px solid var(--accent); }
.tl-day-top { font-size: 0.62rem; color: var(--muted); line-height: 1.1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tl-day-main { font-size: 0.72rem; font-weight: 600; line-height: 1.2; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tl-lanes-body { position: relative; }
.tl-lane-lines { position: relative; pointer-events: none; }
.tl-free-layer { position: absolute; inset: 0; pointer-events: none; z-index: 3; }
.tl-grid-bg { position: absolute; inset: 0; display: flex; pointer-events: none; }
.tl-grid-col { flex: 0 0 auto; height: 100%; border-right: 1px solid rgba(255,255,255,0.04); }
.tl-grid-col.is-weekend { background: rgba(255,255,255,0.012); }
.tl-today-line { position: absolute; top: 0; bottom: 0; width: 2px; background: var(--accent); z-index: 2; pointer-events: none; }
.tl-lane-row { position: relative; height: 46px; display: flex; align-items: center; border-bottom: 1px solid rgba(255,255,255,0.04); }
.tl-event-pill { position: absolute; pointer-events: auto; height: 32px; border-radius: 7px; padding: 0 10px; display: inline-flex; align-items: center; gap: 8px; flex-shrink: 0; box-sizing: border-box; background: var(--bg-1, var(--bg)); border: 1px solid var(--border); border-left-width: 4px; cursor: pointer; z-index: 3; white-space: nowrap; overflow: hidden; box-shadow: 0 2px 6px rgba(0,0,0,0.22); }
.tl-event-pill { touch-action: none; user-select: none; }
.tl-event-pill:hover { border-color: var(--accent); }
.tl-event-pill.is-dragging { cursor: grabbing; border-color: var(--accent); box-shadow: 0 8px 20px rgba(0,0,0,0.42); opacity: 0.95; }
.tl-event-pill.is-todo { border-left-color: #f59e0b; }
.tl-event-pill.is-doing { border-left-color: var(--accent); }
.tl-event-pill.is-done { border-left-color: #10b981; }
.tl-event-date { font-size: 0.7rem; color: var(--muted); font-variant-numeric: tabular-nums; }
.tl-event-name {
  flex: 1;
  text-align: center; font-size: 0.8rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; flex: 1; }
.tl-resize-handle { position: absolute; top: 0; bottom: 0; width: 10px; cursor: ew-resize; touch-action: none; z-index: 4; transition: background 0.12s; }
.tl-resize-left { left: 0; border-right: 1px solid rgba(255,255,255,0.25); background: linear-gradient(to left, transparent, rgba(255,255,255,0.16)); border-top-left-radius: 7px; border-bottom-left-radius: 7px; }
.tl-resize-right { right: 0; border-left: 1px solid rgba(255,255,255,0.25); background: linear-gradient(to right, transparent, rgba(255,255,255,0.16)); border-top-right-radius: 7px; border-bottom-right-radius: 7px; }
.tl-resize-handle:hover, .tl-event-pill.is-dragging .tl-resize-handle { background: rgba(255,255,255,0.42); }
@media (max-width: 640px) {
  .tl-fixed-col { width: 126px; min-width: 126px; }
  .tl-fixed-row { padding: 0 8px; font-size: 0.78rem; }
}

.ctx-menu { position: fixed; z-index: 60; width: 220px; background: var(--bg-2); border: 1px solid var(--border); border-radius: 10px; padding: 6px; box-shadow: 0 14px 32px rgba(0,0,0,0.45); display: flex; flex-direction: column; gap: 2px; }
.ctx-title { font-size: 0.72rem; font-weight: 700; color: var(--muted); padding: 4px 8px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); margin-bottom: 2px; }
.ctx-btn { background: transparent; border: none; color: var(--text); text-align: left; padding: 7px 8px; border-radius: 6px; font-size: 0.82rem; cursor: pointer; }
.ctx-btn:hover { background: var(--accent-soft); color: var(--accent); }
.ctx-btn.danger { color: #f43f5e; }
.ctx-space-box { padding: 6px; margin: 3px 0; border-radius: 6px; background: var(--bg-3); border: 1px solid var(--border); display: flex; flex-direction: column; gap: 5px; }
.ctx-space-btns { display: flex; gap: 4px; }

.drag-ghost { position: fixed; z-index: 70; pointer-events: none; transform: translate(-50%, -110%); padding: 7px 12px; border-radius: 8px; background: var(--accent); color: #fff; font-size: 0.84rem; font-weight: 700; box-shadow: 0 10px 24px rgba(0,0,0,0.4); white-space: nowrap; max-width: 240px; overflow: hidden; text-overflow: ellipsis; }

.modal-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.55); display: flex; align-items: center; justify-content: center; z-index: 50; padding: 16px; }
.modal-card { width: min(440px, 100%); background: var(--bg-2); border: 1px solid var(--border); border-radius: 12px; padding: 18px; display: flex; flex-direction: column; gap: 12px; max-height: 88dvh; overflow-y: auto; }
.wide-modal { width: min(620px, 100%); }
.modal-row, .cb-form { display: flex; gap: 6px; flex-wrap: wrap; }
.cb-sub { font-size: 0.72rem; color: var(--muted); margin-top: 2px; }
.cb-actions { display: flex; gap: 4px; }
.logs-list { display: flex; flex-direction: column; gap: 4px; max-height: 150px; overflow-y: auto; }
.log-row { font-size: 0.74rem; padding: 5px 7px; border-radius: 5px; background: var(--bg-1); border: 1px solid var(--border); display: flex; gap: 8px; align-items: baseline; }
.log-row span { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.secret-box { padding: 10px; border-radius: 8px; background: var(--bg-1); border: 1px dashed var(--accent); display: flex; flex-direction: column; gap: 8px; }
.secret-box-label { font-size: 0.76rem; color: var(--muted); user-select: none; -webkit-user-select: none; }
.secret-box-row { display: flex; align-items: center; gap: 8px; }
.secret-key-code { flex: 1; min-width: 0; padding: 7px 9px; border-radius: 6px; background: var(--bg-2); border: 1px solid var(--border); color: var(--text); font-size: 0.78rem; word-break: break-all; user-select: all; -webkit-user-select: all; cursor: pointer; }
.secret-copy-btn { flex-shrink: 0; white-space: nowrap; }
.keys-list { display: flex; flex-direction: column; gap: 6px; max-height: 180px; overflow-y: auto; }
.key-item { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-size: 0.82rem; padding: 6px 8px; background: var(--bg-1); border-radius: 6px; }

.empty-msg { padding: 28px; color: var(--muted); text-align: center; margin: auto; }
.m-nav { display: none; }



.tpl-section-head { display: flex; align-items: center; justify-content: space-between; margin-top: 10px; padding-right: 4px; }
.tpl-side-row { display: flex; align-items: center; gap: 2px; }
.tpl-side-main { flex: 1; min-width: 0; }
.mini-ic-btn { background: transparent; border: 1px solid transparent; color: var(--muted); border-radius: 5px; padding: 3px 5px; font-size: 0.75rem; cursor: pointer; line-height: 1; }
.mini-ic-btn:hover { background: var(--bg-3); color: var(--text); border-color: var(--border); }
.mini-ic-btn.danger-txt:hover { color: #ff6b6b; }
.tpl-empty-hint { display: flex; align-items: center; gap: 6px; padding: 4px 8px; flex-wrap: nowrap; }
.tpl-manager-list { display: flex; flex-wrap: wrap; gap: 6px; margin: 10px 0; }
.tpl-form-fields { display: flex; flex-direction: column; gap: 8px; margin-bottom: 12px; }
.tpl-textarea { width: 100%; padding: 8px 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg-1); color: var(--text); font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.83rem; resize: vertical; }
.tpl-modal-actions { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
.tpl-modal-right { display: flex; gap: 6px; margin-left: auto; }

.tpl-side-row { border-radius: 6px; position: relative; }
.tpl-side-row.is-dragging { opacity: 0.45; }
.tpl-side-row.tpl-drop-before { border-top: 2px solid var(--accent); }
.tpl-side-row.tpl-drop-after { border-bottom: 2px solid var(--accent); }
.tpl-drag-grip { touch-action: none; -webkit-user-select: none; user-select: none; cursor: grab; background: transparent; border: none; color: var(--muted); font-size: 0.92rem; padding: 2px 3px; border-radius: 4px; flex-shrink: 0; line-height: 1; }
.tpl-drag-grip:hover { color: var(--text); background: var(--bg-1); }
.tpl-drag-grip:active { cursor: grabbing; }

.tpl-icon-picker { display: flex; flex-wrap: wrap; gap: 5px; padding: 6px; border-radius: 6px; background: var(--bg-2); border: 1px solid var(--border); }

.share-modal-card {
  position: relative;
  z-index: 100;
  width: min(460px, 100%);
  max-height: 90dvh;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px;
  border-radius: 12px;
  background: #ffffff !important;
  color: #0f172a !important;
  opacity: 1 !important;
  border: 2px solid #94a3b8 !important;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.45) !important;
}
.bn-root.dark .share-modal-card {
  background: #14171f !important;
  color: #f8fafc !important;
  border: 2px solid #475569 !important;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.75) !important;
}
.share-modal-card .share-modal-doc {
  font-size: 0.9rem;
  font-weight: 700;
  padding: 9px 12px;
  border-radius: 8px;
  background: #e2e8f0 !important;
  color: #0f172a !important;
  border: 1px solid #94a3b8 !important;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bn-root.dark .share-modal-card .share-modal-doc {
  background: #232836 !important;
  color: #f8fafc !important;
  border-color: #475569 !important;
}
.share-modal-card .share-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.share-modal-card .share-group-title {
  font-size: 0.8rem;
  font-weight: 700;
  color: #1e293b !important;
}
.bn-root.dark .share-modal-card .share-group-title {
  color: #e2e8f0 !important;
}
.share-modal-card .share-choices-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  width: 100%;
}
.share-modal-card .share-choices-col {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
}
.share-modal-card .share-choice-btn {
  display: flex !important;
  align-items: center !important;
  justify-content: flex-start !important;
  gap: 8px !important;
  width: 100% !important;
  min-width: 0 !important;
  min-height: 46px !important;
  padding: 10px 12px !important;
  border-radius: 9px !important;
  border: 1.5px solid #94a3b8 !important;
  background: #f1f5f9 !important;
  color: #0f172a !important;
  -webkit-text-fill-color: #0f172a !important;
  font-size: 0.85rem !important;
  font-weight: 600 !important;
  line-height: 1.25 !important;
  text-align: left !important;
  cursor: pointer;
  opacity: 1 !important;
  overflow: visible !important;
}
.bn-root.dark .share-modal-card .share-choice-btn {
  border: 1.5px solid #475569 !important;
  background: #1e2330 !important;
  color: #f8fafc !important;
  -webkit-text-fill-color: #f8fafc !important;
}
.share-modal-card .share-choice-btn.selected,
.bn-root.dark .share-modal-card .share-choice-btn.selected {
  background: #be123c !important;
  color: #ffffff !important;
  -webkit-text-fill-color: #ffffff !important;
  border: 2px solid #0f172a !important;
  font-weight: 700 !important;
  box-shadow: 0 0 0 2px #be123c !important;
}
.share-modal-card .share-choice-btn.disabled-choice,
.share-modal-card .share-choice-btn:disabled {
  opacity: 0.35 !important;
  cursor: not-allowed !important;
  box-shadow: none !important;
}
.share-modal-foot {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
  padding-top: 10px;
  border-top: 1px solid #cbd5e1;
  flex-shrink: 0;
}
.bn-root.dark .share-modal-foot {
  border-top-color: #334155;
}
.share-cancel-btn {
  min-height: 40px;
  padding: 8px 14px;
  border-radius: 8px;
  border: 1.5px solid #64748b;
  background: #ffffff;
  color: #0f172a;
  font-size: 0.85rem;
  font-weight: 600;
  cursor: pointer;
}
.bn-root.dark .share-cancel-btn {
  background: #1e2330;
  color: #f8fafc;
  border-color: #475569;
}
.share-exec-btn {
  min-height: 40px;
  padding: 8px 16px;
  border-radius: 8px;
  border: none;
  background: #be123c;
  color: #ffffff;
  font-size: 0.85rem;
  font-weight: 700;
  cursor: pointer;
}
.share-exec-btn:disabled {
  opacity: 0.38;
  cursor: not-allowed;
}
@media (max-width: 560px) {
  .share-modal-card .share-choices-row {
    grid-template-columns: 1fr !important;
  }
}

a.m-btn, .m-btn { text-decoration: none !important; }
.attach-clip-badge,
.attach-clip-badge * {
  text-decoration: none !important;
  overflow: visible !important;
}
.attach-clip-badge {
  position: relative !important;
  display: inline-flex !important;
  align-items: center !important;
  justify-content: center !important;
  vertical-align: middle !important;
  margin-right: 5px !important;
  padding: 2px 0 2px 1px !important;
  line-height: 1.35 !important;
  font-size: 0.95em !important;
}
.attach-count-circle {
  position: relative !important;
  top: -0.18em !important;
  margin-left: 0 !important;
  margin-right: 2px !important;
  display: inline-flex !important;
  align-items: center !important;
  justify-content: center !important;
  min-width: 10px !important;
  height: 10px !important;
  padding: 0 2px !important;
  border-radius: 999px !important;
  background: #f97316 !important;
  color: #ffffff !important;
  font-size: 0.46rem !important;
  font-weight: 700 !important;
  line-height: 1 !important;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.35) !important;
}
.page-item-title,
.k-title,
.cal-title,
.tl-fixed-title,
.tl-event-name {
  overflow: visible !important;
}

.tl-urgency-meta {
  font-size: 0.68rem;
  font-weight: 700;
  white-space: nowrap;
  flex-shrink: 0;
  padding-right: 4px;
}

.tl-event-pill.is-todo,
.tl-event-pill.is-doing,
.tl-event-pill.is-done {
  border-left-width: 4px !important;
}
.k-card {
  border-left-width: 4px !important;
}
.cal-row {
  border-left-width: 4px !important;
}

/* === SISTEMA PÁSIT (TABLÓN DE POST-ITS SOBRE CORCHO) === */
.pasit-overlay {
  position: fixed;
  inset: 0;
  width: 100vw;
  height: 100dvh;
  z-index: 1200;
  display: flex;
  flex-direction: column;
  overscroll-behavior: none;
  background-color: #8c5832;
  background-image:
    radial-gradient(rgba(55, 28, 10, 0.28) 1px, transparent 0),
    radial-gradient(rgba(232, 185, 132, 0.22) 1px, transparent 0),
    linear-gradient(145deg, #9b633a 0%, #7d4c29 55%, #693e20 100%);
  background-size: 18px 18px, 27px 27px, 100% 100%;
  background-position: 0 0, 9px 13px, 0 0;
  overflow: hidden;
}
.pasit-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  background: rgba(24, 15, 9, 0.78);
  backdrop-filter: blur(8px);
  border-bottom: 2px solid rgba(255, 224, 178, 0.22);
  color: #fff7ed;
  flex-shrink: 0;
}
.pasit-brand { display: flex; align-items: center; gap: 10px; }
.pasit-pin-badge { font-size: 1.4rem; }
.pasit-title { font-weight: 800; font-size: 1.05rem; letter-spacing: 0.02em; }
.pasit-sub { font-size: 0.76rem; color: #fed7aa; opacity: 0.9; }
.pasit-actions { display: flex; align-items: center; gap: 8px; }
.pasit-add-btn {
  background: #facc15;
  color: #1c1917;
  border: none;
  border-radius: 8px;
  padding: 8px 14px;
  font-weight: 700;
  font-size: 0.86rem;
  cursor: pointer;
}
.pasit-add-btn:hover { filter: brightness(1.05); }
.pasit-close-btn {
  background: rgba(255, 255, 255, 0.14);
  color: #fff7ed;
  border: 1px solid rgba(255, 255, 255, 0.25);
  border-radius: 8px;
  padding: 8px 12px;
  font-weight: 600;
  font-size: 0.84rem;
  cursor: pointer;
}
.pasit-close-btn:hover { background: rgba(239, 68, 68, 0.35); }
.pasit-board {
  position: relative;
  flex: 1;
  width: 100%;
  height: 100%;
  overflow: hidden;
  touch-action: none;
  padding: 16px;
}
.pasit-empty {
  position: relative;
  margin: 12vh auto 0;
  width: fit-content;
  text-align: center;
  background: rgba(24, 15, 9, 0.72);
  color: #fff7ed;
  padding: 24px 30px;
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pasit-card {
  position: absolute;
  cursor: grab;
  user-select: none;
  -webkit-user-select: none;
  touch-action: none;
  will-change: left, top, transform;
  border-width: 1px;
  border-style: solid;
  border-radius: 4px;
  padding: 14px 12px 10px;
  box-shadow: 0 10px 22px rgba(0, 0, 0, 0.34), 0 2px 5px rgba(0, 0, 0, 0.22);
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 8px;
  transition: box-shadow 0.15s ease;
}
.pasit-card.is-dragging {
  cursor: grabbing;
  box-shadow: 0 18px 34px rgba(0, 0, 0, 0.5);
  z-index: 25;
}
.pasit-card:hover {
  box-shadow: 0 14px 28px rgba(0, 0, 0, 0.44);
}
.pasit-card-tape {
  position: absolute;
  top: -8px;
  left: 50%;
  transform: translateX(-50%);
  width: 54px;
  height: 15px;
  background: rgba(255, 255, 255, 0.46);
  border: 1px solid rgba(255, 255, 255, 0.25);
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.15);
  pointer-events: none;
}
.pasit-size-sm { width: 200px; min-height: 185px; }
.pasit-size-md { width: 255px; min-height: 230px; }
.pasit-size-lg { width: 325px; min-height: 290px; }
.pasit-fsize-sm .pasit-text, .pasit-fsize-sm .pasit-textarea { font-size: 0.85rem; line-height: 1.35; }
.pasit-fsize-md .pasit-text, .pasit-fsize-md .pasit-textarea { font-size: 1.05rem; line-height: 1.4; }
.pasit-fsize-lg .pasit-text, .pasit-fsize-lg .pasit-textarea { font-size: 1.3rem; line-height: 1.42; }
.pasit-fsize-xl .pasit-text, .pasit-fsize-xl .pasit-textarea { font-size: 1.6rem; line-height: 1.45; }
.pasit-font-hand .pasit-text, .pasit-font-hand .pasit-textarea {
  font-family: 'Segoe Print', 'Bradley Hand', 'Comic Sans MS', cursive;
}
.pasit-font-type .pasit-text, .pasit-font-type .pasit-textarea {
  font-family: 'Courier New', 'Lucida Console', monospace;
}
.pasit-font-sans .pasit-text, .pasit-font-sans .pasit-textarea {
  font-family: system-ui, -apple-system, 'Segoe UI', sans-serif;
}
.pasit-card-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.pasit-colors { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; }
.pasit-dot {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border-width: 1.5px;
  border-style: solid;
  cursor: pointer;
  padding: 0;
}
.pasit-dot.active { outline: 2px solid #111827; outline-offset: 1px; transform: scale(1.12); }
.pasit-tools-mini { display: flex; align-items: center; gap: 3px; }
.pasit-mini-btn {
  background: rgba(255, 255, 255, 0.55);
  color: #111827;
  border: 1px solid rgba(0, 0, 0, 0.18);
  border-radius: 5px;
  padding: 2px 6px;
  font-size: 0.78rem;
  font-weight: 700;
  cursor: pointer;
}
.pasit-mini-btn:hover { background: rgba(255, 255, 255, 0.85); }
.pasit-mini-btn.danger:hover { background: #ef4444; color: #fff; }
.pasit-body { flex: 1; display: flex; cursor: text; }
.pasit-text {
  width: 100%;
  white-space: pre-wrap;
  word-break: break-word;
}
.pasit-textarea {
  width: 100%;
  min-height: 110px;
  flex: 1;
  background: rgba(255, 255, 255, 0.35);
  border: 1px dashed rgba(0, 0, 0, 0.3);
  border-radius: 6px;
  padding: 6px 8px;
  resize: vertical;
  outline: none;
}
.pasit-card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  padding-top: 6px;
  border-top: 1px solid rgba(0, 0, 0, 0.12);
}
.pasit-sel {
  background: rgba(255, 255, 255, 0.6);
  color: #111827;
  border: 1px solid rgba(0, 0, 0, 0.2);
  border-radius: 5px;
  padding: 2px 4px;
  font-size: 0.72rem;
  font-weight: 600;
  cursor: pointer;
  max-width: 34%;
}


/* === LIMPIEZA Y ESTÉTICA DE BARRA LATERAL === */
.col-side .label-caps {
  margin-top: 14px;
  margin-bottom: 6px;
  padding-top: 10px;
  border-top: 1px solid rgba(255, 255, 255, 0.06);
  letter-spacing: 0.07em;
  opacity: 0.78;
}
.col-side .label-caps:first-child {
  margin-top: 2px;
  padding-top: 0;
  border-top: none;
}
.icon-toggle-btn {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.06);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 0.95rem;
  cursor: pointer;
  flex-shrink: 0;
}
.icon-toggle-btn:hover {
  background: rgba(255, 255, 255, 0.14);
}
.space-item-row .icon-btn,
.space-item-row .tiny-btn,
.tpl-side-row .icon-btn,
.tpl-side-row .tiny-btn {
  opacity: 0;
  transition: opacity 0.14s ease;
}
.space-item-row:hover .icon-btn,
.space-item-row:hover .tiny-btn,
.space-item-row.active .icon-btn,
.space-item-row.active .tiny-btn,
.tpl-side-row:hover .icon-btn,
.tpl-side-row:hover .tiny-btn {
  opacity: 0.85;
}
.space-item-row .icon-btn:hover,
.space-item-row .tiny-btn:hover,
.tpl-side-row .icon-btn:hover,
.tpl-side-row .tiny-btn:hover {
  opacity: 1;
}
.col-side .side-btn {
  border-radius: 8px;
  gap: 6px;
}


/* === DESPLEGABLE DE ESPACIOS === */
.spaces-collapse-btn {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: transparent;
  border: none;
  padding: 10px 4px 6px;
  margin-top: 10px;
  border-top: 1px solid rgba(255, 255, 255, 0.06);
  cursor: pointer;
  color: inherit;
}
.spaces-collapse-btn:hover .collapse-chevron {
  opacity: 1;
}
.collapse-chevron {
  font-size: 0.85rem;
  opacity: 0.72;
  transition: transform 0.15s ease, opacity 0.15s ease;
}
.spaces-collapsible-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
}


/* === DESPLEGABLE DE ARCHIVOS/NOTAS EN BARRA LATERAL === */
.sidebar-pages-drawer {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 4px;
  padding-bottom: 8px;
}
.sidebar-pages-drawer .pages-top {
  padding: 4px 2px;
  border-bottom: none;
  flex-wrap: wrap;
}
.sidebar-pages-drawer .col-scroll {
  overflow: visible;
  padding: 0;
}


/* === ANCHO COMPLETO PARA COLUMNA PRINCIPAL HASTA LA DERECHA === */
.bn-shell {
  grid-template-columns: 245px minmax(0, 1fr) !important;
  width: 100%;
}
.col-main {
  min-width: 0;
  width: 100%;
  max-width: 100%;
}
.top-viewbar {
  flex-wrap: wrap;
  gap: 8px;
}
.viewbar-left,
.viewbar-right {
  flex-wrap: wrap;
}
.doc-meta-strip {
  flex-wrap: wrap;
}



/* === ORDEN LÓGICO DE ACCIONES EN CABECERA DE NOTA === */
.doc-action-sep {
  width: 1px;
  height: 18px;
  background: var(--border);
  margin: 0 4px;
}
.m-btn.danger-action {
  border-color: rgba(244, 63, 94, 0.35);
  color: #fda4af;
}
.m-btn.danger-action:hover {
  background: rgba(244, 63, 94, 0.16);
  border-color: #f43f5e;
  color: #fff;
}


/* === REMATES FINALES DE ESTÉTICA Y LEGIBILIDAD === */
.save-label {
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--bg-2);
  border: 1px solid var(--border);
  font-size: 0.73rem;
}
.m-btn.danger-action {
  opacity: 0.68;
  transition: opacity 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}
.m-btn.danger-action:hover {
  opacity: 1;
}
.preview-pane h1 strong,
.preview-pane h2 strong,
.preview-pane h3 strong,
.preview-pane li strong {
  font-weight: 700;
}


/* === AJUSTES TÁCTILES Y DE VISIBILIDAD EN MÓVIL === */



/* === REPARTO DE PESTAÑAS EN MÓVIL (ESPACIOS / PÁGINAS / PLANTILLAS / VISTA) === */



/* === EVITAR SOLAPE DE TÍTULO DE NOTA CON BOTÓN '+' === */
.page-item-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.page-item-title {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden !important;
  text-overflow: ellipsis !important;
  white-space: nowrap !important;
}
.subpage-plus {
  flex-shrink: 0;
}


/* === DESPLEGABLE DE ETIQUETAS CON SEPARADOR DEBAJO DE ARCHIVOS / NOTAS EN MÓVIL === */
.mobile-after-notes-divider {
  display: none;
}
.tags-collapsible-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 4px;
}



.tag-search-wrap {
  margin-bottom: 4px;
}


.space-search-wrap {
  margin-bottom: 4px;
}


/* === PLANTILLAS RÁPIDAS CONTRAÍDAS DEBAJO DE ETIQUETAS (MÓVIL Y ESCRITORIO) === */
.section-after-tags-divider {
  display: block;
  border: none;
  border-top: 1px solid var(--border);
  margin: 10px 0 8px;
}
.tpl-collapse-header {
  display: flex;
  align-items: center;
  gap: 4px;
}
.tpl-collapsible-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 4px;
}



/* === LIMPIEZA DE SEPARADORES Y RESPIRO VISUAL === */
.mobile-after-notes-divider {
  display: none !important;
}
.section-after-tags-divider {
  display: block;
  border: none;
  border-top: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
  margin: 12px 0 8px;
}
.spaces-collapse-btn {
  border-bottom: none !important;
  padding-top: 8px !important;
  padding-bottom: 8px !important;
}
.tpl-after-tags-section {
  border-top: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
  margin-top: 12px;
  padding-top: 8px;
}

/* === UNIFIED MOBILE RULES (max-width: 900px) === */
@media (max-width: 900px) {
  html,
  body,
  #app {
    height: auto;
    min-height: 100dvh;
    overflow-x: hidden;
    overflow-y: auto;
    -webkit-overflow-scrolling: touch;
  }
  .bn-root {
    height: auto;
    min-height: 100dvh;
    overflow-x: hidden;
    overflow-y: visible;
  }
  .bn-shell {
    display: flex;
    flex-direction: column;
    grid-template-columns: 1fr;
    min-height: 0;
    overflow: visible;
  }
  .col-spaces,
  .col-pages,
  .col-main {
    display: none;
    border-right: none;
  }
  .col-spaces.m-show,
  .col-pages.m-show,
  .col-main.m-show {
    display: flex;
    flex-direction: column;
    width: 100%;
    height: auto;
    min-height: 0;
    overflow: visible;
  }
  .col-main.m-show .view-pad {
    flex: none;
    height: auto;
    min-height: 0;
    overflow: visible;
    padding-bottom: 96px;
  }
  .m-back, .m-go-view-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    white-space: nowrap;
    flex-shrink: 0;
  }
  .doc-split.mode-split {
    grid-template-columns: 1fr;
    grid-template-rows: 1fr 1fr;
  }
  .doc-textarea {
    border-right: none;
    border-bottom: 1px solid var(--border);
    padding: 14px;
    font-size: 16px;
  }
  .kanban-grid {
    display: flex;
    flex-direction: column;
    grid-template-columns: 1fr;
    gap: 14px;
    height: auto;
    overflow: visible;
    flex-shrink: 0;
  }
  .kanban-col {
    height: auto;
    max-height: none;
    overflow: visible;
    flex-shrink: 0;
  }
  .m-nav {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    border-top: 1px solid var(--border);
    background: var(--bg-2);
    flex-shrink: 0;
  }
  .m-nav button {
    padding: 10px 4px;
    border: none;
    background: transparent;
    color: var(--muted);
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .m-nav button.active {
    color: var(--accent);
    background: var(--accent-soft);
  }

  .bn-shell {
  grid-template-columns: 1fr !important;
  }
  .space-item-row .icon-btn,
  .space-item-row .tiny-btn,
  .tpl-side-row .icon-btn,
  .tpl-side-row .tiny-btn {
  opacity: 0.85;
  .space-drag-handle,
  .drag-handle,
  .k-drag-handle,
  .tpl-drag-grip {
  min-width: 28px;
  min-height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  .col-spaces.m-show .m-only-tpl-tags:not(.m-show-in-extras) {
  display: none;
  .col-spaces.m-show .m-only-tags:not(.m-show-in-pages) {
  .col-spaces.m-show .m-only-sp-notes:not(.m-show-in-pages):not(.m-show-in-spaces) {
  .col-spaces.m-show.m-spaces-mode .m-only-sp-notes.m-show-in-spaces {
  display: block;
  .col-spaces.m-show.m-spaces-mode .spaces-collapse-btn ~ .m-only-sp-notes {
  .col-spaces.m-show.m-pages-mode .m-only-sp-notes.m-show-in-pages,
  .col-spaces.m-show.m-pages-mode .m-only-tags.m-show-in-pages {
  .col-spaces.m-show.m-pages-mode .mobile-after-notes-divider {
  border: none;
  border-top: 1px solid var(--border);
  margin: 10px 0 8px;
  .col-spaces.m-show.m-pages-mode .section-after-tags-divider {
  .col-spaces.m-show.m-pages-mode .m-only-tpl-tags.tpl-after-tags-section {
  display: block !important;
}
}
}
}
}
}
}
}
}
}
}
}
.primary-sm.is-enter-pressed {
  outline: 2px solid currentColor;
  outline-offset: 2px;
  transform: scale(0.98);
}

.tpl-group-label { font-size: 10px; font-weight: 700; letter-spacing: 0.06em; opacity: 0.65; padding: 4px 8px 2px; }
.tpl-group-empty { font-size: 12px; opacity: 0.6; padding: 2px 8px 6px; }
.tpl-group-divider { height: 1px; background: var(--border); opacity: 0.85; margin: 8px 6px; }

.spaces-collapsible-body,
.sidebar-pages-drawer,
.tags-collapsible-body,
.tpl-collapsible-body {
  scrollbar-width: thin;
}

/* === SEPARADORES LIMPIOS SIN REDUNDANCIA EN SIDEBAR === */
.section-after-tags-divider {
  display: none !important;
}
.tpl-after-tags-section {
  border-top: none !important;
  margin-top: 0 !important;
  padding-top: 0 !important;
}
.tpl-group-divider {
  height: 1px;
  background: var(--border);
  opacity: 0.85;
  margin: 8px 6px;
}


/* === SIN SEPARADOR INFERIOR EN ETIQUETAS === */
.tags-collapsible-body,
.m-only-tpl-tags:not(.tpl-after-tags-section) {
  border-bottom: none !important;
  padding-bottom: 0 !important;
}


/* === SIN LINEA DEBAJO DE ETIQUETAS (.mobile-tags-after-notes) === */
.mobile-tags-after-notes,
.m-only-tags,
.tags-collapsible-body {
  border-bottom: none !important;
  box-shadow: none !important;
}


/* === MODO MOVIL: MISMOS SEPARADORES Y DESPLEGABLES === */
@media (max-width: 900px) {
  .col-spaces.m-show .section-after-tags-divider,
  .col-spaces.m-show .mobile-after-notes-divider {
    display: none !important;
  }
  .col-spaces.m-show .tpl-after-tags-section,
  .col-spaces.m-show .tpl-after-tags-section .spaces-collapse-btn {
    border-top: none !important;
    margin-top: 0 !important;
    padding-top: 0 !important;
  }
  .col-spaces.m-show .mobile-tags-after-notes,
  .col-spaces.m-show .m-only-tags,
  .col-spaces.m-show .tags-collapsible-body {
    border-bottom: none !important;
    box-shadow: none !important;
  }
  .col-spaces.m-show .spaces-collapsible-body,
  .col-spaces.m-show .sidebar-pages-drawer,
  .col-spaces.m-show .tags-collapsible-body,
  .col-spaces.m-show .tpl-collapsible-body {
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
  }
}


/* === BOTONES DE PLANTILLAS EN UNA LINEA Y ESTILO UNIFORME === */
.tpl-empty-hint {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 6px;
  flex-wrap: nowrap;
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}
.tpl-empty-hint .tiny-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  white-space: nowrap;
  flex: 1 1 auto;
  min-width: 0;
  box-sizing: border-box;
  font-size: 0.65rem;
  font-weight: 500;
  letter-spacing: -0.01em;
  padding: 5px 6px;
  line-height: 1.2;
}
@media (max-width: 900px) {
  .col-spaces.m-show .tpl-empty-hint {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    flex-wrap: nowrap;
  }
  .col-spaces.m-show .tpl-empty-hint .tiny-btn {
    white-space: nowrap;
    flex: 1 1 0;
    min-width: 0;
    font-size: 0.76rem;
    padding: 5px 6px;
  }
}



/* === SEPARADOR FORZADO MOVIL ETIQUETAS -> PLANTILLAS === */
@media (max-width: 900px) {
  .col-spaces .tpl-after-tags-section .section-after-tags-divider,
  .col-spaces.m-show .tpl-after-tags-section .section-after-tags-divider {
    display: block !important;
    width: 100% !important;
    height: 1px !important;
    min-height: 1px !important;
    background-color: var(--border) !important;
    border: none !important;
    margin: 10px 0 8px !important;
    padding: 0 !important;
    opacity: 1 !important;
    visibility: visible !important;
    flex-shrink: 0 !important;
  }
}

/* Sistema responsive: 2 filas centradas por defecto y 1 sola línea centrada en modo foco amplio */
.bn-root .doc-meta-strip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 8px 12px;
  padding: 8px 14px;
  border-bottom: 1px solid var(--border);
}

.bn-root .doc-meta-strip > .meta-select,
.bn-root .doc-meta-strip > .check-inline {
  flex: 0 1 auto;
  min-height: 30px;
  border-radius: 999px;
}

.bn-root .doc-meta-strip > .check-inline {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 2px 10px;
  background: color-mix(in srgb, var(--bg-2) 75%, transparent);
}

@media (max-width: 768px) {
.bn-root .doc-meta-strip > .doc-right-modes {
  flex: 1 1 100%;
  margin-left: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 8px;
  margin-top: 2px;
  border-top: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
}
}

.bn-root .doc-right-modes .m-btn {
  min-height: 30px;
  border-radius: 999px;
  padding: 4px 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  white-space: nowrap;
}

.bn-root .doc-right-modes .doc-action-sep {
  width: 1px;
  height: 18px;
  background: var(--border);
  margin: 0 4px;
  flex-shrink: 0;
}

@media (min-width: 1180px) {
  .bn-root.focus-on .doc-meta-strip {
    flex-wrap: nowrap;
    justify-content: center;
    gap: 6px 8px;
    padding: 6px 12px;
    overflow-x: auto;
  }
  .bn-root.focus-on .doc-meta-strip > .meta-select {
    max-width: 132px;
    font-size: 0.75rem;
    padding: 3px 7px;
  }
  .bn-root.focus-on .doc-meta-strip > .check-inline {
    padding: 2px 8px;
    font-size: 0.76rem;
    white-space: nowrap;
  }
  .bn-root.focus-on .doc-meta-strip > .doc-right-modes {
    flex: 0 1 auto;
    flex-wrap: nowrap;
    justify-content: center;
    gap: 5px;
    padding-top: 0;
    margin-top: 0;
    border-top: none;
    padding-left: 8px;
    margin-left: 4px;
    border-left: 1px solid var(--border);
  }
  .bn-root.focus-on .doc-right-modes .m-btn {
    padding: 3px 9px;
    font-size: 0.74rem;
  }
}

@media (max-width: 768px) {
  .bn-root .doc-meta-strip {
    padding: 6px 8px;
    gap: 5px 6px;
  }
  .bn-root .doc-meta-strip > .meta-select {
    flex: 1 1 30%;
    max-width: 34%;
    min-width: 0;
    min-height: 28px;
    font-size: 0.72rem;
    padding: 2px 6px;
    text-overflow: ellipsis;
  }
  .bn-root .doc-meta-strip > .check-inline {
    flex: 0 1 auto;
    min-height: 28px;
    font-size: 0.72rem;
    padding: 2px 7px;
    gap: 4px;
  }
  .bn-root .doc-meta-strip > .check-inline .meta-date {
    max-width: 106px;
    min-height: 24px;
    font-size: 0.69rem;
    padding: 1px 4px;
  }
  .bn-root .doc-meta-strip > .doc-right-modes {
    flex: 1 1 100%;
    justify-content: center;
    gap: 4px;
    padding-top: 5px;
    margin-top: 1px;
  }
  .bn-root .doc-right-modes .m-btn {
    padding: 3px 8px;
    font-size: 0.72rem;
    min-height: 28px;
  }
  .bn-root .doc-right-modes .doc-action-sep {
    height: 15px;
    margin: 0 2px;
  }
}


/* Ocultar barra inferior duplicada (.m-nav) en modo móvil al usarse los botones superiores */
@media (max-width: 768px) {
  .bn-root .m-nav {
    display: none !important;
  }
}


/* Refinado visual PRO para cabecera, chips, vistas y barra de estado (responsive) */
.bn-root .viewbar-right {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.bn-root .viewbar-right .stats-pill,
.bn-root .viewbar-right .save-label {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 0.74rem;
  font-weight: 600;
  white-space: nowrap;
  border: 1px solid var(--border);
  background: color-mix(in srgb, var(--bg-2) 82%, transparent);
  color: var(--muted);
}

.bn-root .viewbar-right .save-label {
  color: var(--text);
}

.bn-root .viewbar-right .m-btn {
  min-height: 28px;
  border-radius: 999px;
  padding: 3px 10px;
  font-size: 0.75rem;
  white-space: nowrap;
}

@media (max-width: 768px) {
  .bn-root .top-search-filters-bar .q-chips-row,
  .bn-root .top-search-filters-bar .quick-chips {
    display: flex;
    flex-wrap: nowrap;
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
    gap: 6px;
    padding-bottom: 2px;
  }
  .bn-root .top-search-filters-bar .q-chips-row::-webkit-scrollbar,
  .bn-root .top-search-filters-bar .quick-chips::-webkit-scrollbar {
    display: none;
  }
  .bn-root .top-search-filters-bar .q-chip {
    flex-shrink: 0;
    border-radius: 999px;
  }
  .bn-root .top-viewbar {
    flex-direction: column;
    align-items: stretch;
  }
  .bn-root .viewbar-right {
    width: 100%;
    flex-wrap: nowrap;
    justify-content: flex-start;
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
    padding: 6px 4px 2px;
    margin-top: 4px;
    border-top: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
    gap: 4px;
  }
  .bn-root .viewbar-right::-webkit-scrollbar {
    display: none;
  }
  .bn-root .viewbar-right .stats-pill,
  .bn-root .viewbar-right .save-label,
  .bn-root .viewbar-right .m-btn {
    flex-shrink: 0;
    min-height: 26px;
    font-size: 0.68rem;
    padding: 2px 6px;
    gap: 3px;
  }
}


/* Estadísticas y estado de guardado alineados junto a Timeline en .viewbar-left */
.bn-root .viewbar-left .stats-pill,
.bn-root .viewbar-left .save-label {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 0.73rem;
  font-weight: 600;
  white-space: nowrap;
}

.bn-root .viewbar-left .save-label {
  color: var(--text);
}

@media (max-width: 768px) {
  .bn-root .viewbar-left .v-btn + .stats-pill {
    margin-left: 2px;
  }
}


@media (max-width: 768px) {
  .bn-root .doc-meta-strip {
    flex-direction: row;
  }
  .bn-root .doc-meta-strip > .doc-right-modes {
    order: 10;
    border-top: none;
    border-bottom: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
    padding-top: 2px;
    padding-bottom: 6px;
    margin-top: 2px;
    margin-bottom: 2px;
  }
}


/* Centrado limpio de .viewbar-left en móvil y escritorio */
.bn-root .viewbar-left {
  justify-content: center;
}

@media (max-width: 768px) {
  .bn-root .viewbar-left {
    width: 100%;
    justify-content: center;
  }
}


/* Móvil: fila de acciones (Adjuntar..papelera) colocada debajo de Editar/Dividido/Vista */
@media (max-width: 768px) {
  .bn-root .doc-meta-strip > .doc-right-modes {
    order: 1;
    width: 100%;
    justify-content: center;
    border-top: none;
    border-bottom: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
    padding-top: 2px;
    padding-bottom: 6px;
    margin-top: 2px;
    margin-bottom: 2px;
  }
  .bn-root .doc-meta-strip > :not(.doc-right-modes) {
    order: 2;
  }
}


/* Orden móvil: metadatos -> Editar/Dividido/Vista (equitativos) -> Adjuntar..papelera */
@media (max-width: 768px) {
  .bn-root .doc-meta-strip > :not(.doc-right-modes) {
    order: 1;
  }
  .bn-root .doc-meta-strip > .doc-right-modes {
    order: 2;
    display: flex;
    width: 100%;
    justify-content: stretch;
    align-items: stretch;
    gap: 6px;
    border-top: none;
    border-bottom: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
    padding-top: 2px;
    padding-bottom: 6px;
    margin-top: 2px;
    margin-bottom: 2px;
  }
  .bn-root .doc-meta-strip > .doc-right-modes .m-btn {
    flex: 1 1 0;
    min-width: 0;
    justify-content: center;
    text-align: center;
  }
  .bn-root .doc-meta-strip > .viewbar-right {
    order: 3;
  }
}


/* Modo Editar hasta el final y modo Dividido 50% / 50% */
.bn-root .edit-pane,
.bn-root .preview-pane {
  min-height: 0;
  min-width: 0;
}

.bn-root .edit-pane {
  display: flex;
  flex-direction: column;
  flex: 1 1 0;
  height: 100%;
}

.bn-root .doc-textarea {
  flex: 1 1 0;
  width: 100%;
  height: 100%;
  min-height: 0;
}

.bn-root .editor-split:has(.preview-pane) > .edit-pane,
.bn-root .editor-split:has(.preview-pane) > .preview-pane {
  flex: 1 1 50%;
  min-height: 0;
}

@media (max-width: 768px) {
  .bn-root .col-main {
    flex: 1 1 0;
    min-height: 0;
    overflow: hidden;
  }
  .bn-root .editor-split {
    display: flex;
    flex-direction: column;
    flex: 1 1 0;
    width: 100%;
    height: 100%;
    min-height: 0;
    overflow: hidden;
  }
  .bn-root .editor-split > .edit-pane {
    flex: 1 1 0;
    width: 100%;
    height: 100%;
    max-height: 100%;
    min-height: 0;
  }
  .bn-root .editor-split:has(.preview-pane) > .edit-pane,
  .bn-root .editor-split:has(.preview-pane) > .preview-pane {
    flex: 0 0 50%;
    width: 100%;
    height: 50%;
    max-height: 50%;
    min-height: 0;
    overflow: hidden;
  }
  .bn-root .editor-split:has(.preview-pane) > .edit-pane .doc-textarea {
    border-right: none;
    border-bottom: 1px solid var(--border);
    overflow-y: auto;
  }
  .bn-root .editor-split:has(.preview-pane) > .preview-pane {
    overflow-y: auto;
  }
}

/* Escritorio (> 768px): evitar que Verificada salte sola sin foco */
@media (min-width: 769px) {
  .bn-root:not(.focus-on) .doc-meta-strip {
    gap: 6px;
    padding: 6px 12px;
  }
  .bn-root:not(.focus-on) .doc-meta-strip .meta-select,
  .bn-root:not(.focus-on) .doc-meta-strip .meta-date {
    font-size: 0.75rem;
    padding: 3px 6px;
    max-width: 138px;
  }
  .bn-root:not(.focus-on) .doc-meta-strip .check-inline {
    font-size: 0.75rem;
    gap: 3px;
    white-space: nowrap;
  }
  .bn-root:not(.focus-on) .doc-right-modes {
    gap: 4px;
  }
  .bn-root:not(.focus-on) .doc-right-modes .m-btn {
    padding: 3px 8px;
    font-size: 0.74rem;
  }
}


/* Escritorio (> 768px): centrar fila de acciones con y sin foco */
@media (min-width: 769px) {
  .bn-root .viewbar-right,
  .bn-root.focus-on .viewbar-right {
    justify-content: center;
  }
}


/* Escritorio (> 768px): enfoque porcentual/flex para evitar saltos de Verificada y centrar filas */
@media (min-width: 769px) {
  .bn-root .top-viewbar,
  .bn-root .doc-meta-strip,
  .bn-root .viewbar-right,
  .bn-root .doc-right-modes {
    width: 100%;
    min-width: 0;
  }
  .bn-root:not(.focus-on) .doc-meta-strip {
    justify-content: center;
    flex-wrap: nowrap;
    gap: 1%;
    padding: 0.45rem 1.5%;
  }
  .bn-root:not(.focus-on) .doc-meta-strip .meta-select,
  .bn-root:not(.focus-on) .doc-meta-strip .meta-date {
    flex: 1 1 auto;
    min-width: 0;
    max-width: none;
    width: auto;
  }
  .bn-root:not(.focus-on) .doc-meta-strip .check-inline {
    flex: 0 0 auto;
    white-space: nowrap;
  }
  .bn-root:not(.focus-on) .doc-right-modes {
    flex: 0 1 auto;
    width: auto;
    justify-content: center;
    gap: 0.35rem;
  }
  .bn-root .viewbar-right,
  .bn-root.focus-on .viewbar-right {
    justify-content: center;
    flex-wrap: wrap;
  }
}


/* Escritorio (> 768px): centrar línea superior de vistas/estadísticas con y sin foco */
@media (min-width: 769px) {
  .bn-root .top-viewbar,
  .bn-root.focus-on .top-viewbar {
    display: flex;
    justify-content: center;
    align-items: center;
    width: 100%;
    min-width: 0;
  }
  .bn-root .top-viewbar .viewbar-left,
  .bn-root.focus-on .top-viewbar .viewbar-left {
    display: flex;
    justify-content: center;
    align-items: center;
    flex-wrap: wrap;
    width: 100%;
    max-width: 100%;
    margin-left: 0;
    margin-right: 0;
    gap: 0.45rem;
  }
}


/* Escritorio (> 768px): evitar que se recorten botones/selects antes de Dividido */
@media (min-width: 769px) {
  .bn-root .doc-meta-strip {
    justify-content: center;
    flex-wrap: wrap;
    width: 100%;
    gap: 0.45rem 0.6rem;
    padding: 0.45rem 1.5%;
  }
  .bn-root .doc-meta-strip .doc-right-modes {
    flex: 0 0 auto;
    width: auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
  }
  .bn-root .doc-meta-strip .doc-right-modes .m-btn {
    flex: 0 0 auto;
    white-space: nowrap;
  }
  .bn-root .doc-meta-strip .meta-select {
    flex: 1 1 8rem;
    min-width: 7.5rem;
    max-width: 100%;
    width: auto;
  }
  .bn-root .doc-meta-strip .meta-date {
    flex: 0 1 auto;
    min-width: fit-content;
    max-width: 100%;
    width: auto;
  }
  .bn-root .doc-meta-strip .check-inline {
    flex: 0 0 auto;
    white-space: nowrap;
  }
}


/* === GUARDADO ARRIBA A LA DERECHA EN ESCRITORIO Y MÓVIL === */
.workspace-main > header,
.editor-shell > header,
header:has(> .viewbar-left) {
  display: flex !important;
  flex-direction: row !important;
  align-items: flex-start !important;
  justify-content: space-between !important;
  flex-wrap: nowrap !important;
  gap: 8px !important;
}
header > .viewbar-left {
  display: flex !important;
  align-items: center !important;
  flex-wrap: wrap !important;
  gap: 6px !important;
  flex: 1 1 auto !important;
  min-width: 0 !important;
}
header > .save-label {
  margin-left: auto !important;
  align-self: flex-start !important;
  flex: 0 0 auto !important;
  white-space: nowrap !important;
  order: 99 !important;
}



@media (max-width: 768px) {
  header:has(> .viewbar-right-meta) .viewbar-left {
    gap: 4px !important;
  }
  header:has(> .viewbar-right-meta) .viewbar-left .m-back,
  header:has(> .viewbar-right-meta) .viewbar-left .v-btn {
    padding: 4px 6px !important;
    font-size: 0.72rem !important;
    line-height: 1.15 !important;
  }
}

/* === EN MÓVIL: RECUENTO DE PALABRAS/MINUTOS DEBAJO DE GUARDADO === */
@media (max-width: 768px) {
  header:has(> .viewbar-right-meta) .viewbar-left .stats-pill,
  header:has(> .viewbar-right-meta) .viewbar-left .mobile-stats-below {
    display: none !important;
  }
  header > .viewbar-right-meta {
    display: flex !important;
    flex-direction: column !important;
    align-items: flex-end !important;
    gap: 4px !important;
    margin-left: auto !important;
  }
}
@media (min-width: 769px) {
  header > .viewbar-right-meta {
    flex-direction: row !important;
    align-items: center !important;
    gap: 6px !important;
  }
  header > .viewbar-right-meta .stats-pill {
    order: -1 !important;
  }
}


/* === CENTRAR TEXTO SELECCIONADO EN DESPLEGABLES DE METADATOS === */
.meta-select {
  text-align: center !important;
  text-align-last: center !important;
  padding-left: 18px !important;
  padding-right: 18px !important;
}
.meta-select option {
  text-align: left;
}


/* === MÓVIL: JUNTAR FILA FINAL DE ACCIONES CON LAS LÍNEAS SUPERIORES === */
@media (max-width: 768px) {
  .doc-meta-strip {
    border-bottom: none !important;
    padding-bottom: 4px !important;
    margin-bottom: 0 !important;
    gap: 6px !important;
  }
  .doc-meta-strip + *,
  .doc-action-bar,
  .doc-actions-row,
  .editor-actions-bar {
    margin-top: 0 !important;
    padding-top: 2px !important;
    border-top: none !important;
  }
}


/* === ICONO DE PAPELERA EN ROJO === */
.m-btn.danger-action,
.m-btn.danger-action svg,
.m-btn.danger-action span,
.m-btn.danger-action i,
button.danger-action,
button.danger-action svg,
button[title*="Eliminar" i] svg,
button[aria-label*="Eliminar" i] svg,
button[title*="Borrar" i] svg,
button[aria-label*="Borrar" i] svg {
  color: #ef4444 !important;
  stroke: #ef4444 !important;
}
.m-btn.danger-action:hover,
.m-btn.danger-action:hover svg,
button.danger-action:hover,
button.danger-action:hover svg {
  color: #f87171 !important;
  stroke: #f87171 !important;
}


/* === PASTILLA COMPLETA DE PAPELERA CON EL MISMO ROJO DE VISTA === */
.m-btn.danger-action,
button.danger-action,
button[title*="Eliminar" i],
button[aria-label*="Eliminar" i],
button[title*="Borrar" i],
button[aria-label*="Borrar" i] {
  background-color: var(--accent) !important;
  border-color: var(--accent) !important;
  color: #ffffff !important;
  opacity: 1 !important;
}
.m-btn.danger-action svg,
.m-btn.danger-action span,
.m-btn.danger-action i,
button.danger-action svg,
button.danger-action span,
button.danger-action i,
button[title*="Eliminar" i] svg,
button[aria-label*="Eliminar" i] svg,
button[title*="Borrar" i] svg,
button[aria-label*="Borrar" i] svg {
  color: #ffffff !important;
  stroke: #ffffff !important;
}
.m-btn.danger-action:hover,
button.danger-action:hover,
button[title*="Eliminar" i]:hover,
button[aria-label*="Eliminar" i]:hover,
button[title*="Borrar" i]:hover,
button[aria-label*="Borrar" i]:hover {
  background-color: var(--accent) !important;
  border-color: var(--accent) !important;
  color: #ffffff !important;
  filter: brightness(1.08);
}


/* === SUBPÁGINAS MÁS COMPRENSIBLES Y LEGIBLES === */
.page-item.is-subpage,
.page-item:has(.sub-branch) {
  margin-left: 14px !important;
  padding-left: 10px !important;
  border-left: 2px solid color-mix(in srgb, var(--accent) 55%, var(--border)) !important;
  background: color-mix(in srgb, var(--bg-2) 65%, transparent) !important;
  border-radius: 0 7px 7px 0 !important;
}
.page-item:has(.sub-branch) .page-item-title {
  white-space: normal !important;
  overflow: visible !important;
  text-overflow: clip !important;
  display: -webkit-box !important;
  -webkit-line-clamp: 2 !important;
  -webkit-box-orient: vertical !important;
  overflow: hidden !important;
  line-height: 1.28 !important;
  font-size: 0.84rem !important;
}
.page-item:has(.sub-branch) .sub-branch {
  color: var(--accent) !important;
  font-weight: 800 !important;
  margin-right: 4px !important;
  flex-shrink: 0 !important;
}
.page-item:has(.sub-branch) .page-item-meta {
  padding-left: 12px !important;
  gap: 6px !important;
  align-items: center !important;
}


.subpage-toggle:hover {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--accent-soft);
}


.subpage-dropdown:hover,
.subpage-dropdown:focus {
  border-color: var(--accent);
  color: var(--accent);
  outline: none;
}


.subpage-dropdown:hover,
.subpage-dropdown:focus {
  border-color: var(--accent);
  color: var(--accent);
  outline: none;
}


/* === TRIÁNGULO MÍNIMO PARA OCULTAR / MOSTRAR SUBPÁGINAS === */
.subpage-tri-btn {
  width: 18px;
  height: 20px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 0.72rem;
  line-height: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  border-radius: 4px;
}
.subpage-tri-btn:hover {
  color: var(--text);
  background: var(--bg-1);
}


/* === BLOQUE DE SUBPÁGINAS ESTILO NOTION === */
.notion-subpages-box {
  margin: 10px 16px 8px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: color-mix(in srgb, var(--bg-2) 82%, transparent);
}
.notion-subpages-header {
  font-size: 0.72rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--muted);
  margin-bottom: 8px;
}
.notion-subpages-grid {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.notion-subpage-link {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  border-radius: 7px;
  border: 1px solid transparent;
  background: var(--bg-1);
  color: var(--text);
  font-size: 0.84rem;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease, color 0.15s ease;
}
.notion-subpage-link:hover {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}
.notion-subpage-doc {
  flex-shrink: 0;
  font-size: 0.9rem;
}
.notion-subpage-name {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  font-weight: 600;
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 35%, transparent);
  text-underline-offset: 2px;
}
.notion-subpage-badge {
  flex-shrink: 0;
  font-size: 0.7rem;
  color: var(--muted);
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--bg-2);
}


/* === ENLACE PARA VOLVER AL PADRE EN SUBPÁGINAS === */
.go-parent-link-wrap {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  padding: 8px 16px 2px;
}
.go-parent-link-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--accent);
  font-size: 0.82rem;
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}
.go-parent-link-btn:hover {
  background: var(--accent-soft);
}




/* === CUADRO DE SUBPÁGINAS DEBAJO DEL TEXTO DE ENCABEZADO === */
.notion-subpages-box {
  margin: 14px 16px 4px !important; flex-shrink: 0;
}


/* === SUPERÍNDICE DE SUBPÁGINAS AL FINAL DEL TÍTULO DEL PADRE === */
.page-item-title {
  display: flex !important;
  align-items: center !important;
  min-width: 0 !important;
  overflow: visible !important;
}
.page-title-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.subpage-count-sup {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  margin-left: 0;
  margin-right: 6px;
  margin-top: 0;
  padding: 0 5px;
  height: 15px;
  min-width: 15px;
  border-radius: 999px;
  font-size: 10px;
  font-weight: 700;
  line-height: 1;
  background: rgba(244, 63, 94, 0.22);
  color: #fda4af;
  border: 1px solid rgba(244, 63, 94, 0.45);
}

/* === MODO VISTA POR DEFECTO SIEMPRE RENDERIZADO === */
.doc-split.mode-preview .edit-pane {
  display: none !important;
}
.doc-split.mode-preview .preview-pane {
  display: block !important;
  width: 100% !important;
  max-width: 100% !important;
  flex: 1 1 100% !important;
}


/* === ESCALONADO Y COLOR POR NIVEL JERÁRQUICO (HIJO VS NIETO) === */
.bn-root .page-item.depth-1 {
  padding-left: 22px !important;
  border-left: 3px solid #f97316 !important;
}
.bn-root .page-item.depth-1 .sub-branch {
  color: #f97316 !important;
}
.bn-root .page-item.depth-1 .subpage-count-sup {
  background: rgba(249, 115, 22, 0.18) !important;
  color: #fdba74 !important;
  border: 1px solid rgba(249, 115, 22, 0.5) !important;
}

.bn-root .page-item.depth-2 {
  padding-left: 38px !important;
  border-left: 3px solid #38bdf8 !important;
  background: color-mix(in srgb, #38bdf8 5%, transparent);
}
.bn-root .page-item.depth-2 .sub-branch {
  color: #38bdf8 !important;
}
.bn-root .page-item.depth-2 .subpage-count-sup {
  background: rgba(56, 189, 248, 0.18) !important;
  color: #7dd3fc !important;
  border: 1px solid rgba(56, 189, 248, 0.5) !important;
}

.bn-root .page-item.depth-3 {
  padding-left: 54px !important;
  border-left: 3px solid #f59e0b !important;
  background: color-mix(in srgb, #f59e0b 5%, transparent);
}
.bn-root .page-item.depth-3 .sub-branch {
  color: #f59e0b !important;
}
.bn-root .page-item.depth-3 .subpage-count-sup {
  background: rgba(245, 158, 11, 0.18) !important;
  color: #fcd34d !important;
  border: 1px solid rgba(245, 158, 11, 0.5) !important;
}
.bn-root .drag-handle.is-locked {
  cursor: not-allowed !important;
  opacity: 0.9;
  font-size: 0.85rem;
}

/* === FONDO ACTIVO (.selected) SEGÚN COLOR DE NIVEL JERÁRQUICO === */
.bn-root .page-item.depth-1.selected {
  background: rgba(249, 115, 22, 0.16) !important;
  border-color: rgba(249, 115, 22, 0.45) !important;
  border-left: 3px solid #f97316 !important;
}
.bn-root .page-item.depth-2.selected {
  background: rgba(56, 189, 248, 0.18) !important;
  border-color: rgba(56, 189, 248, 0.45) !important;
  border-left: 3px solid #38bdf8 !important;
}
.bn-root .page-item.depth-3.selected {
  background: rgba(245, 158, 11, 0.18) !important;
  border-color: rgba(245, 158, 11, 0.45) !important;
  border-left: 3px solid #f59e0b !important;
}
</style>
