import { useCallback, useEffect, useState } from 'react'
import {
  BellRing,
  ChevronRight,
  CircleUserRound,
  Copy,
  FolderUp,
  Globe2,
  MessageCircle,
  Moon,
  Newspaper,
  RefreshCw,
  Search,
  Settings as SettingsIcon,
  ShieldCheck,
  Sun,
  X,
} from 'lucide-react'
import { Toaster, toast } from 'sonner'
import { getState } from './api'
import Feed from './pages/Feed'
import Files from './pages/Files'
import Messenger from './pages/Messenger'
import Profile from './pages/Profile'
import Settings from './pages/Settings'
import type { AppState, ThemePreference } from './types'

type Tab = 'profile' | 'feed' | 'messenger' | 'files' | 'settings'

const tabs: { id: Tab; label: string; shortLabel: string; icon: typeof Newspaper }[] = [
  { id: 'profile', label: 'Мой профиль', shortLabel: 'Профиль', icon: CircleUserRound },
  { id: 'feed', label: 'Лента', shortLabel: 'Лента', icon: Newspaper },
  { id: 'messenger', label: 'Мессенджер', shortLabel: 'Чаты', icon: MessageCircle },
  { id: 'files', label: 'Обмен файлами', shortLabel: 'Файлы', icon: FolderUp },
  { id: 'settings', label: 'Настройки', shortLabel: 'Настройки', icon: SettingsIcon },
]

const searchPlaceholders: Record<Tab, string> = {
  profile: 'Поиск по вашим публикациям',
  feed: 'Поиск людей и публикаций',
  messenger: 'Поиск по контактам',
  files: 'Поиск по имени или CID',
  settings: 'Поиск доступен в профиле, ленте и чатах',
}

function tabFromHash(): Tab {
  const value = window.location.hash.slice(1) as Tab
  return tabs.some((tab) => tab.id === value) ? value : 'feed'
}

function storedTheme(): ThemePreference {
  const value = window.localStorage.getItem('steelweb-theme')
  return value === 'light' || value === 'dark' || value === 'system' ? value : 'system'
}

