package service

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/nacl/box"
)

var tokenPattern = regexp.MustCompile("^([1-9][0-9]{0,19}):[A-Za-z0-9_-]{20,128}$")
var errToken = errors.New("Token 格式不正确，请重新粘贴 BotFather 提供的完整 Token")

func keyPath() (string, error) {
	if path := os.Getenv("VAULTDASH_BOT_KEY_FILE"); path != "" {
		return path, nil
	}
	if dir := os.Getenv("STATE_DIRECTORY"); dir != "" {
		return filepath.Join(strings.Split(dir, ":")[0], "tgbot.key"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vaultdash", "tgbot.key"), nil
}

func loadKey(path string, allowCreate bool) (*[32]byte, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && allowCreate {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		_, secret, err := box.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, writeErr := f.Write(secret[:])
		closeErr := f.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return nil, err
		}
		return secret, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) != 32 {
		return nil, errors.New("invalid Telegram bot key file")
	}
	return (*[32]byte)(raw), nil
}

func (s *TgBotService) GetTgBotPublicKey() string {
	var public [32]byte
	curve25519.ScalarBaseMult(&public, s.key)
	return base64.StdEncoding.EncodeToString(public[:])
}

// Saving a token never depends on a Telegram request.
func (s *TgBotService) parseToken(encoded string) (string, []byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", nil, errToken
	}
	id, raw, err := s.openToken(data)
	clear(raw)
	return id, data, err
}

func (s *TgBotService) openToken(data []byte) (string, []byte, error) {
	if len(data) < 32+24+box.Overhead {
		return "", nil, errToken
	}
	ephemeral, nonce := (*[32]byte)(data[:32]), (*[24]byte)(data[32:56])
	if _, err := curve25519.X25519(s.key[:], ephemeral[:]); err != nil {
		return "", nil, errToken
	}
	raw, ok := box.Open(nil, data[56:], nonce, ephemeral, s.key)
	if !ok {
		return "", nil, errToken
	}
	parts := tokenPattern.FindSubmatch(raw)
	if parts == nil {
		clear(raw)
		return "", nil, errToken
	}
	return string(parts[1]), raw, nil
}
