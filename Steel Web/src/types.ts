export type ThemePreference = 'light' | 'dark' | 'system'

export type Profile = {
  peerId: string
  name: string
  bio: string
}

export type Settings = {
  bootstrap: string
  autoShare: boolean
  p2pListen: string
  httpListen: string
}

export type Contact = {
  peerId: string
  name: string
  multiaddr: string
  createdAt: string
  blocked: boolean
  online: boolean
  keyReady: boolean
}

export type FileMeta = {
  cid: string
  name: string
  size: number
  mime: string
  public: boolean
  shared: boolean
  ownerId: string
  createdAt: string
}

export type Message = {
  id: string
  peerId: string
  fromId: string
  text: string
  kind: 'chat' | 'file_offer'
  file?: FileMeta
  outgoing: boolean
  createdAt: string
}

export type Comment = {
  id: string
  fromId: string
  fromName: string
  text: string
  createdAt: string
}

export type Post = {
  id: string
  authorId: string
  authorName: string
  authorAddr: string
  text: string
  file?: FileMeta
  likes: string[]
  comments: Comment[]
  createdAt: string
}

export type AppState = {
  profile: Profile
  address: string
  settings: Settings
  contacts: Contact[]
  posts: Post[]
  files: FileMeta[]
  conversations: Record<string, Message[]>
  connected: number
  encrypted: boolean
}
