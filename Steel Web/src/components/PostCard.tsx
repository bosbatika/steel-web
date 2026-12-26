import { useState } from 'react'
import { Bookmark, Download, FileText, Heart, MessageCircle, Send, Share2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, formatBytes, formatDate, jsonBody } from '../api'
import type { AppState, Post } from '../types'

type Props = {
  post: Post
  state: AppState
  refresh: () => Promise<void>
}

export default function PostCard({ post, state, refresh }: Props) {
  const [commentOpen, setCommentOpen] = useState(false)
  const [comment, setComment] = useState('')
  const [busy, setBusy] = useState(false)
  const liked = post.likes.includes(state.profile.peerId)

  async function reaction(action: 'like' | 'unlike' | 'comment') {
    const text = comment.trim()
    if (action === 'comment' && !text) return
    setBusy(true)
    try {
      await api('/api/posts/reaction', jsonBody({ postId: post.id, action, text }))
      if (action === 'comment') setComment('')
      await refresh()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Реакция не отправлена')
    } finally {
      setBusy(false)
    }
  }

  async function transfer(share: boolean, download = false) {
    setBusy(true)
    try {
      await api(`/api/posts/${share ? 'share' : 'save'}`, jsonBody({ postId: post.id }))
      await refresh()
      toast.success(share ? 'Файл сохранён и доступен для раздачи' : 'Файл сохранён локально')
      if (download && post.file) window.location.href = `/api/files/download?cid=${encodeURIComponent(post.file.cid)}`
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Файл не получен')
    } finally {
      setBusy(false)
    }
  }

  return (
    <article className="post-card" aria-busy={busy}>
      <header className="post-header">
        <span className="avatar" aria-hidden="true">{post.authorName.slice(0, 1).toUpperCase()}</span>
        <div className="post-author">
          <strong>{post.authorName}</strong>
          <span>{post.authorId === state.profile.peerId ? 'Ваша публикация' : `Узел ${post.authorId.slice(0, 10)}…`} · {formatDate(post.createdAt)}</span>
        </div>
        {post.authorId === state.profile.peerId && <span className="own-post-label">Моя</span>}
      </header>

      {post.text && <p className="post-text">{post.text}</p>}

      {post.file && (
        <div className="attachment">
          <span className="attachment-icon"><FileText size={23} aria-hidden="true" /></span>
          <div className="attachment-copy">
            <strong>{post.file.name}</strong>
            <span>{formatBytes(post.file.size)} · <span title={post.file.cid}>CID {post.file.cid.slice(0, 12)}…</span></span>
          </div>
          <button type="button" className="icon-action" title="Сохранить и скачать" aria-label="Сохранить и скачать" onClick={() => transfer(false, true)} disabled={busy}>
            <Download size={18} aria-hidden="true" />
          </button>
        </div>
      )}

      <div className="post-actions">
        <button type="button" className={liked ? 'post-action active' : 'post-action'} onClick={() => reaction(liked ? 'unlike' : 'like')} disabled={busy} aria-pressed={liked}>
          <Heart size={19} fill={liked ? 'currentColor' : 'none'} aria-hidden="true" />
          <span>{post.likes.length > 0 ? post.likes.length : 'Нравится'}</span>
        </button>
        <button type="button" className={commentOpen ? 'post-action active' : 'post-action'} onClick={() => setCommentOpen((value) => !value)} aria-expanded={commentOpen}>
          <MessageCircle size={19} aria-hidden="true" />
          <span>{post.comments.length > 0 ? post.comments.length : 'Комментировать'}</span>
        </button>
        {post.file && (
          <>
            <button type="button" className="post-action secondary-action" onClick={() => transfer(false)} disabled={busy}>
              <Bookmark size={18} aria-hidden="true" /><span>Сохранить</span>
            </button>
            <button type="button" className="post-action secondary-action" onClick={() => transfer(true)} disabled={busy}>
              <Share2 size={18} aria-hidden="true" /><span>Раздавать</span>
            </button>
          </>
        )}
      </div>

      {commentOpen && (
        <div className="comments-panel">
          {post.comments.length === 0 && <p className="comments-empty">Комментариев пока нет. Начните обсуждение.</p>}
          {post.comments.map((item) => (
            <div className="comment" key={item.id}>
              <span className="avatar tiny" aria-hidden="true">{(item.fromName || item.fromId).slice(0, 1).toUpperCase()}</span>
              <div>
                <strong>{item.fromName || item.fromId.slice(0, 10)}</strong>
                <p>{item.text}</p>
                <time>{formatDate(item.createdAt)}</time>
              </div>
            </div>
          ))}
          <form className="comment-form" onSubmit={(event) => { event.preventDefault(); void reaction('comment') }}>
            <label className="sr-only" htmlFor={`comment-${post.id}`}>Комментарий</label>
            <input id={`comment-${post.id}`} value={comment} onChange={(event) => setComment(event.target.value)} placeholder="Написать комментарий…" maxLength={2000} />
            <button className="send-comment" type="submit" disabled={busy || !comment.trim()} aria-label="Отправить комментарий"><Send size={17} /></button>
          </form>
        </div>
      )}
    </article>
  )
}
