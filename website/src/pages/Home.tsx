/** 展示山海的移动端体验与桌面补充入口。 */
import { createSignal, For } from 'solid-js'
import { Layout } from '../components/Layout'
import { Icon } from '../components/Icon'
import { LangLink, useT } from '../i18n'

export function Home() {
  const t = useT()
  const [screen, setScreen] = createSignal('player')
  const views = [
    { id: 'discover', en: 'Discover', zh: '发现' },
    { id: 'detail', en: 'Tracks', zh: '曲目' },
    { id: 'player', en: 'Player', zh: '播放' },
  ] as const
  return (
    <Layout>
      <section class="hero wrap">
        <div class="hero-copy">
          <p class="eyebrow">{t('NATIVE APPS · iOS / ANDROID', '移动原生 · iOS / Android')}</p>
          <h1><span>{t('Shanhai', '山海')}</span><small>{t('Every platform, one place.', '万端归一')}</small></h1>
          <p class="lede">{t(
            'Search across plugins, switch between music and video, and keep what you find in your own library.',
            '跨插件搜索歌单和视频，随时切换播放模式，把喜欢的内容收进自己的资料库。',
          )}</p>
          <div class="actions">
            <LangLink to="/download" class="btn btn-primary">
              <Icon name="download" size={18} />{t('Get Shanhai', '下载山海')}
            </LangLink>
            <LangLink to="/plugins" class="btn btn-ghost">
              {t('Plugin library', '浏览插件库')}<Icon name="arrow" size={17} />
            </LangLink>
          </div>
        </div>
        <div class="mobile-preview">
          <div class="preview-picker" role="group" aria-label={t('App screenshots', '移动端截图')}>
            <For each={views}>{view => (
              <button type="button" aria-pressed={view.id === screen()} onClick={() => setScreen(view.id)}>
                {t(view.en, view.zh)}
              </button>
            )}</For>
          </div>
          <For each={views}>{view => (
            <div class="preview-pair" hidden={screen() !== view.id}>
              <For each={['ios', 'android']}>{platform => {
                const name = platform === 'ios' ? 'iPhone' : 'Android'
                const path = '/screenshots/' + platform + (view.id === 'player' ? '' : '-' + view.id) + '.webp'
                return (
                  <figure class="phone-preview">
                    <a href={path} target="_blank" rel="noopener">
                      <img src={path} width="540" height={platform === 'ios' ? 1115 : 1140}
                        loading={view.id === 'player' ? 'eager' : 'lazy'}
                        alt={t(name + ' · ' + view.en + ' in Shanhai', '山海 ' + name + ' · ' + view.zh + '页')} />
                    </a>
                    <figcaption>{name}</figcaption>
                  </figure>
                )
              }}</For>
            </div>
          )}</For>
          <small>{t('Simulator screenshots with sample media', '模拟器截图，使用演示内容')}</small>
        </div>
      </section>
      <section class="desktop-preview wrap" aria-labelledby="desktop-title">
        <div>
          <p class="eyebrow">macOS</p>
          <h2 id="desktop-title">{t('Also on desktop', '也可以在桌面使用')}</h2>
          <p class="lede">{t('A native macOS companion for your music, videos and plugins.', '桌面端同样支持外部插件、播放和资料库。')}</p>
          <LangLink class="text-link" to="/download">{t('View desktop downloads', '查看桌面下载')} <Icon name="arrow" size={16} /></LangLink>
        </div>
        <img src="/screenshots/desktop.webp" width="1180" height="900" alt={t('Shanhai desktop discovery view', '山海桌面客户端的发现页')} loading="lazy" />
      </section>
    </Layout>
  )
}
