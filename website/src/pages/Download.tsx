/** 展示同一条正式发布中的三端客户端和自托管服务端下载。 */
import { For } from 'solid-js'
import { Layout } from '../components/Layout'
import { Icon } from '../components/Icon'
import { useT } from '../i18n'
import { release, type Platform } from '../releases'
import { repo } from '../site'

const platforms = [
  {
    id: 'ios', name: 'iPhone / iPad', minimum: 'iOS / iPadOS 17+', format: 'IPA',
    icon: 'M8 2h8a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2ZM10 5h4m-3 14h2',
    description: ['Sign the IPA with your own certificate before installing.', 'IPA 未签名，请自行签名后安装。'],
  },
  {
    id: 'android', name: 'Android', minimum: 'Android 8+', format: 'APK',
    icon: 'M4 14a8 8 0 1 1 16 0ZM7.5 7.5l-2-3m11 3 2-3M9 10.5v.5m6-.5v.5M6 18h12m-9 0v2m6-2v2',
    description: ['Use an APK with the same signature to update in place.', '升级时使用签名一致的 APK 覆盖安装。'],
  },
  {
    id: 'desktop', name: 'macOS', minimum: 'Apple Silicon', format: 'ZIP',
    icon: 'M4 4h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Zm4 17h8m-4-3v3',
    description: ['Unzip the archive and open the macOS app.', '解压 ZIP，打开「山海.app」。'],
  },
  {
    id: 'server', name: 'Server', minimum: 'Linux x86-64', format: 'TAR.GZ',
    icon: 'M3 3h18v7H3zM3 14h18v7H3zM6.5 6.5h.3m-.3 11h.3',
    description: ['Run your own Shanhai node for device sync and backups.', '自托管山海节点，用于设备同步和备份。'],
  },
] as const satisfies readonly {
  /** 发布清单中的平台标识。 */
  id: Platform
  /** 平台名称。 */
  name: string
  /** 系统或芯片要求。 */
  minimum: string
  /** 安装包格式。 */
  format: string
  /** 设备图标路径。 */
  icon: string
  /** 英文和中文安装提示。 */
  description: readonly [string, string]
}[]

export function Download() {
  const t = useT()
  return (
    <Layout>
      <section class="wrap page-section downloads">
        <div class="page-intro">
          <h1 class="display">{t('Get Shanhai', '下载山海')}</h1>
          <a class="text-link" href={release.notes}>{release.title} <Icon name="arrow" size={16} /></a>
        </div>
        <div class="installers">
          <For each={platforms}>
            {(platform) => {
              const installer = release.platforms[platform.id]
              return (
                <article class="installer">
                  <div class="platform-title">
                    <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65"
                      stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={platform.icon} /></svg>
                    <div>
                      <h2>{platform.name}</h2>
                      <span>{platform.minimum}</span>
                    </div>
                  </div>
                  <p>{t(platform.description[0], platform.description[1])}</p>
                  <span class="version">{installer.version}</span>
                  <a class="btn btn-primary" href={installer.download} title={installer.filename}
                    aria-label={t('Download ', '下载 ') + platform.name + ' ' + platform.format}>
                    <Icon name="download" size={17} />{t('Download', '下载')} {platform.format}
                  </a>
                </article>
              )
            }}
          </For>
        </div>
        <a class="text-link" href={`${repo}/releases`}>{t('View all releases on GitHub', '在 GitHub 查看全部发布')} <Icon name="arrow" size={16} /></a>
      </section>
    </Layout>
  )
}
