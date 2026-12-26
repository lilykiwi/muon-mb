// grab-and-drag scrolling: the content follows the mouse, then coasts.
// a drag never counts as a click
const stillPlease = () =>
  window.matchMedia('(prefers-reduced-motion: reduce)').matches

function dragScroll(el) {
  let drag = null
  let dragged = false
  let glide = 0
  const stop = () => cancelAnimationFrame(glide)

  el.addEventListener('wheel', stop, { passive: true })
  el.addEventListener('pointerdown', (ev) => {
    stop()
    dragged = false
    const x = ev.clientX - el.getBoundingClientRect().left
    // leave touch, the scrollbar and text boxes alone
    if (
      ev.button !== 0 ||
      ev.pointerType === 'touch' ||
      x > el.clientWidth ||
      ev.target.closest('input, select')
    )
      return
    drag = {
      y: ev.clientY,
      lastY: ev.clientY,
      time: ev.timeStamp,
      top: el.scrollTop,
      speed: 0,
    }
  })
  el.addEventListener('pointermove', (ev) => {
    if (!drag) return
    if (!(ev.buttons & 1)) return end(ev)
    const dy = ev.clientY - drag.y
    if (!dragged && Math.abs(dy) < 5) return // still a click
    if (!dragged) {
      dragged = true
      el.setPointerCapture(ev.pointerId)
      el.style.cursor = 'grabbing'
    }
    el.scrollTop = drag.top - dy
    drag.speed =
      (drag.lastY - ev.clientY) / Math.max(1, ev.timeStamp - drag.time)
    drag.lastY = ev.clientY
    drag.time = ev.timeStamp
  })
  el.addEventListener('pointerup', end)
  el.addEventListener('pointercancel', end)
  // swallow the click that ends a drag
  el.addEventListener(
    'click',
    (ev) => {
      if (!dragged) return
      dragged = false
      ev.preventDefault()
      ev.stopPropagation()
    },
    true
  )

  function end(ev) {
    const d = drag
    if (!d) return
    drag = null
    el.style.cursor = ''
    if (dragged)
      setTimeout(() => {
        dragged = false
      }) // after the click has had its turn
    if (!dragged || ev.timeStamp - d.time > 80 || stillPlease()) return
    let { speed } = d
    let pos = el.scrollTop
    let last = performance.now()
    const step = (now) => {
      const dt = Math.max(0, Math.min(32, now - last))
      last = now
      pos += speed * dt
      el.scrollTop = pos
      speed *= Math.pow(0.995, dt)
      if (Math.abs(speed) > 0.02 && Math.abs(el.scrollTop - pos) < 2)
        glide = requestAnimationFrame(step)
    }
    glide = requestAnimationFrame(step)
  }

  return stop
}
