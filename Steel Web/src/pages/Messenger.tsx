import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { ArrowLeft, Ban, Download, LockKeyhole, MessageCircle, Plus, Send, ShieldCheck, Trash2, UserMinus, X } from 'lucide-react'
import { toast } from 'sonner'
import { api, formatBytes, formatTime, jsonBody } from '../api'
import type { AppState, Contact, FileMeta, Message } from '../types'

type Props = {
  state: AppState
  refresh: () => Promise<void>
  selectedPeer: string
  setSelectedPeer: (peer: string) => void
  query: string
}

export default function Messenger({ state, refresh, selectedPeer, setSelectedPeer, query }: Props) {
  const [text, setText] = useState('')
  const [sending, setSending] = useState(false)
  const [adding, setAdding] = useState(false)
  const [showAdd, setShowAdd] = useState(false)
  const endRef = useRef<HTMLDivElement>(null)
  const selected = state.contacts.find((contact) => contact.peerId === selectedPeer)
  const messages = selectedPeer ? state.conversations[selectedPeer] ?? [] : []

  const visibleContacts = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase('ru')
    if (!needle) return state.contacts
    return state.contacts.filter((contact) => {
      const history = state.conversations[contact.peerId] ?? []
      const last = history[history.length - 1]
      return [contact.name, contact.peerId, last?.text ?? ''].join(' ').toLocaleLowerCase('ru').includes(needle)
    })
  }, [query, state.contacts, state.conversations])

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: 'end' })
  }, [messages.length, selectedPeer])

  async function addContact(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const data = new FormData(form)
    setAdding(true)
    try {
      await api<Contact>('/api/contacts', jsonBody({ name: data.get('name'), multiaddr: data.get('multiaddr') }))
      form.reset()
      setShowAdd(false)
      await refresh()
      toast.success('Контакт записан')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Контакт не добавлен')
    } finally {
      setAdding(false)
    }
  }

  async function sendMessage(event: FormEvent) {
    event.preventDefault()
    if (!selectedPeer || !text.trim()) return
    setSending(true)
    try {
      await api<Message>('/api/messages', jsonBody({ peerId: selectedPeer, text }))
      setText('')
      await refresh()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Сообщение не отправлено')
    } finally {
      setSending(false)
    }
  }

  async function block(contact: Contact) {
    try {
      await api('/api/contacts/block', jsonBody({ peerId: contact.peerId, blocked: !contact.blocked }))
      await refresh()
      toast.success(contact.blocked ? 'Пользователь разблокирован' : 'Входящие события пользователя блокируются')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Действие не выполнено')
    }
  }

  async function removeContact(contact: Contact) {
    if (!window.confirm(`Удалить ${contact.name} из записной книжки? Переписка останется на этом устройстве.`)) return
    try {
      await api(`/api/contacts?peer=${encodeURIComponent(contact.peerId)}`, { method: 'DELETE' })
      setSelectedPeer('')
      await refresh()
      toast.success('Контакт удалён')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Контакт не удалён')
    }
  }

  async function deleteHistory() {
    if (!selected || !window.confirm('Удалить эту переписку только на вашем устройстве?')) return
    try {
      await api(`/api/conversation?peer=${encodeURIComponent(selected.peerId)}`, { method: 'DELETE' })
      await refresh()
      toast.success('Локальная переписка удалена')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Переписка не удалена')
    }
  }

  async function requestFile(file: FileMeta) {
    try {
      await api('/api/files/request', jsonBody({ file }))
      await refresh()
      toast.success('Файл получен и сохранён')
      window.location.href = `/api/files/download?cid=${encodeURIComponent(file.cid)}`
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Владелец не передал файл')
    }
  }

  return (
    <section className="messenger-layout surface" aria-labelledby="messenger-title">
      <div className={selectedPeer ? 'contacts-pane mobile-hidden' : 'contacts-pane'}>
        <div className="pane-heading">
          <div><h1 id="messenger-title">Сообщения</h1><span>{state.contacts.length} контактов</span></div>
          <button type="button" className="icon-action add-contact-button" aria-label={showAdd ? 'Закрыть добавление контакта' : 'Добавить контакт'} aria-expanded={showAdd} onClick={() => setShowAdd((value) => !value)}>
            {showAdd ? <X size={19} /> : <Plus size={20} />}
          </button>
        </div>

        {showAdd && (
          <form className="contact-form" onSubmit={addContact}>
            <div className="contact-form-heading"><strong>Новый контакт</strong><span>По полному адресу узла</span></div>
            <input name="name" aria-label="Имя контакта" placeholder="Имя" maxLength={60} required />
            <textarea name="multiaddr" aria-label="Multiaddr контакта" placeholder="/ip4/…/tcp/…/p2p/…" rows={3} required />
            <button className="primary-button" type="submit" disabled={adding}><Plus size={16} aria-hidden="true" />{adding ? 'Подключаем…' : 'Добавить контакт'}</button>
          </form>
        )}

        <div className="contact-list">
          {visibleContacts.length === 0 ? (
            <div className="contacts-empty">
              <MessageCircle size={25} />
              <strong>{query ? 'Контакты не найдены' : 'Пока нет контактов'}</strong>
              <p>{query ? 'Проверьте имя или очистите строку поиска.' : 'Нажмите «плюс» и добавьте полный адрес пира.'}</p>
            </div>
          ) : visibleContacts.map((contact) => {
            const history = state.conversations[contact.peerId] ?? []
            const last = history[history.length - 1]
            return (
              <button type="button" className={selectedPeer === contact.peerId ? 'contact-row selected' : 'contact-row'} key={contact.peerId} onClick={() => setSelectedPeer(contact.peerId)} aria-pressed={selectedPeer === contact.peerId}>
                <span className="avatar" aria-hidden="true">{contact.name.slice(0, 1).toUpperCase()}</span>
                <span className="contact-copy">
                  <strong>{contact.name}</strong>
                  <span>{contact.blocked ? 'В чёрном списке' : last?.text || contact.peerId.slice(0, 16)}</span>
                </span>
                <i className={contact.online ? 'presence online' : 'presence'} aria-label={contact.online ? 'Онлайн' : 'Офлайн'} />
              </button>
            )
          })}
        </div>
      </div>

      <div className={selectedPeer ? 'conversation-pane' : 'conversation-pane empty-conversation'}>
        {!selected ? (
          <div className="empty-state conversation-empty">
            <span className="empty-mark"><ShieldCheck size={27} /></span>
            <h2>Ваши личные сообщения</h2>
            <p>Выберите контакт слева. Сообщения шифруются на устройстве до отправки в P2P-сеть.</p>
            <span className="encryption-badge"><LockKeyhole size={14} />X25519 + AES-GCM</span>
          </div>
        ) : (
          <>
            <header className="conversation-header">
              <button type="button" className="icon-action mobile-back" aria-label="К списку контактов" onClick={() => setSelectedPeer('')}><ArrowLeft size={20} /></button>
              <span className="avatar small" aria-hidden="true">{selected.name.slice(0, 1).toUpperCase()}</span>
              <div className="conversation-person">
                <strong>{selected.name}</strong>
                <span>{selected.online ? 'В сети' : 'Не в сети'} · {selected.keyReady ? 'ключи проверены' : 'ожидание ключей'}</span>
              </div>
              <div className="conversation-tools">
                <button type="button" className="icon-action" title={selected.blocked ? 'Разблокировать' : 'В чёрный список'} aria-label={selected.blocked ? 'Разблокировать' : 'В чёрный список'} onClick={() => block(selected)}><Ban size={18} className={selected.blocked ? 'danger-icon' : ''} /></button>
                <button type="button" className="icon-action" title="Удалить локальную переписку" aria-label="Удалить локальную переписку" onClick={deleteHistory}><Trash2 size={18} /></button>
                <button type="button" className="icon-action" title="Удалить контакт" aria-label="Удалить контакт" onClick={() => removeContact(selected)}><UserMinus size={18} /></button>
              </div>
            </header>
            {selected.blocked && <div className="warning-strip">Входящие сообщения и файлы от этого пользователя отклоняются.</div>}
            <div className="messages-scroll">
              {messages.length === 0 ? (
                <div className="messages-empty"><span className="avatar large" aria-hidden="true">{selected.name.slice(0, 1).toUpperCase()}</span><strong>Начало переписки с {selected.name}</strong><p>Напишите первое зашифрованное сообщение.</p></div>
              ) : messages.map((message) => (
                <div className={message.outgoing ? 'message-row outgoing' : 'message-row'} key={message.id}>
                  <div className={message.kind === 'file_offer' ? 'message-bubble file-message' : 'message-bubble'}>
                    <p>{message.text}</p>
                    {message.file && (
                      <div className="message-file">
                        <span>{message.file.name} · {formatBytes(message.file.size)}</span>
                        {!message.outgoing && <button type="button" className="small-button" onClick={() => requestFile(message.file!)}><Download size={15} />Запросить и скачать</button>}
                      </div>
                    )}
                    <time>{formatTime(message.createdAt)}</time>
                  </div>
                </div>
              ))}
              <div ref={endRef} />
            </div>
            <form className="message-composer" onSubmit={sendMessage}>
              <LockKeyhole size={16} className="composer-lock" aria-hidden="true" />
              <label htmlFor="message-text" className="sr-only">Сообщение</label>
              <textarea id="message-text" value={text} onChange={(event) => setText(event.target.value)} placeholder="Напишите сообщение…" rows={1} maxLength={8000} onKeyDown={(event) => {
                if (event.key === 'Enter' && !event.shiftKey) {
                  event.preventDefault()
                  event.currentTarget.form?.requestSubmit()
                }
              }} />
              <button type="submit" className="send-button" aria-label="Отправить сообщение" disabled={sending || !text.trim()}><Send size={19} /></button>
            </form>
          </>
        )}
      </div>
    </section>
  )
}
