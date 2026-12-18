import { nextTick } from 'vue'

const EASE = 'cubic-bezier(.2,.8,.2,1)'
const DROP_EASE = 'cubic-bezier(.3,.7,.2,1)'

export interface RectLike {
  left: number
  top: number
  width: number
  height: number
}

export interface BoardSnapshot {
  cards: Map<number, DOMRect>
}

export type BoardMotionMode = 'status' | 'drag' | 'add' | 'delete' | 'project' | 'import'

export interface BoardMotionOptions {
  mode?: BoardMotionMode
  movedId?: number
  fromStatus?: string
  toStatus?: string
  animateStatus?: boolean
  releaseRect?: RectLike
  exitGhost?: HTMLElement | null
}

export function motionOK(): boolean {
  return typeof window !== 'undefined' && !window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

function boardCards(): HTMLElement[] {
  return Array.from(document.querySelectorAll<HTMLElement>('#content .card[data-task-id]'))
}

export function captureBoardMotion(): BoardSnapshot | null {
  if (!motionOK()) return null
  const cards = new Map<number, DOMRect>()
  for (const el of boardCards()) {
    const id = Number(el.dataset.taskId)
    if (Number.isFinite(id)) cards.set(id, el.getBoundingClientRect())
  }
  return { cards }
}

export function captureExitGhost(id: number): HTMLElement | null {
  if (!motionOK()) return null
  const el = document.querySelector<HTMLElement>(`#content .card[data-task-id="${id}"]`)
  if (!el) return null
  const rect = el.getBoundingClientRect()
  const ghost = el.cloneNode(true) as HTMLElement
  ghost.removeAttribute('data-task-id')
  ghost.classList.remove('ghost')
  ghost.removeAttribute('draggable')
  ghost.querySelectorAll('[draggable]').forEach((x) => x.removeAttribute('draggable'))
  Object.assign(ghost.style, {
    position: 'fixed',
    left: `${rect.left}px`,
    top: `${rect.top}px`,
    width: `${rect.width}px`,
    margin: '0',
    zIndex: '90',
    pointerEvents: 'none',
    boxSizing: 'border-box',
  })
  return ghost
}

/** Play entrance animation for a newly rendered board (e.g. first boot). */
export async function animateCardsIn(): Promise<void> {
  if (!motionOK()) return
  await nextTick()
  requestAnimationFrame(() => {
    if (!motionOK()) return
    const cols = Array.from(document.querySelectorAll('#content .col'))
    for (const el of boardCards()) {
      const col = el.closest('.col')
      const siblings = col ? Array.from(col.querySelectorAll('.card[data-task-id]')) : []
      const idx = siblings.indexOf(el)
      const ci = Math.max(0, col ? cols.indexOf(col) : 0)
      el.animate(
        [{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }],
        { duration: 320, delay: Math.min(idx * 35, 280) + ci * 45, easing: EASE, fill: 'backwards' },
      )
    }
  })
}

function flyGhost(el: HTMLElement, target: DOMRect, dx: number, dy: number): void {
  const ghost = el.cloneNode(true) as HTMLElement
  ghost.classList.add('ghost', 'fly')
  ghost.removeAttribute('data-task-id')
  ghost.removeAttribute('draggable')
  ghost.querySelectorAll('[draggable]').forEach((x) => x.removeAttribute('draggable'))
  Object.assign(ghost.style, {
    position: 'fixed',
    left: `${target.left}px`,
    top: `${target.top}px`,
    width: `${target.width}px`,
    margin: '0',
    zIndex: '90',
    pointerEvents: 'none',
    boxSizing: 'border-box',
  })
  document.body.appendChild(ghost)
  el.style.visibility = 'hidden'
  const tilt = dx < 0 ? 2.5 : -2.5
  const animation = ghost.animate(
    [
      { transform: `translate(${dx}px,${dy}px)`, boxShadow: '0 1px 0 rgba(29,39,51,.05)' },
      { transform: `translate(${dx * 0.5}px,${dy * 0.5 - 22}px) rotate(${tilt}deg) scale(1.04)`, boxShadow: '0 20px 36px rgba(29,39,51,.22)', offset: 0.45 },
      { transform: 'none', boxShadow: '0 1px 0 rgba(29,39,51,.05)' },
    ],
    { duration: 540, easing: DROP_EASE },
  )
  const end = () => {
    ghost.remove()
    el.style.visibility = ''
  }
  animation.onfinish = end
  animation.oncancel = end
}

function animateExitGhost(ghost: HTMLElement): void {
  document.body.appendChild(ghost)
  const animation = ghost.animate(
    [{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'translateY(8px) scale(.92)' }],
    { duration: 240, easing: 'ease-in', fill: 'forwards' },
  )
  const end = () => ghost.remove()
  animation.onfinish = end
  animation.oncancel = end
}

function markMoved(el: HTMLElement, toStatus?: string): void {
  el.classList.remove('moved', 'just-todo', 'just-doing', 'just-done')
  // Restart the CSS keyframes even when the same task changes repeatedly.
  void el.offsetWidth
  el.classList.add('moved')
  if (toStatus === 'todo' || toStatus === 'doing' || toStatus === 'done') el.classList.add(`just-${toStatus}`)
  window.setTimeout(() => el.classList.remove('moved', 'just-todo', 'just-doing', 'just-done'), 1500)
}

/**
 * Called after Vue updated the board. Existing cards slide from their previous
 * rectangles to the new layout; a changed card flies or slides into its slot,
 * brand new cards fade up, and an optional removed card shrinks away.
 */
export async function playBoardTransition(before: BoardSnapshot | null, opts: BoardMotionOptions = {}): Promise<void> {
  await nextTick()
  if (!before || !motionOK()) return
  await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()))
  const cols = Array.from(document.querySelectorAll('#content .col'))
  const current = boardCards()
  for (const el of current) {
    const id = Number(el.dataset.taskId)
    const target = el.getBoundingClientRect()
    const old = before.cards.get(id)
    if (old) {
      const source = id === opts.movedId && opts.releaseRect ? (opts.releaseRect as DOMRect) : old
      const dx = source.left - target.left
      const dy = source.top - target.top
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue
      if (id === opts.movedId && opts.animateStatus) markMoved(el, opts.toStatus)
      if (Math.abs(dx) > 60) {
        flyGhost(el, target, dx, dy)
      } else {
        el.animate([{ transform: `translate(${dx}px,${dy}px)` }, { transform: 'none' }], {
          duration: opts.mode === 'drag' ? 300 : 300,
          easing: EASE,
        })
      }
    } else {
      const idx = el.parentElement ? Array.from(el.parentElement.children).indexOf(el) : 0
      const ci = Math.max(0, el.closest('.col') ? cols.indexOf(el.closest('.col') as Element) : 0)
      el.animate(
        [{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }],
        { duration: 320, delay: Math.min(idx * 35, 280) + ci * 45, easing: EASE, fill: 'backwards' },
      )
    }
  }
  if (opts.exitGhost) animateExitGhost(opts.exitGhost)
}