function systemTheme(): 'light' | 'dark' {
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export default function App() {
  const [state, setState] = useState<AppState | null>(null)
  const [active, setActive] = useState<Tab>(tabFromHash)
  const [selectedPeer, setSelectedPeer] = useState('')
  const [initialError, setInitialError] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const [query, setQuery] = useState('')
  const [theme, setTheme] = useState<ThemePreference>(storedTheme)
  const [resolvedTheme, setResolvedTheme] = useState<'light' | 'dark'>(systemTheme)

  const refresh = useCallback(async () => {
    const next = await getState()
    setState(next)
    setInitialError('')
  }, [])

  useEffect(() => {
    refresh().catch((error) => setInitialError(error instanceof Error ? error.message : 'Сервер недоступен'))
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') refresh().catch(() => undefined)
    }, 4000)
    return () => window.clearInterval(timer)
  }, [refresh])

  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const resolved = theme === 'system' ? (media.matches ? 'dark' : 'light') : theme
      setResolvedTheme(resolved)
      document.documentElement.dataset.theme = resolved
      document.documentElement.style.colorScheme = resolved
      window.localStorage.setItem('steelweb-theme', theme)
    }
    apply()
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme])

  useEffect(() => {
    const listener = () => {
      setActive(tabFromHash())
      setQuery('')
    }
    window.addEventListener('hashchange', listener)
    return () => window.removeEventListener('hashchange', listener)
  }, [])

  function navigate(tab: Tab) {
    setActive(tab)
    setQuery('')
    if (window.location.hash !== `#${tab}`) window.location.hash = tab
  }

  function openConversation(peerId: string) {
    setSelectedPeer(peerId)
    navigate('messenger')
  }

  async function manualRefresh() {
    setRefreshing(true)
    try {
      await refresh()
      toast.success('Данные обновлены')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Сервер недоступен')
    } finally {
      setRefreshing(false)
    }
  }

  async function copyAddress() {
    if (!state) return
    try {
      await navigator.clipboard.writeText(state.address)
      toast.success('Адрес узла скопирован')
    } catch {
      toast.error('Не удалось скопировать адрес')
    }
  }

  if (!state) {
    return (
      <main className="startup-screen">
        <div className="startup-logo"><img src="/steel-spider.png" alt="Паук на паутине" /></div>
        <div className="startup-wordmark">Steel <span>Web</span></div>
        {initialError ? (
          <div className="startup-error">
            <p>{initialError}</p>
            <button className="primary-button" onClick={() => { setInitialError(''); refresh().catch((error) => setInitialError(error.message)) }}>Повторить</button>
          </div>
        ) : <p>Подключаемся к вашему узлу…</p>}
      </main>
    )
  }

  const ownPosts = state.posts.filter((post) => post.authorId === state.profile.peerId).length
  const recentContacts = state.contacts.filter((contact) => !contact.blocked).slice(0, 5)

  return (
    <div className="app-shell">
      <Toaster position="top-right" closeButton theme={resolvedTheme} />
      <header className="topbar">
        <button type="button" className="brand" onClick={() => navigate('feed')} aria-label="Steel Web — лента">
          <img src="/steel-spider.png" alt="" />
          <span>Steel <strong>Web</strong></span>
        </button>

        <div className="global-search">
          <Search size={18} aria-hidden="true" />
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={searchPlaceholders[active]}
            aria-label={searchPlaceholders[active]}
            disabled={active === 'settings'}
          />
          {query && <button type="button" aria-label="Очистить поиск" onClick={() => setQuery('')}><X size={16} /></button>}
        </div>

        <div className="topbar-actions">
          <span className="connection-label"><i className={state.connected > 0 ? 'status-dot online' : 'status-dot'} />{state.connected > 0 ? `${state.connected} в сети` : 'Локальный узел'}</span>
          <button type="button" className="icon-action" aria-label="Обновить данные" title="Обновить данные" onClick={manualRefresh}><RefreshCw size={18} className={refreshing ? 'spinning' : ''} /></button>
          <button
            type="button"
            className="icon-action"
            aria-label={resolvedTheme === 'dark' ? 'Включить светлую тему' : 'Включить тёмную тему'}
            title={resolvedTheme === 'dark' ? 'Светлая тема' : 'Тёмная тема'}
            onClick={() => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')}
          >
            {resolvedTheme === 'dark' ? <Sun size={19} /> : <Moon size={19} />}
          </button>
          <button type="button" className="topbar-profile" onClick={() => navigate('profile')} aria-label="Открыть мой профиль">
            <span className="avatar small" aria-hidden="true">{state.profile.name.slice(0, 1).toUpperCase()}</span>
            <span>{state.profile.name}</span>
          </button>
        </div>
      </header>

      <div className="workspace">
        <aside className="navigation-rail">
          <nav className="side-nav" aria-label="Основные разделы">
            {tabs.map((tab) => {
              const Icon = tab.icon
              const count = tab.id === 'messenger' ? state.contacts.length : tab.id === 'files' ? state.files.length : tab.id === 'profile' ? ownPosts : 0
              return (
                <button type="button" key={tab.id} className={active === tab.id ? 'active' : ''} onClick={() => navigate(tab.id)} aria-current={active === tab.id ? 'page' : undefined}>
                  <Icon size={20} />
                  <span>{tab.label}</span>
                  {count > 0 && <b>{count}</b>}
                </button>
              )
            })}
          </nav>
          <div className="rail-node">
            <div><Globe2 size={17} /><strong>P2P-узел</strong><i className={state.connected > 0 ? 'status-dot online' : 'status-dot'} /></div>
            <p>{state.connected > 0 ? 'Соединения активны' : 'Готов к подключению'}</p>
            <button type="button" onClick={copyAddress}><Copy size={14} />Скопировать адрес</button>
          </div>
          <p className="rail-footnote">Steel Web · распределённая социальная сеть</p>
        </aside>

        <main className={active === 'messenger' ? 'main-content messenger-content' : 'main-content'} key={active}>
          {active === 'profile' && <Profile state={state} refresh={refresh} query={query} onEdit={() => navigate('settings')} onCreate={() => navigate('feed')} />}
          {active === 'feed' && <Feed state={state} refresh={refresh} query={query} />}
          {active === 'messenger' && <Messenger state={state} refresh={refresh} selectedPeer={selectedPeer} setSelectedPeer={setSelectedPeer} query={query} />}
          {active === 'files' && <Files state={state} refresh={refresh} query={query} />}
          {active === 'settings' && <Settings state={state} refresh={refresh} theme={theme} onThemeChange={setTheme} />}
        </main>

        <aside className="context-rail">
          <section className="context-profile">
            <button type="button" className="context-profile-main" onClick={() => navigate('profile')}>
              <span className="avatar large" aria-hidden="true">{state.profile.name.slice(0, 1).toUpperCase()}</span>
              <span><strong>{state.profile.name}</strong><small>{state.profile.bio || 'Ваш профиль в Steel Web'}</small></span>
              <ChevronRight size={17} />
            </button>
            <div className="context-stats">
              <button type="button" onClick={() => navigate('profile')}><strong>{ownPosts}</strong><span>публикаций</span></button>
              <button type="button" onClick={() => navigate('messenger')}><strong>{state.contacts.length}</strong><span>контактов</span></button>
            </div>
          </section>

          <section className="context-section">
            <div className="context-heading"><h2>Контакты</h2><button type="button" onClick={() => navigate('messenger')}>Все</button></div>
            {recentContacts.length === 0 ? (
              <p className="context-empty">Добавьте первого человека по адресу его узла.</p>
            ) : recentContacts.map((contact) => (
              <button type="button" className="mini-contact" key={contact.peerId} onClick={() => openConversation(contact.peerId)}>
                <span className="avatar small" aria-hidden="true">{contact.name.slice(0, 1).toUpperCase()}</span>
                <span><strong>{contact.name}</strong><small>{contact.online ? 'В сети' : 'Не в сети'}</small></span>
                <i className={contact.online ? 'presence online' : 'presence'} />
              </button>
            ))}
          </section>

          <section className="context-section security-note">
            <ShieldCheck size={20} />
            <div><strong>Личные данные защищены</strong><p>Сообщения и приватные файлы шифруются на вашем устройстве.</p></div>
          </section>
          <div className="context-meta"><BellRing size={14} /><span>Обновление состояния каждые 4 секунды</span></div>
        </aside>
      </div>

      <nav className="mobile-nav" aria-label="Основные разделы">
        {tabs.map((tab) => {
          const Icon = tab.icon
          return <button type="button" key={tab.id} className={active === tab.id ? 'active' : ''} onClick={() => navigate(tab.id)} aria-current={active === tab.id ? 'page' : undefined}><Icon size={21} /><span>{tab.shortLabel}</span></button>
        })}
      </nav>
    </div>
  )
}
