import { useState, type FormEvent } from 'react'
import { Check, Copy, Link2, LockKeyhole, Monitor, Moon, Save, ShieldCheck, Sun, Wifi } from 'lucide-react'
import { toast } from 'sonner'
import { api, jsonBody } from '../api'
import type { AppState, Contact, ThemePreference } from '../types'

type Props = {
  state: AppState
  refresh: () => Promise<void>
  theme: ThemePreference
  onThemeChange: (theme: ThemePreference) => void
}

const themeOptions = [
  { id: 'system' as const, label: 'Системная', icon: Monitor },
  { id: 'light' as const, label: 'Светлая', icon: Sun },
  { id: 'dark' as const, label: 'Тёмная', icon: Moon },
]

export default function Settings({ state, refresh, theme, onThemeChange }: Props) {
  const [saving, setSaving] = useState(false)
  const [connecting, setConnecting] = useState(false)

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    setSaving(true)
    try {
      await api('/api/settings', jsonBody({
        name: data.get('name'), bio: data.get('bio'), bootstrap: data.get('bootstrap'), autoShare: data.get('autoShare') === 'on',
      }))
      await refresh()
      toast.success('Настройки сохранены')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Настройки не сохранены')
    } finally {
      setSaving(false)
    }
  }

  async function connect(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const address = String(new FormData(form).get('address') ?? '')
    setConnecting(true)
    try {
      await api<Contact>('/api/connect', jsonBody({ multiaddr: address }))
      form.reset()
      await refresh()
      toast.success('Соединение установлено, ключи проверены')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось подключиться')
    } finally {
      setConnecting(false)
    }
  }

  async function copy(value: string, label: string) {
    try {
      await navigator.clipboard.writeText(value)
      toast.success(`${label} скопирован`)
    } catch {
      toast.error('Браузер запретил копирование')
    }
  }

  async function unblock(contact: Contact) {
    try {
      await api('/api/contacts/block', jsonBody({ peerId: contact.peerId, blocked: false }))
      await refresh()
      toast.success('Пользователь разблокирован')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Действие не выполнено')
    }
  }

  const blocked = state.contacts.filter((contact) => contact.blocked)

  return (
    <section className="page-stack settings-page" aria-labelledby="settings-title">
      <div className="page-heading">
        <div><h1 id="settings-title">Настройки</h1><p>Внешний вид, профиль и параметры вашего узла.</p></div>
      </div>

      <section className="settings-card surface" aria-labelledby="appearance-title">
        <div className="settings-card-heading"><div><h2 id="appearance-title">Внешний вид</h2><p>Тема применяется сразу и сохраняется на этом устройстве.</p></div></div>
        <div className="theme-options" role="group" aria-label="Тема интерфейса">
          {themeOptions.map((option) => {
            const Icon = option.icon
            return <button type="button" key={option.id} className={theme === option.id ? 'theme-option active' : 'theme-option'} onClick={() => onThemeChange(option.id)} aria-pressed={theme === option.id}><Icon size={20} /><span>{option.label}</span>{theme === option.id && <Check size={16} className="theme-check" />}</button>
          })}
        </div>
      </section>

      <form className="settings-form settings-card surface" onSubmit={save}>
        <div className="form-section">
          <div className="settings-card-heading"><div><h2>Профиль</h2><p>Эти данные видят ваши контакты рядом с публикациями.</p></div></div>
          <div className="two-fields">
            <label className="field-label">Имя<input name="name" defaultValue={state.profile.name} required maxLength={60} /></label>
            <label className="field-label">О себе<input name="bio" defaultValue={state.profile.bio} maxLength={240} placeholder="Пара слов для контактов" /></label>
          </div>
        </div>
        <div className="form-section">
          <div className="settings-card-heading"><div><h2>Соединение</h2><p>Адреса bootstrap-узлов для обнаружения пиров и файлов.</p></div></div>
          <label className="field-label">Bootstrap-узлы<textarea name="bootstrap" defaultValue={state.settings.bootstrap} rows={3} placeholder="Полные multiaddr через запятую" /></label>
          <div className="two-fields">
            <label className="field-label">P2P прослушивание<input value={state.settings.p2pListen} readOnly /></label>
            <label className="field-label">Веб-сервер<input value={state.settings.httpListen} readOnly /></label>
          </div>
          <label className="check-row"><input type="checkbox" name="autoShare" defaultChecked={state.settings.autoShare} /><span><strong>Автоматически раздавать файлы из ленты</strong><small>После получения публикации узел сохранит вложение и включит раздачу.</small></span></label>
        </div>
        <button className="primary-button align-start" type="submit" disabled={saving}><Save size={17} />{saving ? 'Сохраняем…' : 'Сохранить настройки'}</button>
      </form>

      <section className="settings-card surface">
        <div className="settings-card-heading"><div><h2>Адрес вашего узла</h2><p>Передайте полный адрес человеку, которого хотите добавить.</p></div></div>
        <label className="field-label">Multiaddr<div className="copy-field"><code>{state.address}</code><button type="button" className="icon-action" aria-label="Скопировать адрес узла" onClick={() => copy(state.address, 'Адрес')}><Copy size={17} /></button></div></label>
        <label className="field-label">Peer ID<div className="copy-field"><code>{state.profile.peerId}</code><button type="button" className="icon-action" aria-label="Скопировать Peer ID" onClick={() => copy(state.profile.peerId, 'Peer ID')}><Copy size={17} /></button></div></label>
      </section>

      <section className="settings-card surface">
        <div className="settings-card-heading"><div><h2>Прямое подключение</h2><p>Проверить соединение и обменяться ключами шифрования.</p></div></div>
        <form className="connect-form" onSubmit={connect}>
          <label className="sr-only" htmlFor="direct-address">Multiaddr пира</label>
          <input id="direct-address" name="address" placeholder="/ip4/…/tcp/…/p2p/…" required />
          <button className="secondary-button" type="submit" disabled={connecting}><Link2 size={17} />{connecting ? 'Проверяем…' : 'Подключить'}</button>
        </form>
      </section>

      <div className="security-grid surface">
        <div><ShieldCheck size={22} /><strong>Сквозное шифрование</strong><p>X25519 ECDH и AES-GCM защищают личные события и файлы.</p></div>
        <div><Wifi size={22} /><strong>Прямая и DHT-доставка</strong><p>Сообщения идут напрямую, публичные файлы находятся по CID.</p></div>
        <div><LockKeyhole size={22} /><strong>Локальный контроль</strong><p>История и ключи остаются на вашем устройстве.</p></div>
      </div>

      <section className="settings-card surface">
        <div className="settings-card-heading"><div><h2>Чёрный список <span className="heading-count">{blocked.length}</span></h2><p>Входящие события этих пользователей отклоняются.</p></div></div>
        {blocked.length === 0 ? <p className="muted-copy">Заблокированных пользователей нет.</p> : blocked.map((contact) => (
          <div className="blocked-row" key={contact.peerId}>
            <span className="avatar small" aria-hidden="true">{contact.name.slice(0, 1).toUpperCase()}</span>
            <span className="blocked-person"><strong>{contact.name}</strong><small>{contact.peerId}</small></span>
            <button type="button" className="small-button" onClick={() => unblock(contact)}><Check size={15} />Разблокировать</button>
          </div>
        ))}
      </section>
    </section>
  )
}
