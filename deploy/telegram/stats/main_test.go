package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestVerifiedChannel(t *testing.T) {
	channel := &tg.Channel{ID: 34, Broadcast: true}
	channel.SetAccessHash(239)
	result := &tg.ContactsResolvedPeer{Peer: &tg.PeerChannel{ChannelID: 34}, Chats: []tg.ChatClass{channel}}
	input, err := verifiedChannel(34, result)
	if err != nil || input.ChannelID != 34 || input.AccessHash != 239 {
		t.Fatal("无法使用匹配频道的引用")
	}
	for _, peer := range []tg.PeerClass{&tg.PeerChannel{ChannelID: 35}, &tg.PeerUser{UserID: 34}, nil} {
		result.Peer = peer
		if _, err := verifiedChannel(34, result); err != errChannelChanged {
			t.Fatal("不可接受已转让的用户名")
		}
	}
	result.Peer = &tg.PeerChannel{ChannelID: 34}
	for _, ch := range []*tg.Channel{{ID: 35, Broadcast: true}, {ID: 34}, {ID: 34, Broadcast: true, Min: true}, {ID: 34, Broadcast: true}} {
		if ch.ID != 34 || ch.Min || !ch.Broadcast {
			ch.SetAccessHash(239)
		}
		result.Chats = []tg.ChatClass{ch}
		if _, err := verifiedChannel(34, result); err != errChannelChanged {
			t.Fatal("不能使用不匹配或不完整的频道")
		}
	}
}

func TestChannelMetrics(t *testing.T) {
	post := func(id int) *tg.Message {
		return &tg.Message{ID: id, PeerID: &tg.PeerChannel{ChannelID: 810}, Post: true}
	}
	empty := post(1)
	zero := post(2)
	zero.SetViews(0)
	zero.SetForwards(0)
	withStats := post(3)
	withStats.SetViews(73)
	withStats.SetForwards(4)
	withStats.SetReplies(tg.MessageReplies{Comments: true, Replies: 3})
	withStats.SetReactions(tg.MessageReactions{Results: []tg.ReactionCount{{Count: 2}, {Count: 1}}})
	wrongChannel := post(4)
	wrongChannel.PeerID = &tg.PeerChannel{ChannelID: 811}
	wrongChannel.SetViews(25)
	reply := post(5)
	reply.Post = false
	reply.SetViews(9)
	unwanted := post(6)
	unwanted.SetViews(19)
	rows := metrics(810, []int{1, 2, 3, 4, 5}, []tg.MessageClass{&tg.MessageEmpty{ID: 1}, empty, zero, withStats, wrongChannel, reply, unwanted, withStats})
	if len(rows) != 2 || rows[0].ID != 2 || rows[0].Views != 0 || rows[0].Comments != nil || rows[0].Reactions != nil {
		t.Fatal("缺失值、真实零值或过滤不正确")
	}
	m := rows[1]
	if m.ID != 3 || m.Views != 73 || *m.Forwards != 4 || *m.Comments != 3 || *m.Reactions != 3 {
		t.Fatal("主帖计数不正确")
	}
}

func TestReaderConcurrentSessions(t *testing.T) {
	s := new(reader)
	first := s.tryAcquire("first")
	if first == nil || s.tryAcquire("first") != nil {
		t.Fatal("同一会话只能被一个请求占用")
	}
	results := make(chan *connection, 8)
	for i := range cap(results) {
		go func() { results <- s.tryAcquire(strconv.Itoa(i)) }()
	}
	active := 1
	for range cap(results) {
		if c := <-results; c != nil {
			active++
			defer s.release(c)
		}
	}
	if active != 4 {
		t.Fatalf("并发会话数为 %d，期望 4", active)
	}
	s.release(first)
	if s.tryAcquire("first") != first {
		t.Fatal("归还后应复用原会话")
	}
}

func TestReaderEvictsOldestIdleSession(t *testing.T) {
	s := new(reader)
	busy := s.tryAcquire("busy")
	old := s.tryAcquire("old")
	s.release(old)
	old.used = time.Now().Add(-time.Hour)
	for i := 2; i < maxSessions; i++ {
		s.release(s.tryAcquire(strconv.Itoa(i)))
	}
	if s.tryAcquire("new") == nil || len(s.sessions) != maxSessions {
		t.Fatal("缓存已满时仍应允许新的会话进入且不超过容量")
	}
	if s.tryAcquire("busy") != nil {
		t.Fatal("过期清理和容量淘汰都不能移除使用中的会话")
	}
	s.release(busy)
	if c := s.tryAcquire("old"); c == nil || c == old {
		t.Fatal("应淘汰最久未使用的空闲会话")
	}
}

func TestReaderValidatesRequests(t *testing.T) {
	s := new(reader)
	for _, body := range []string{`{}`, `{"Token":"3:test","ChatID":-10,"IDs":[3]}`, `{"Token":"3:test","ChatID":-1001234567890,"IDs":[0]}`, `{"Token":"3:test","ChatID":-1001234567890,"IDs":[2` + strings.Repeat(",2", 100) + "]}"} {
		res := httptest.NewRecorder()
		s.ServeHTTP(res, httptest.NewRequest("POST", "/posts", strings.NewReader(body)))
		if res.Code != http.StatusBadRequest || res.Body.Len() != 0 {
			t.Fatal("无效请求必须直接拒绝")
		}
	}
}