export function pulseSubtask(taskId: number, subId: number): void {
  if (!motionOK()) return
  const card = document.querySelector<HTMLElement>(`#content .card[data-task-id="${taskId}"]`)
  if (card) {
    const csub = card.querySelector<HTMLElement>(`.csub[data-sub-id="${subId}"]`)
    if (csub) {
      csub.classList.add('just')
      window.setTimeout(() => csub.classList.remove('just'), 650)
    }
    const ticks = Array.from(card.querySelectorAll<HTMLElement>('.ticks i'))
    // The tick matching this subtask receives the bounce; the store updates the
    // final .on state asynchronously, so animate every tick whose state flips.
    const index = Array.from(card.querySelectorAll('.csub')).findIndex((x) => x.getAttribute('data-sub-id') === String(subId))
    const target = index >= 0 ? ticks[index] : undefined
    if (target) {
      target.classList.add('just')
      window.setTimeout(() => target.classList.remove('just'), 650)
    } else if (ticks.length) {
      // Collapsed lists render no .csub rows; pulse by ordinal using the
      // duration of the CSS animation on all ticks. Only one changes colour.
      ticks.forEach((tick) => {
        tick.animate([{ transform: 'scale(.35)' }, { transform: 'scale(1.25)' }, { transform: 'none' }], { duration: 400, easing: 'ease-out' })
      })
    }
  }
}

export async function animateDrawerOut(): Promise<void> {
  const drawer = document.querySelector<HTMLElement>('#drawer-root .drawer')
  if (!drawer || !motionOK()) return
  drawer.classList.add('leaving')
  await new Promise<void>((resolve) => window.setTimeout(resolve, 160))
}

export async function animateModalOut(rootSelector: string, modalSelector: string): Promise<void> {
  if (!motionOK()) return
  const modal = document.querySelector<HTMLElement>(modalSelector)
  if (!modal) return
  modal.classList.add('leaving')
  const root = document.querySelector<HTMLElement>(rootSelector)
  root?.classList.add('leaving')
  root?.querySelector<HTMLElement>('.modal-mask')?.classList.add('leaving')
  await new Promise<void>((resolve) => window.setTimeout(resolve, 150))
}

export function highlightNewCards(ids: number[], duration = 2600): void {
  if (!motionOK()) return
  for (const id of ids) document.querySelector<HTMLElement>(`#content .card[data-task-id="${id}"]`)?.classList.add('flash')
  window.setTimeout(() => document.querySelectorAll('#content .card.flash').forEach((el) => el.classList.remove('flash')), duration)
}
