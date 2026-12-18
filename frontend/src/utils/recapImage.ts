export interface RecapImageData {
  range: string
  total: number
  todayCount: number
  daily: { label: string; count: number }[]
  topProject: string
  topProjectCount: number
  topDay: string
  topTasks: { title: string; project: string }[]
  dateCode: string
}

function rounded(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  ctx.beginPath()
  ctx.moveTo(x + r, y)
  ctx.arcTo(x + w, y, x + w, y + h, r)
  ctx.arcTo(x + w, y + h, x, y + h, r)
  ctx.arcTo(x, y + h, x, y, r)
  ctx.arcTo(x, y, x + w, y, r)
  ctx.closePath()
}

function ellipsis(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string {
  if (ctx.measureText(text).width <= maxWidth) return text
  let out = text
  while (out.length > 1 && ctx.measureText(`${out}…`).width > maxWidth) out = out.slice(0, -1)
  return `${out}…`
}

/** Render a self-contained printable weekly report as a PNG data URL. */
export function renderRecapImage(data: RecapImageData): string {
  const W = 960
  const H = 1340
  const canvas = document.createElement('canvas')
  canvas.width = W * 2
  canvas.height = H * 2
  const ctx = canvas.getContext('2d')
  if (!ctx) return ''
  ctx.scale(2, 2)
  const ink = '#1D2733'
  const secondary = '#4A5563'
  const pencil = '#7E8790'
  const green = '#2E7D5B'
  const signal = '#F2C14E'
  const uiFont = '"Microsoft YaHei UI","Microsoft YaHei",sans-serif'
  const numFont = 'Bahnschrift,"Microsoft YaHei UI",sans-serif'

  ctx.fillStyle = '#ECEEE9'
  ctx.fillRect(0, 0, W, H)
  // Faint ledger rules give the report the same paper-desk character as the app.
  ctx.strokeStyle = 'rgba(29,39,51,.035)'
  ctx.lineWidth = 1
  for (let y = 72; y < H; y += 36) {
    ctx.beginPath()
    ctx.moveTo(0, y)
    ctx.lineTo(W, y)
    ctx.stroke()
  }

  const left = 72
  const right = W - 72
  ctx.fillStyle = '#FBFBF9'
  ctx.strokeStyle = '#D4D8D1'
  ctx.lineWidth = 2
  rounded(ctx, left, 64, right - left, H - 128, 28)
  ctx.fill()
  ctx.stroke()

  ctx.fillStyle = secondary
  ctx.font = `600 20px ${uiFont}`
  ctx.fillText('WEEKLY RECAP  ·  任务看板', left + 52, 132)
  ctx.textAlign = 'right'
  ctx.fillStyle = pencil
  ctx.font = `500 20px ${numFont}`
  ctx.fillText(data.range, right - 52, 132)
  ctx.textAlign = 'left'
  ctx.strokeStyle = '#1D2733'
  ctx.lineWidth = 3
  ctx.beginPath()
  ctx.moveTo(left + 52, 162)
  ctx.lineTo(right - 52, 162)
  ctx.stroke()

  ctx.fillStyle = ink
  ctx.font = `bold 64px ${uiFont}`
  ctx.fillText('这一周，你完成了', left + 52, 274)
  ctx.font = `bold 228px ${numFont}`
  ctx.fillStyle = ink
  ctx.fillText(String(data.total), left + 48, 498)
  const numWidth = ctx.measureText(String(data.total)).width
  ctx.font = `600 34px ${uiFont}`
  ctx.fillStyle = secondary
  ctx.fillText('件任务', left + 68 + numWidth, 488)
  ctx.font = `500 26px ${uiFont}`
  ctx.fillStyle = pencil
  ctx.fillText(`其中今天完成 ${data.todayCount} 件`, left + 70, 544)

  // Hand-stamped seal on the right.
  ctx.save()
  ctx.translate(right - 132, 326)
  ctx.rotate(-0.17)
  ctx.strokeStyle = green
  ctx.fillStyle = '#F1F7F3'
  ctx.lineWidth = 6
  ctx.beginPath()
  ctx.arc(0, 0, 98, 0, Math.PI * 2)
  ctx.fill()
  ctx.stroke()
  ctx.lineWidth = 2
  ctx.beginPath()
  ctx.arc(0, 0, 84, 0, Math.PI * 2)
  ctx.stroke()
  ctx.fillStyle = green
  ctx.textAlign = 'center'
  ctx.font = `bold 38px ${uiFont}`
  ctx.fillText('本周完成', 0, 10)
  ctx.font = `600 18px ${numFont}`
  ctx.fillText(data.dateCode, 0, 43)
  ctx.restore()

  // Seven-day bar chart.
  const chartTop = 610
  const chartBottom = 842
  const chartLeft = left + 74
  const chartRight = right - 74
  const max = Math.max(1, ...data.daily.map((d) => d.count))
  const step = (chartRight - chartLeft) / 7
  ctx.fillStyle = '#E9EBE6'
  ctx.fillRect(left + 52, chartBottom + 1, right - left - 104, 1.5)
  ctx.textAlign = 'center'
  for (let i = 0; i < data.daily.length; i++) {
    const item = data.daily[i]
    const height = item.count === 0 ? 4 : Math.max(18, Math.round((item.count / max) * 178))
    const x = chartLeft + step * i + step * 0.25
    const w = step * 0.5
    ctx.fillStyle = item.label === '今' ? signal : item.count > 0 ? '#DDE7E0' : '#ECEEE9'
    rounded(ctx, x, chartBottom - height, w, height, 8)
    ctx.fill()
    ctx.strokeStyle = item.count > 0 ? (item.label === '今' ? '#D9A63A' : '#B8D0C1') : '#D4D8D1'
    ctx.lineWidth = 1.5
    ctx.stroke()
    ctx.fillStyle = item.count > 0 ? ink : pencil
    ctx.font = `600 22px ${numFont}`
    ctx.fillText(String(item.count), x + w / 2, chartBottom - height - 12)
    ctx.fillStyle = item.label === '今' ? ink : secondary
    ctx.font = `500 22px ${uiFont}`
    ctx.fillText(item.label, x + w / 2, chartBottom + 34)
  }
  ctx.textAlign = 'left'

  // Two insights side by side.
  const boxY = 908
  const gap = 22
  const boxW = (right - left - 104 - gap) / 2
  for (let i = 0; i < 2; i++) {
    const x = left + 52 + i * (boxW + gap)
    ctx.fillStyle = '#F4F5F1'
    rounded(ctx, x, boxY, boxW, 104, 14)
    ctx.fill()
    ctx.fillStyle = pencil
    ctx.font = `500 20px ${uiFont}`
    ctx.fillText(i === 0 ? '主攻项目' : '最专注的一天', x + 22, boxY + 32)
    ctx.fillStyle = ink
    ctx.font = `bold 31px ${uiFont}`
    ctx.fillText(ellipsis(ctx, i === 0 ? data.topProject : data.topDay, boxW - 44), x + 22, boxY + 78)
  }

  // Completed task list.
  ctx.fillStyle = ink
  ctx.font = `bold 30px ${uiFont}`
  ctx.fillText('本周完成清单', left + 52, 1082)
  let y = 1128
  if (data.topTasks.length === 0) {
    ctx.fillStyle = pencil
    ctx.font = `400 24px ${uiFont}`
    ctx.fillText('这一周还没有完成任务，下一件就会出现在这里。', left + 52, y + 10)
  } else {
    for (const task of data.topTasks.slice(0, 3)) {
      ctx.strokeStyle = green
      ctx.lineWidth = 2.5
      rounded(ctx, left + 52, y - 18, 22, 22, 5)
      ctx.stroke()
      ctx.beginPath()
      ctx.moveTo(left + 57, y - 7)
      ctx.lineTo(left + 61, y - 2)
      ctx.lineTo(left + 69, y - 12)
      ctx.stroke()
      ctx.fillStyle = secondary
      ctx.font = `500 23px ${uiFont}`
      ctx.fillText(ellipsis(ctx, `${task.title}  ·  ${task.project}`, right - left - 180), left + 90, y)
      y += 34
    }
  }
  ctx.fillStyle = pencil
  ctx.font = `400 18px ${uiFont}`
  ctx.fillText('把每一件小事，推进成看得见的进度。', left + 52, H - 100)
  return canvas.toDataURL('image/png')
}
