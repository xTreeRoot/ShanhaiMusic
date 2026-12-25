/** 切换两端原生截图；点击放大，横滑或用方向键浏览同一平台的页面。 */
import { createSignal, For } from 'solid-js'
import { Icon } from './Icon'
import { useT } from '../i18n'

const views = [
  { suffix: '', en: 'Player', zh: '播放' },
  { suffix: '-discover', en: 'Discover', zh: '发现' },
  { suffix: '-detail', en: 'Tracks', zh: '曲目' },
] as const
const devices = [
  { id: 'ios', name: 'iPhone', height: 1115 },
  { id: 'android', name: 'Android', height: 1140 },
] as const

export function Showcase() {
  const t = useT()
  const [device, setDevice] = createSignal(0)
  const [page, setPage] = createSignal(0)
  let zoom!: HTMLDialogElement
  let start: Touch | undefined
  let swiped = false
  function changePage(step: number) {
    setPage(index => (index + step + views.length) % views.length)
  }
  function startSwipe(event: TouchEvent) {
    start = event.touches.length === 1 ? event.touches[0] : undefined
    swiped = false
  }
  function endSwipe(event: TouchEvent) {
    if (!start || event.touches.length) return
    const dx = event.changedTouches[0].clientX - start.clientX
    const dy = event.changedTouches[0].clientY - start.clientY
    if (Math.abs(dx) > 42 && Math.abs(dx) > Math.abs(dy) * 1.4) {
      swiped = true
      changePage(dx > 0 ? -1 : 1)
    }
    start = undefined
  }
  function navigate(event: KeyboardEvent) {
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault()
      changePage(event.key === 'ArrowRight' ? 1 : -1)
    }
  }
  function label() {
    const view = views[page()]
    return devices[device()].name + ' · ' + t(view.en, view.zh)
  }
  return (
    <div class="showcase">
      <div class="stage">
        <div class="vinyl" aria-hidden="true" style={{ '--turn': `${page() * 65 + device() * 24}deg` }} />
        <button class="handset" type="button" classList={{ android: device() === 1 }}
          aria-label={t('Enlarge ', '放大预览 ') + label()} aria-haspopup="dialog"
          onTouchStart={startSwipe} onTouchEnd={endSwipe} onKeyDown={navigate}
          onPointerDown={() => { swiped = false }}
          onClick={event => {
            if (!swiped || !event.detail) zoom.showModal()
            swiped = false
          }}>
          <span class="glass">
            <span class="camera" />
            <For each={devices}>{(platform, d) =>
              <For each={views}>{(view, p) => (
                <img hidden={device() !== d() || page() !== p()} src={`/screenshots/${platform.id}${view.suffix}.webp`}
                  alt={platform.name + ' · ' + t(view.en, view.zh)}
                  width="540" height={platform.height} loading={p() === 0 && d() === 0 ? 'eager' : 'lazy'} />
              )}</For>
            }</For>
            <span class="chin" />
          </span>
        </button>
      </div>
      <div class="showcase-controls">
        <div class="platform-picker" role="group" aria-label={t('Device', '设备')}>
          <For each={devices}>{(item, index) =>
            <button aria-pressed={device() === index()} onClick={() => setDevice(index())}>{item.name}</button>
          }</For>
        </div>
        <div class="preview-picker" role="group" aria-label={t('App screenshots', '移动端截图')}>
          <For each={views}>{(view, index) =>
            <button aria-pressed={page() === index()} onClick={() => setPage(index())}>{t(view.en, view.zh)}</button>
          }</For>
        </div>
      </div>
      <dialog ref={zoom} aria-label={t('Screenshot preview', '截图预览')} onKeyDown={navigate}
        onClick={e => { if (e.target === zoom) zoom.close() }}>
        <div class="lightbox">
          <div class="zoom-nav">
            <button aria-label={t('Previous', '上一张')} onClick={() => changePage(-1)}><Icon name="arrow" class="back" /></button>
            <span aria-live="polite">{label()}</span>
            <button aria-label={t('Next', '下一张')} onClick={() => changePage(1)}><Icon name="arrow" /></button>
            <button aria-label={t('Close', '关闭')} onClick={() => zoom.close()}>
              <svg width="19" height="19" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m4 4 12 12M16 4 4 16" /></svg>
            </button>
          </div>
          <img src={`/screenshots/${devices[device()].id}${views[page()].suffix}.webp`} alt={label()}
            onTouchStart={startSwipe} onTouchEnd={endSwipe} width="540" height={devices[device()].height} />
          <small>{t('Simulator screenshot with sample media', '模拟器截图，使用演示内容')}</small>
        </div>
      </dialog>
    </div>
  )
}
