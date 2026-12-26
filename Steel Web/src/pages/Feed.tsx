import { useMemo, useRef, useState, type FormEvent } from 'react'
import { FilePlus2, Newspaper, Paperclip, Radio, Send, X } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '../api'
import PostCard from '../components/PostCard'
import type { AppState, Post } from '../types'

type Props = {
  state: AppState
  refresh: () => Promise<void>
  query: string
}

type FeedFilter = 'all' | 'mine' | 'files'

export default function Feed({ state, refresh, query }: Props) {
  const [sending, setSending] = useState(false)
  const [text, setText] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [filter, setFilter] = useState<FeedFilter>('all')
  const fileRef = useRef<HTMLInputElement>(null)

  const visiblePosts = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase('ru')
    return state.posts.filter((post) => {
      if (filter === 'mine' && post.authorId !== state.profile.peerId) return false
      if (filter === 'files' && !post.file) return false
      if (!needle) return true
      return [post.authorName, post.text, post.file?.name ?? '', post.file?.cid ?? ''].join(' ').toLocaleLowerCase('ru').includes(needle)
    })
  }, [filter, query, state.posts, state.profile.peerId])

  async function publish(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!text.trim() && !file) return
    const form = event.currentTarget
    const data = new FormData(form)
    setSending(true)
    try {
      await api<Post>('/api/posts', { method: 'POST', body: data })
      form.reset()
      setText('')
      setFile(null)
      await refresh()
      toast.success('Публикация добавлена и отправляется контактам')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось опубликовать')
    } finally {
      setSending(false)
    }
  }

  function clearFile() {
    setFile(null)
    if (fileRef.current) fileRef.current.value = ''
  }

  return (
    <section className="page-stack feed-page" aria-labelledby="feed-title">
      <div className="page-heading">
        <div>
          <h1 id="feed-title">Лента</h1>
          <p>Новости людей, которых вы добавили в свою сеть.</p>
        </div>
        <span className="page-count">{state.posts.length}</span>
      </div>

      <form className="composer surface" onSubmit={publish}>
        <div className="composer-main">
          <span className="avatar" aria-hidden="true">{state.profile.name.slice(0, 1).toUpperCase()}</span>
          <label htmlFor="post-text" className="sr-only">Текст публикации</label>
          <textarea id="post-text" name="text" value={text} onChange={(event) => setText(event.target.value)} placeholder="Что у вас нового?" rows={3} maxLength={8000} />
        </div>
        {file && (
          <div className="selected-file">
            <Paperclip size={15} />
            <span>{file.name}</span>
            <button type="button" onClick={clearFile} aria-label="Убрать вложение"><X size={15} /></button>
          </div>
        )}
        <div className="composer-bottom">
          <label className="file-picker">
            <FilePlus2 size={18} aria-hidden="true" />
            <span>Прикрепить файл</span>
            <input ref={fileRef} type="file" name="file" onChange={(event) => setFile(event.target.files?.[0] ?? null)} />
          </label>
          <span className="composer-hint">До 100 МиБ</span>
          <button className="primary-button" type="submit" disabled={sending || (!text.trim() && !file)}>
            <Send size={17} aria-hidden="true" />
            {sending ? 'Публикуем…' : 'Опубликовать'}
          </button>
        </div>
      </form>

      {state.contacts.length === 0 && (
        <div className="inline-note surface">
          <Radio size={19} aria-hidden="true" />
          <div><strong>Ваша сеть пока состоит из одного узла</strong><p>Добавьте контакт в мессенджере — его новые публикации появятся здесь.</p></div>
        </div>
      )}

      <div className="feed-toolbar">
        <div className="segmented-control" role="group" aria-label="Фильтр публикаций">
          <button type="button" className={filter === 'all' ? 'active' : ''} onClick={() => setFilter('all')} aria-pressed={filter === 'all'}>Все</button>
          <button type="button" className={filter === 'mine' ? 'active' : ''} onClick={() => setFilter('mine')} aria-pressed={filter === 'mine'}>Мои</button>
          <button type="button" className={filter === 'files' ? 'active' : ''} onClick={() => setFilter('files')} aria-pressed={filter === 'files'}>С файлами</button>
        </div>
        {query && <span className="search-result-label">По запросу «{query}»</span>}
      </div>

      <div className="feed-list">
        {visiblePosts.length === 0 ? (
          <div className="empty-state surface">
            <span className="empty-mark"><Newspaper size={25} /></span>
            <h2>{query || filter !== 'all' ? 'Ничего не найдено' : 'В ленте пока пусто'}</h2>
            <p>{query || filter !== 'all' ? 'Измените запрос или выберите другой фильтр.' : 'Напишите первую публикацию — она сохранится в профиле и будет отправлена вашим контактам.'}</p>
            {!query && filter !== 'all' && <button type="button" className="secondary-button" onClick={() => setFilter('all')}>Показать все публикации</button>}
          </div>
        ) : visiblePosts.map((post) => <PostCard key={post.id} post={post} state={state} refresh={refresh} />)}
      </div>
    </section>
  )
}
