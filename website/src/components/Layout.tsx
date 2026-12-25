/** 为官网各页提供山海标记、站内导航、外观和语言切换。 */
import { onCleanup, onMount } from 'solid-js'
import { Link } from '@tanstack/solid-router'
import type { IHeaderProps, ILayoutProps } from './Layout.types'
import { GitHubMark, Icon } from './Icon'
import { theme, ThemeSwitch } from '../theme'
import { repo, site } from '../site'
import { LangLink, LangMenu, pathIn, useLang, useT } from '../i18n'

export function Layout(props: ILayoutProps) {
  return (
    <>
      <Header langPath={props.langPath} />
      <main>{props.children}</main>
      <Footer />
    </>
  )
}

function Appearance() {
  const t = useT()
  let menu!: HTMLDetailsElement
  let trigger!: HTMLElement
  function closeOutside(event: Event) {
    if (event.target instanceof Node && !menu.contains(event.target)) menu.open = false
  }
  onMount(() => {
    document.addEventListener('pointerdown', closeOutside)
    document.addEventListener('focusin', closeOutside)
    onCleanup(() => {
      document.removeEventListener('pointerdown', closeOutside)
      document.removeEventListener('focusin', closeOutside)
    })
  })
  return (
    <details class="appearance" ref={menu} onKeyDown={e => {
      if (e.key === 'Escape') {
        menu.open = false
        trigger.focus()
      }
    }}>
      <summary ref={trigger} class="icon-link" aria-label={t('Appearance', '外观')} title={t('Appearance', '外观')}>
        <Icon name={theme() === 'system' ? 'monitor' : theme() === 'dark' ? 'moon' : 'sun'} size={19} />
      </summary>
      <ThemeSwitch labels class="theme-menu" />
    </details>
  )
}

function Header(props: IHeaderProps) {
  const t = useT()
  const lang = useLang()
  return (
    <header class="nav">
      <div class="nav-inner wrap">
        <LangLink to="/" class="brand" aria-label={site.name}>
          <svg viewBox="0 0 45 39" width="42" height="37" fill="none" stroke="currentColor" stroke-width="3.7" stroke-linecap="round" aria-hidden="true">
            <path d="M3 22v4m5-11v13m5-21v22m5-25v20m5-10v5m5-8v16m5-20v25m5-15v12m5-7v4" />
          </svg>
          <span>{t('Shanhai', '山海')}</span>
        </LangLink>
        <nav aria-label={t('Main menu', '主导航')}>
          <Link to={pathIn(lang(), '/') as '/'} activeOptions={{ exact: true }} class="nav-link nav-overview">{t('Overview', '概览')}</Link>
          <LangLink to="/download" class="nav-link">{t('Downloads', '下载')}</LangLink>
          <LangLink to="/plugins" class="nav-link">{t('Plugins', '插件库')}</LangLink>
        </nav>
        <div class="nav-end">
          <LangMenu path={props.langPath} />
          <Appearance />
          <a class="icon-link source-link" href={repo} aria-label={t('View source on GitHub', 'GitHub 源码')}>
            <GitHubMark size={20} />
          </a>
        </div>
      </div>
    </header>
  )
}

function Footer() {
  const t = useT()
  return (
    <footer class="footer wrap">
      <span>{t('Shanhai', '山海')} <span aria-hidden="true"> / </span> <a href={`${repo}/blob/main/LICENSE`}>AGPL-3.0</a></span>
      <a class="text-link" href={repo}><GitHubMark size={16} /> GitHub <Icon name="arrow" class="outward" size={15} /></a>
    </footer>
  )
}
