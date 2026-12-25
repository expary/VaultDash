// 本机频道统计服务。只接收已核验的频道及消息编号，不订阅更新，不提供通用 RPC 代理。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type query struct {
	Token    string
	ChatID   int64
	Username string
	IDs      []int
}

var publicUsername = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_]{0,31}$")
var errChannelChanged = errors.New("channel identity mismatch")

// 公开用户名可能已转让。只接受 Telegram 返回的同一频道，拒绝从其他实体取值。
func verifiedChannel(id int64, resolved *tg.ContactsResolvedPeer) (*tg.InputChannel, error) {
	if resolved == nil {
		return nil, errChannelChanged
	}
	peer, ok := resolved.Peer.(*tg.PeerChannel)
	if !ok || peer.ChannelID != id {
		return nil, errChannelChanged
	}
	for _, item := range resolved.Chats {
		ch, ok := item.(*tg.Channel)
		if !ok || ch.ID != id || !ch.Broadcast || ch.Min {
			continue
		}
		if hash, ok := ch.GetAccessHash(); ok {
			return &tg.InputChannel{ChannelID: id, AccessHash: hash}, nil
		}
	}
	return nil, errChannelChanged
}

type metric struct {
	ID        int
	Views     int
	Forwards  *int
	Comments  *int
	Reactions *int
}

