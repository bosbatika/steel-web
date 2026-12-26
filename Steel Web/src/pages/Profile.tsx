import { useMemo } from 'react'
import { Check, Copy, FilePlus2, FolderUp, MessageCircle, Pencil, Plus, ShieldCheck } from 'lucide-react'
import { toast } from 'sonner'
import PostCard from '../components/PostCard'
import type { AppState } from '../types'

type Props = {
  state: AppState
  refresh: () => Promise<void>
  query: string
  onEdit: () => void
  onCreate: () => void
}

export default function Profile({ state, refresh, query, onEdit, onCreate }: Props) {
  const ownPosts = useMemo(() => state.posts
    .filter((post) => post.authorId === state.profile.peerId)
    .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt)), [state.posts, state.profile.peerId])

  const visiblePosts = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase('ru')
    if (!needle) return ownPosts
    return ownPosts.filter((post) => [post.text, post.file?.name ?? '', post.file?.cid ?? ''].join(' ').toLocaleLowerCase('ru').includes(needle))
  }, [ownPosts, query])

  async function copyPeerId() {
    try {
      await navigator.clipboard.writeText(state.profile.peerId)
      toast.success('Peer ID скопирован')
    } catch {
      toast.error('Не удалось скопировать Peer ID')
    }
  }

  return (
    <section className="page-stack profile-page" aria-labelledby="profile-title">
      <div className="profile-card surface">
        <div className="profile-cover">
          <div className="cover-grid" aria-hidden="true" />
          <img src="/steel-spider.png" alt="" aria-hidden="true" />
          <span><ShieldCheck size={15} />Децентрализованный профиль</span>
        </div>
        <div className="profile-body">
          <div className="profile-main">
            <span className="avatar profile-avatar" aria-hidden="true">{state.profile.name.slice(0, 1).toUpperCase()}</span>
            <div className="profile-identity">
              <h1 id="profile-title">{state.profile.name}</h1>
              <p>{state.profile.bio || 'Расскажите о себе в настройках профиля.'}</p>
              <button type="button" className="peer-id" onClick={copyPeerId} title={state.profile.peerId}>
                <span>{state.profile.peerId.slice(0, 18)}…</span><Copy size={14} />
              </button>
            </div>
            <div className="profile-actions">
              <button type="button" className="primary-button" onClick={onCreate}><Plus size={17} />Новая публикация</button>
              <button type="button" className="secondary-button" onClick={onEdit}><Pencil size={16} />Редактировать</button>
            </div>
          </div>
          <div className="profile-stats">
            <div><strong>{ownPosts.length}</strong><span>публикаций</span></div>
            <div><strong>{state.contacts.length}</strong><span>контактов</span></div>
            <div><strong>{state.files.length}</strong><span>файлов</span></div>
            <div className="profile-security"><Check size={16} /><span>Ключ узла сохранён локально</span></div>
          </div>
        </div>
      </div>

      <div className="profile-section-heading">
        <div><h2>Мои публикации</h2><p>Все записи, созданные на этом узле.</p></div>
        <span className="page-count">{ownPosts.length}</span>
      </div>

      {query && <div className="search-context">Поиск по вашим публикациям: <strong>«{query}»</strong></div>}

      <div className="feed-list">
        {visiblePosts.length === 0 ? (
          <div className="empty-state surface">
            <span className="empty-mark"><FilePlus2 size={25} /></span>
            <h2>{query ? 'Публикации не найдены' : 'Здесь появятся ваши записи'}</h2>
            <p>{query ? 'Попробуйте другое слово или очистите поиск в верхней строке.' : 'Создайте первую публикацию с текстом или файлом. Она останется в профиле и появится в общей ленте.'}</p>
            {!query && <button type="button" className="primary-button" onClick={onCreate}><Plus size={17} />Создать публикацию</button>}
          </div>
        ) : visiblePosts.map((post) => <PostCard key={post.id} post={post} state={state} refresh={refresh} />)}
      </div>

      <div className="profile-links surface">
        <div><MessageCircle size={19} /><span><strong>{state.contacts.length} контактов</strong><small>Люди, с которыми связан ваш узел</small></span></div>
        <div><FolderUp size={19} /><span><strong>{state.files.length} файлов</strong><small>Локальное хранилище и раздача</small></span></div>
      </div>
    </section>
  )
}
