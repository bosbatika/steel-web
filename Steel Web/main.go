package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger"
	badgerds "github.com/ipfs/go-ds-badger"
	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	libp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
)

const (
	maxMessageSize = 1 << 20
	maxFileSize    = 100 << 20
	maxCIDSize     = 4 * 1024
)

func main() {
	httpAddr := flag.String("http", "127.0.0.1:8080", "адрес веб-сервера")
	p2pListen := flag.String("p2p", "/ip4/0.0.0.0/tcp/8084", "multiaddr прослушивания P2P")
	dataDir := flag.String("data", "./steelweb-data", "каталог локальных данных")
	bootstrap := flag.String("bootstrap", os.Getenv("CHAT_BOOTSTRAP"), "bootstrap multiaddr через запятую")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0700); err != nil {
		log.Fatal(err)
	}
	identity, err := loadOrCreateIdentity(*dataDir)
	if err != nil {
		log.Fatal("ключ аккаунта: ", err)
	}

	manager, err := connmgr.NewConnManager(20, 100, connmgr.WithSilencePeriod(time.Minute))
	if err != nil {
		log.Fatal(err)
	}
	defer manager.Close()

	host, err := libp2p.New(
		libp2p.ListenAddrStrings(*p2pListen),
		libp2p.ConnectionManager(manager),
		libp2p.NATPortMap(),
		libp2p.EnableRelay(),
		libp2p.EnableRelayService(
			relay.WithLimit(&relay.RelayLimit{Duration: 10 * time.Minute, Data: 100 << 20}),
			relay.WithResources(relay.Resources{MaxReservations: 25, MaxCircuits: 8}),
		),
		libp2p.Identity(identity),
	)
	if err != nil {
		log.Fatal("создание P2P-ноды: ", err)
	}
	defer host.Close()

	db, err := badger.Open(badger.DefaultOptions(filepath.Join(*dataDir, "messages")).WithTruncate(true).WithLogger(nil))
	if err != nil {
		log.Fatal("основная БД: ", err)
	}
	defer db.Close()
	ds, err := badgerds.NewDatastore(filepath.Join(*dataDir, "dht"), nil)
	if err != nil {
		log.Fatal("БД DHT: ", err)
	}
	defer ds.Close()

	kad, err := dht.New(host, dht.Mode(dht.ModeServer), dht.ProtocolPrefix("/steelweb"), dht.Datastore(ds))
	if err != nil {
		log.Fatal("DHT: ", err)
	}
	defer kad.Close()
	bootstrapCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := kad.Bootstrap(bootstrapCtx); err != nil {
		log.Fatal("запуск DHT: ", err)
	}

	app := &App{
		host:       host,
		db:         db,
		dht:        kad,
		identity:   identity,
		dataDir:    *dataDir,
		p2pListen:  *p2pListen,
		httpListen: *httpAddr,
	}
	app.encryptionKey, err = loadOrCreateEncryptionKey(db)
	if err != nil {
		log.Fatal("ключ шифрования: ", err)
	}
	if err := app.initializeSettings(*bootstrap); err != nil {
		log.Fatal("настройки: ", err)
	}
	app.registerProtocols()
	app.connectConfiguredPeers(bootstrapCtx)

	mux := app.routes()
	server := &http.Server{
		Addr:              *httpAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("Steel Web запущена: http://%s", *httpAddr)
	log.Printf("Peer ID: %s", host.ID())
	for _, address := range host.Addrs() {
		log.Printf("Адрес для контакта: %s/p2p/%s", address, host.ID())
	}
	log.Fatal(server.ListenAndServe())
}

func loadOrCreateIdentity(dataDir string) (libp2pcrypto.PrivKey, error) {
	path := filepath.Join(dataDir, "identity.key")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// Поддержка ключа из первой версии мессенджера.
		data, err = os.ReadFile("conig.text")
	}
	if err == nil {
		raw, decodeErr := base64.StdEncoding.DecodeString(string(data))
		if decodeErr != nil {
			return nil, decodeErr
		}
		key, restoreErr := libp2pcrypto.UnmarshalPrivateKey(raw)
		if restoreErr != nil {
			return nil, restoreErr
		}
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			if saveErr := os.WriteFile(path, data, 0600); saveErr != nil {
				return nil, saveErr
			}
		}
		return key, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}

	key, _, err := libp2pcrypto.GenerateECDSAKeyPair(rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := libp2pcrypto.MarshalPrivateKey(key)
	if err != nil {
		return nil, err
	}
	encoded := []byte(base64.StdEncoding.EncodeToString(raw))
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func (a *App) localAddress() string {
	addresses := a.host.Addrs()
	if len(addresses) == 0 {
		return ""
	}
	return fmt.Sprintf("%s/p2p/%s", addresses[0], a.host.ID())
}