// 只返回请求中的频道主帖计数。MessageEmpty、无浏览字段、其他会话均不产生假零值。
func metrics(channel int64, ids []int, messages []tg.MessageClass) []metric {
	wanted := make(map[int]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	rows := make([]metric, 0, len(ids))
	for _, raw := range messages {
		m, ok := raw.(*tg.Message)
		if !ok || !m.Post || !wanted[m.ID] {
			continue
		}
		peer, ok := m.PeerID.(*tg.PeerChannel)
		if !ok || peer.ChannelID != channel {
			continue
		}
		views, ok := m.GetViews()
		if !ok || views < 0 {
			continue
		}
		row := metric{ID: m.ID, Views: views}
		if n, ok := m.GetForwards(); ok && n >= 0 {
			row.Forwards = &n
		}
		if replies, ok := m.GetReplies(); ok && replies.Comments && replies.Replies >= 0 {
			row.Comments = &replies.Replies
		}
		if reactions, ok := m.GetReactions(); ok {
			n := 0
			for _, r := range reactions.Results {
				n += r.Count
			}
			row.Reactions = &n
		}
		rows = append(rows, row)
		delete(wanted, m.ID)
	}
	return rows
}

const (
	maxActiveSessions = 4
	maxSessions       = 128
)

type connection struct {
	storage session.StorageMemory
	used    time.Time
	busy    bool
}

type reader struct {
	appID    int
	appHash  string
	mu       sync.Mutex
	sessions map[[32]byte]*connection
}

// 只记录固定分类，禁止把 Bot Token、请求或原始错误写入日志。
func readFailure(err error) string {
	switch {
	case errors.Is(err, errChannelChanged):
		return "channel_changed"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case tgerr.Is(err, "CHANNEL_PRIVATE", "CHAT_ADMIN_REQUIRED"):
		return "channel_access"
	case tgerr.Is(err, "CHANNEL_INVALID", "PEER_ID_INVALID"):
		return "channel_reference"
	case tgerr.Is(err, "BOT_METHOD_INVALID"):
		return "bot_method"
	case tgerr.Is(err, "MESSAGE_ID_INVALID", "MSG_ID_INVALID"):
		return "message_reference"
	case tgerr.IsCode(err, 420, 429):
		return "rate_limit"
	case tgerr.IsCode(err, 401):
		return "authorization"
	}
	var network net.Error
	if errors.As(err, &network) {
		return "network"
	}
	if _, ok := tgerr.As(err); ok {
		return "rpc"
	}
	return "other"
}

// 只在分配和归还会话时持锁。同一会话独占，过期清理和容量淘汰都只处理空闲项。
func (s *reader) tryAcquire(token string) *connection {
	key := sha256.Sum256([]byte(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	active := 0
	var oldestKey [32]byte
	var oldest *connection
	for k, c := range s.sessions {
		switch {
		case c.busy:
			active++
		case now.Sub(c.used) > 6*time.Hour:
			delete(s.sessions, k)
		case oldest == nil || c.used.Before(oldest.used):
			oldestKey, oldest = k, c
		}
	}
	c := s.sessions[key]
	if active >= maxActiveSessions || (c != nil && c.busy) {
		return nil
	}
	if c == nil {
		if s.sessions == nil {
			s.sessions = make(map[[32]byte]*connection)
		}
		if len(s.sessions) >= maxSessions {
			delete(s.sessions, oldestKey)
		}
		c = &connection{}
		s.sessions[key] = c
	}
	c.busy = true
	return c
}

func (s *reader) release(c *connection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.used = time.Now()
	c.busy = false
}

func (s *reader) read(ctx context.Context, q query) ([]metric, error) {
	c := s.tryAcquire(q.Token)
	if c == nil {
		return nil, errors.New("busy")
	}
	defer s.release(c)
	client := telegram.NewClient(s.appID, s.appHash, telegram.Options{NoUpdates: true, SessionStorage: &c.storage})
	var rows []metric
	stage := "connect"
	err := client.Run(ctx, func(ctx context.Context) error {
		stage = "identity"
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return err
		}
		if !status.Authorized {
			stage = "authorize"
			if _, err := client.Auth().Bot(ctx, q.Token); err != nil {
				return err
			}
		}
		// 公开频道使用这个 Bot 解析出的频道引用，私密频道使用已核验的数字 ID。
		channel := -q.ChatID - 1000000000000
		input := &tg.InputChannel{ChannelID: channel}
		if q.Username != "" {
			stage = "resolve"
			resolved, err := client.API().ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: q.Username})
			if err != nil {
				return err
			}
			input, err = verifiedChannel(channel, resolved)
			if err != nil {
				return err
			}
		}
		req := &tg.ChannelsGetMessagesRequest{Channel: input}
		for _, id := range q.IDs {
			req.ID = append(req.ID, &tg.InputMessageID{ID: id})
		}
		stage = "posts"
		result, err := client.API().ChannelsGetMessages(ctx, req)
		if err != nil {
			return err
		}
		if data, ok := result.AsModified(); ok {
			rows = metrics(channel, q.IDs, data.GetMessages())
			if len(rows) == 0 {
				log.Print("channel-metrics stage=posts reason=no_counters")
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("channel-metrics stage=%s reason=%s", stage, readFailure(err))
	}
	return rows, err
}

func (s *reader) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q query
	if r.Method != "POST" || r.URL.Path != "/posts" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil || q.ChatID >= -1000000000000 || q.ChatID < -1997852516352 || len(q.IDs) < 1 || len(q.IDs) > 100 || len(q.Token) > 160 || !strings.Contains(q.Token, ":") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if q.Username != "" && !publicUsername.MatchString(q.Username) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	for _, id := range q.IDs {
		if id <= 0 || id > 2147483647 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rows, err := s.read(ctx, q)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows)
}

func main() {
	id, err := strconv.Atoi(os.Getenv("TELEGRAM_API_ID"))
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	runtime := os.Getenv("RUNTIME_DIRECTORY")
	if err != nil || id <= 0 || !filepath.IsAbs(dir) || !filepath.IsAbs(runtime) {
		log.Fatal("缺少频道统计配置")
	}
	secret, err := os.ReadFile(filepath.Join(dir, "telegram-api-hash"))
	if err != nil || len(strings.TrimSpace(string(secret))) != 32 {
		log.Fatal("频道统计凭据不可用")
	}
	socket := filepath.Join(runtime, "stats.sock")
	if fi, err := os.Lstat(socket); err == nil && fi.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(socket)
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		log.Fatal("无法监听统计套接字")
	}
	defer listener.Close()
	server := http.Server{Handler: &reader{appID: id, appHash: strings.TrimSpace(string(secret))}, ReadTimeout: 3 * time.Second, WriteTimeout: 18 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	if server.Serve(listener) != nil {
		log.Fatal("统计服务退出")
	}
}
