/** 首页展示可切换的原生播放器预览、下载和插件入口，以及桌面端界面。 */
import { Layout } from '../components/Layout'
import { Icon } from '../components/Icon'
import { LangLink, useT } from '../i18n'
import { Showcase } from '../components/Showcase'

export function Home() {
  const t = useT()
  return (
    <Layout>
      <section class="hero" aria-labelledby="hero-title">
        <div class="wrap hero-inner">
          <div class="hero-copy">
            <div class="eyebrow"><span class="rule" /> SHANHAI MUSIC</div>
            <h1 id="hero-title">{t('Shan', '听见')}<span>{t('hai', '山海')}</span></h1>
            <p class="lede">{t(
              'Search across plugins. Bring music, videos and playlists together in one library.',
              '用插件连接不同平台的音乐和视频，把喜欢的作品收进自己的资料库。',
            )}</p>
            <div class="actions">
              <LangLink to="/download" class="btn btn-primary">
                <Icon name="download" size={19} stroke={2.2} />{t('Get Shanhai', '下载山海')}
              </LangLink>
              <LangLink to="/plugins" class="btn btn-ghost">
                {t('Explore plugins', '探索插件')}<Icon name="arrow" size={18} />
              </LangLink>
            </div>
            <p class="availability">iOS <i /> iPadOS <i /> Android <i /> macOS</p>
          </div>
          <Showcase />
        </div>
      </section>
      <section class="desktop-preview wrap" aria-labelledby="desktop-title">
        <a class="desktop-screen" href="/screenshots/desktop.webp" target="_blank" rel="noopener">
          <img src="/screenshots/desktop.webp" width="1180" height="900" alt={t('Shanhai for Mac, Discover screen', '山海 macOS 发现页')} loading="lazy" />
        </a>
        <div>
          <p class="eyebrow"><Icon name="monitor" /> macOS</p>
          <h2 id="desktop-title">{t('A bigger stage on Mac', '在 Mac 上听山海')}</h2>
          <p class="lede">{t(
            'Browse playlists, play videos and organize your library on the big screen. Add sources with the plugins you choose.',
            '大屏浏览歌单、播放视频，整理你的资料库。用熟悉的插件，接入常听常看的内容。',
          )}</p>
          <LangLink class="text-link" to="/download">{t('Get Shanhai for Mac', '下载 macOS 版')} <Icon name="arrow" size={18} /></LangLink>
        </div>
      </section>
    </Layout>
  )
}
