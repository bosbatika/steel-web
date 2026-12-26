package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/dgraph-io/badger"
)

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", a.handleState)
	mux.HandleFunc("/api/info", a.handleInfo)
	mux.HandleFunc("/api/contacts", a.handleContacts)
	mux.HandleFunc("/api/contacts/block", a.handleBlock)
	mux.HandleFunc("/api/connect", a.handleConnect)
	mux.HandleFunc("/api/messages", a.handleMessages)
	mux.HandleFunc("/api/conversation", a.handleConversation)
	mux.HandleFunc("/api/posts", a.handlePosts)
	mux.HandleFunc("/api/posts/reaction", a.handleReaction)
	mux.HandleFunc("/api/posts/save", a.handlePostSave)
	mux.HandleFunc("/api/posts/share", a.handlePostShare)
	mux.HandleFunc("/api/files", a.handleFiles)
	mux.HandleFunc("/api/files/request", a.handleFileRequest)
	mux.HandleFunc("/api/files/download", a.handleDownload)
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "API-маршрут не найден")
	}))
	mux.Handle("/", http.FileServer(http.Dir("./web")))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxMessageSize)
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func requireMethod(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, method := range methods {
		if r.Method == method {
			return true
		}
	}
	writeError(w, http.StatusMethodNotAllowed, "метод не поддерживается")
	return false
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	contacts, err := a.contacts()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	posts, err := a.posts()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	files, err := a.files()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	conversations, err := a.allConversations()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	connected := 0
	for _, contact := range contacts {
		if contact.Online {
			connected++
		}
	}
	writeJSON(w, 200, State{
		Profile: a.profile(), Address: a.localAddress(), Settings: a.settings(),
		Contacts: contacts, Posts: posts, Files: files, Conversations: conversations,
		Connected: connected, Encrypted: true,
	})
}

func (a *App) handleInfo(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	writeJSON(w, 200, map[string]string{"peer_id": a.host.ID().String(), "addrs": a.localAddress()})
}

func (a *App) handleContacts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var request struct {
			Name      string `json:"name"`
			Multiaddr string `json:"multiaddr"`
		}
		if !decodeJSON(w, r, &request) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		contact, err := a.connectToPeer(ctx, request.Multiaddr, strings.TrimSpace(request.Name))
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, 200, contact)
	case http.MethodDelete:
		peerID := r.URL.Query().Get("peer")
		if peerID == "" {
			writeError(w, 400, "не указан Peer ID")
			return
		}
		err := a.db.Update(func(txn *badger.Txn) error {
			err := txn.Delete([]byte("contact:" + peerID))
			if err == badger.ErrKeyNotFound {
				return nil
			}
			return err
		})
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		requireMethod(w, r)
	}
}

func (a *App) handleBlock(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		PeerID  string `json:"peerId"`
		Blocked bool   `json:"blocked"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.PeerID == "" {
		writeError(w, 400, "не указан Peer ID")
		return
	}
	if err := a.setBlocked(request.PeerID, request.Blocked); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleConnect(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		Multiaddr string `json:"multiaddr"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	contact, err := a.connectToPeer(ctx, request.Multiaddr, "")
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, contact)
}

func (a *App) handleMessages(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		PeerID string `json:"peerId"`
		Text   string `json:"text"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Text = strings.TrimSpace(request.Text)
	if request.PeerID == "" || request.Text == "" {
		writeError(w, 400, "укажите получателя и текст")
		return
	}
	message := Message{
		ID: randomID(), PeerID: request.PeerID, FromID: a.host.ID().String(),
		Text: request.Text, Kind: "chat", Outgoing: true, CreatedAt: time.Now().UTC(),
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := a.sendEvent(ctx, request.PeerID, Event{Type: "chat", Message: &message}); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := a.saveMessage(message); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, message)
}

func (a *App) handleConversation(w http.ResponseWriter, r *http.Request) {
	peerID := r.URL.Query().Get("peer")
	if peerID == "" {
		writeError(w, 400, "не указан Peer ID")
		return
	}
	switch r.Method {
	case http.MethodGet:
		messages, err := a.conversation(peerID)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, messages)
	case http.MethodDelete:
		if err := a.deleteConversation(peerID); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		requireMethod(w, r)
	}
}

func (a *App) handlePosts(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+maxMessageSize)
	if err := r.ParseMultipartForm(maxFileSize); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	text := strings.TrimSpace(r.FormValue("text"))
	post := Post{
		ID: randomID(), AuthorID: a.host.ID().String(), AuthorName: a.profile().Name,
		AuthorAddr: a.localAddress(), Text: text, Likes: []string{}, Comments: []Comment{}, CreatedAt: time.Now().UTC(),
	}
	file, header, err := r.FormFile("file")
	if err == nil {
		defer file.Close()
		data, err := readLimited(file, maxFileSize)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		meta, err := a.storeUploadedFile(data, header.Filename, header.Header.Get("Content-Type"), true)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		post.File = &meta
	} else if err != http.ErrMissingFile {
		writeError(w, 400, err.Error())
		return
	}
	if post.Text == "" && post.File == nil {
		writeError(w, 400, "добавьте текст или файл")
		return
	}
	if err := a.savePost(post); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	a.broadcast(Event{Type: "post", Post: &post})
	writeJSON(w, 200, post)
}

func (a *App) storeUploadedFile(data []byte, name, mimeType string, public bool) (FileMeta, error) {
	contentID, err := publicCID(data)
	if err != nil {
		return FileMeta{}, err
	}
	meta := FileMeta{
		CID: contentID.String(), Name: name, Size: int64(len(data)), MIME: mimeType,
		Public: public, Shared: public, OwnerID: a.host.ID().String(), CreatedAt: time.Now().UTC(),
	}
	if err := a.putFileData(meta.CID, data); err != nil {
		return FileMeta{}, err
	}
	if err := a.saveFileMeta(meta); err != nil {
		return FileMeta{}, err
	}
	if public {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		// Локальная публикация и прямая передача работают даже без DHT-пиров.
		_ = a.provideCID(ctx, meta.CID, true)
	}
	return meta, nil
}

func (a *App) handleReaction(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var reaction Reaction
	if !decodeJSON(w, r, &reaction) {
		return
	}
	reaction.FromID = a.host.ID().String()
	reaction.FromName = a.profile().Name
	if err := a.applyReaction(reaction); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	a.broadcast(Event{Type: "reaction", Reaction: &reaction})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) postForTransfer(r *http.Request) (Post, error) {
	var request struct {
		PostID string `json:"postId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxMessageSize)).Decode(&request); err != nil {
		return Post{}, err
	}
	post, err := a.post(request.PostID)
	if err != nil {
		return Post{}, err
	}
	if post.File == nil {
		return Post{}, fmt.Errorf("в публикации нет файла")
	}
	return post, nil
}

