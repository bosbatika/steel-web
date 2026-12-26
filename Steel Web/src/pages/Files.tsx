import { useMemo, useRef, useState, type FormEvent } from 'react'
import { Copy, Download, FileUp, Globe2, HardDrive, LockKeyhole, Trash2, X } from 'lucide-react'
import { toast } from 'sonner'
import { api, formatBytes, formatDate } from '../api'
import type { AppState, FileMeta } from '../types'

type Props = {
  state: AppState
  refresh: () => Promise<void>
  query: string
}

export default function Files({ state, refresh, query }: Props) {
  const [mode, setMode] = useState<'public' | 'private'>('public')
  const [uploading, setUploading] = useState(false)
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const fileRef = useRef<HTMLInputElement>(null)

  const visibleFiles = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase('ru')
    if (!needle) return state.files
    return state.files.filter((file) => [file.name, file.cid, file.mime].join(' ').toLocaleLowerCase('ru').includes(needle))
  }, [query, state.files])

  async function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const data = new FormData(form)
    data.set('mode', mode)
    setUploading(true)
    try {
      await api<FileMeta>('/api/files', { method: 'POST', body: data })
      form.reset()
      setSelectedFile(null)
      setMode('public')
      await refresh()
      toast.success(mode === 'public' ? 'Публичный файл готов к раздаче' : 'Приватное предложение отправлено')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Файл не загружен')
    } finally {
      setUploading(false)
    }
  }

  function clearFile() {
    setSelectedFile(null)
    if (fileRef.current) fileRef.current.value = ''
  }

  async function copyCID(cid: string) {
    try {
      await navigator.clipboard.writeText(cid)
      toast.success('CID скопирован')
    } catch {
      toast.error('Не удалось скопировать CID')
    }
  }

  async function remove(file: FileMeta) {
    if (!window.confirm(`Удалить локальную копию «${file.name}»?`)) return
    try {
      await api(`/api/files?cid=${encodeURIComponent(file.cid)}`, { method: 'DELETE' })
      await refresh()
      toast.success('Локальная копия удалена')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Файл не удалён')
    }
  }

  return (
    <section className="page-stack files-page" aria-labelledby="files-title">
      <div className="page-heading">
        <div><h1 id="files-title">Файлы</h1><p>Передавайте содержимое всей сети или одному человеку.</p></div>
        <span className="page-count">{state.files.length}</span>
      </div>

      <div className="upload-card surface">
        <div className="upload-card-heading"><div><h2>Новая передача</h2><p>Выберите способ доставки файла.</p></div><FileUp size={22} /></div>
        <div className="transfer-modes" role="group" aria-label="Режим передачи">
          <button type="button" className={mode === 'public' ? 'mode-button active' : 'mode-button'} onClick={() => setMode('public')} aria-pressed={mode === 'public'}>
            <Globe2 size={20} aria-hidden="true" />
            <span><strong>Публично</strong><small>CID, DHT и раздача пирами</small></span>
          </button>
          <button type="button" className={mode === 'private' ? 'mode-button active' : 'mode-button'} onClick={() => setMode('private')} aria-pressed={mode === 'private'}>
            <LockKeyhole size={20} aria-hidden="true" />
            <span><strong>По запросу</strong><small>Предложение в личном сообщении</small></span>
          </button>
        </div>

        <form className="upload-form" onSubmit={upload}>
          <label className="upload-drop">
            <span className="upload-icon"><FileUp size={24} aria-hidden="true" /></span>
            <span><strong>{selectedFile ? selectedFile.name : 'Выберите файл на устройстве'}</strong><small>{selectedFile ? formatBytes(selectedFile.size) : 'Максимальный размер — 100 МиБ'}</small></span>
            <input ref={fileRef} type="file" name="file" required onChange={(event) => setSelectedFile(event.target.files?.[0] ?? null)} />
          </label>
          {selectedFile && <button type="button" className="clear-file-button" onClick={clearFile}><X size={14} />Убрать выбранный файл</button>}
          {mode === 'private' && (
            <label className="field-label">Получатель предложения
              <select name="recipient" required defaultValue="">
                <option value="" disabled>Выберите контакт</option>
                {state.contacts.filter((contact) => !contact.blocked).map((contact) => <option key={contact.peerId} value={contact.peerId}>{contact.name}</option>)}
              </select>
            </label>
          )}
          <div className="upload-footer">
            <p>{mode === 'public' ? 'Файл получит CID и станет доступен для повторной раздачи.' : 'Файл не объявляется в DHT и передаётся с шифрованием.'}</p>
            <button className="primary-button" type="submit" disabled={uploading || !selectedFile || (mode === 'private' && state.contacts.length === 0)}>
              {uploading ? 'Обрабатываем…' : mode === 'public' ? 'Опубликовать файл' : 'Отправить предложение'}
            </button>
          </div>
        </form>
      </div>

      <div className="section-heading-row">
        <div><h2>Локальное хранилище</h2><p>Файлы, которые есть на этом устройстве.</p></div>
        <HardDrive size={20} />
      </div>
      <div className="file-table surface">
        {visibleFiles.length === 0 ? (
          <div className="empty-state compact"><span className="empty-mark"><HardDrive size={23} /></span><h2>{query ? 'Файлы не найдены' : 'Хранилище пусто'}</h2><p>{query ? 'Измените запрос в верхней строке поиска.' : 'Здесь появятся ваши и сохранённые файлы.'}</p></div>
        ) : visibleFiles.map((file) => (
          <div className="file-row" key={file.cid}>
            <span className={file.public ? 'file-type-icon public' : 'file-type-icon private'}>{file.public ? <Globe2 size={20} /> : <LockKeyhole size={20} />}</span>
            <div className="file-main">
              <strong>{file.name}</strong>
              <span>{formatBytes(file.size)} · {formatDate(file.createdAt)}</span>
              <code title={file.cid}>{file.cid}</code>
            </div>
            <div className="file-badges"><span>{file.public ? 'Публичный' : 'Приватный'}</span>{file.shared && <span className="sharing">Раздаётся</span>}</div>
            <div className="file-actions">
              <button type="button" className="icon-action" title="Скопировать CID" aria-label="Скопировать CID" onClick={() => copyCID(file.cid)}><Copy size={17} /></button>
              <a className="icon-action" title="Скачать" aria-label="Скачать" href={`/api/files/download?cid=${encodeURIComponent(file.cid)}`}><Download size={17} /></a>
              <button type="button" className="icon-action danger-hover" title="Удалить локально" aria-label="Удалить локально" onClick={() => remove(file)}><Trash2 size={17} /></button>
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}