func (a *App) handlePostSave(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	post, err := a.postForTransfer(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	data, err := a.fetchPublic(ctx, post.File.CID, post.AuthorAddr)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	meta := *post.File
	meta.Shared = false
	meta.Public = true
	meta.Size = int64(len(data))
	if err := a.saveFileMeta(meta); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, meta)
}

func (a *App) handlePostShare(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	post, err := a.postForTransfer(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if _, err := a.fetchPublic(ctx, post.File.CID, post.AuthorAddr); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	meta := *post.File
	meta.Public = true
	meta.Shared = true
	if err := a.saveFileMeta(meta); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	_ = a.provideCID(ctx, meta.CID, true)
	a.broadcast(Event{Type: "post", Post: &post})
	writeJSON(w, 200, meta)
}

func (a *App) handleFiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+maxMessageSize)
		if err := r.ParseMultipartForm(maxFileSize); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeError(w, 400, "выберите файл")
			return
		}
		defer file.Close()
		data, err := readLimited(file, maxFileSize)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		public := r.FormValue("mode") != "private"
		meta, err := a.storeUploadedFile(data, header.Filename, header.Header.Get("Content-Type"), public)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		recipient := r.FormValue("recipient")
		if !public {
			if recipient == "" {
				writeError(w, 400, "выберите получателя приватного файла")
				return
			}
			message := Message{
				ID: randomID(), PeerID: recipient, FromID: a.host.ID().String(), Kind: "file_offer",
				Text: "Предложен файл: " + meta.Name, File: &meta, Outgoing: true, CreatedAt: time.Now().UTC(),
			}
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			if err := a.sendEvent(ctx, recipient, Event{Type: "file_offer", Message: &message}); err != nil {
				writeError(w, http.StatusBadGateway, err.Error())
				return
			}
			if err := a.saveMessage(message); err != nil {
				writeError(w, 500, err.Error())
				return
			}
		}
		writeJSON(w, 200, meta)
	case http.MethodDelete:
		id := r.URL.Query().Get("cid")
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := a.deleteFile(ctx, id); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		requireMethod(w, r)
	}
}

func (a *App) handleFileRequest(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		File FileMeta `json:"file"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.File.Public || request.File.OwnerID == "" {
		writeError(w, 400, "некорректное предложение файла")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := a.requestPrivateFile(ctx, request.File.CID, request.File.OwnerID); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	request.File.Shared = false
	if err := a.saveFileMeta(request.File); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, request.File)
}

func (a *App) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	id := r.URL.Query().Get("cid")
	data, err := a.fileData(id)
	if err != nil {
		writeError(w, 404, "файл не сохранён локально")
		return
	}
	meta, _ := a.fileMeta(id)
	if meta.MIME != "" {
		w.Header().Set("Content-Type", meta.MIME)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	name := mime.FormatMediaType("attachment", map[string]string{"filename": meta.Name})
	w.Header().Set("Content-Disposition", name)
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	_, _ = w.Write(data)
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		Name      string `json:"name"`
		Bio       string `json:"bio"`
		Bootstrap string `json:"bootstrap"`
		AutoShare bool   `json:"autoShare"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Name) == "" {
		writeError(w, 400, "имя не может быть пустым")
		return
	}
	profile := a.profile()
	profile.Name = strings.TrimSpace(request.Name)
	profile.Bio = strings.TrimSpace(request.Bio)
	settings := a.settings()
	settings.Bootstrap = strings.TrimSpace(request.Bootstrap)
	settings.AutoShare = request.AutoShare
	if err := a.putJSON("profile", profile); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if err := a.putJSON("settings", settings); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a.connectConfiguredPeers(ctx)
	}()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
