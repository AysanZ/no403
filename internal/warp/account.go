// Package warp chains Cloudflare WARP (WireGuard) behind an existing proxy, entirely in userspace,
// so services see a Cloudflare IP instead of a flagged datacenter IP.
package warp

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/curve25519"
)

// Account is a free WARP device registration. Stored in ~/.config/rahyab/warp.json (mode 0600).
type Account struct {
	PrivateKey string `json:"private_key"` // base64
	PeerKey    string `json:"peer_public_key"`
	Endpoint   string `json:"endpoint"` // host:port
	AddrV4     string `json:"address_v4"`
	AddrV6     string `json:"address_v6"`
	ID         string `json:"id"`
	Token      string `json:"token"`
}

const (
	apiBase = "https://api.cloudflareclient.com/v0a1922"
	// Cloudflare's public WARP peer key and anycast endpoint, used if the API omits them.
	defaultPeer     = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	defaultEndpoint = "162.159.192.1:2408"
)

func accountPath() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "rahyab", "warp.json")
}

// LoadOrRegister reuses a saved account or registers a new one. `client` lets registration go through a proxy.
func LoadOrRegister(client *http.Client) (*Account, bool, error) {
	if b, err := os.ReadFile(accountPath()); err == nil {
		var a Account
		if json.Unmarshal(b, &a) == nil && a.PrivateKey != "" {
			return &a, false, nil
		}
	}
	a, err := register(client)
	if err != nil {
		return nil, false, err
	}
	if err := os.MkdirAll(filepath.Dir(accountPath()), 0o700); err != nil {
		return nil, false, err
	}
	b, _ := json.MarshalIndent(a, "", "  ")
	return a, true, os.WriteFile(accountPath(), b, 0o600)
}

func register(client *http.Client) (*Account, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return nil, err
	}
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{
		"key":        base64.StdEncoding.EncodeToString(pub),
		"install_id": "",
		"fcm_token":  "",
		"tos":        time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"type":       "Android",
		"locale":     "en_US",
	})
	req, _ := http.NewRequest("POST", apiBase+"/reg", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("User-Agent", "okhttp/3.12.1")
	req.Header.Set("CF-Client-Version", "a-6.3-1922")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("WARP registration: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("WARP registration: HTTP %d: %.200s", res.StatusCode, raw)
	}
	var v struct {
		ID     string `json:"id"`
		Token  string `json:"token"`
		Config struct {
			Peers []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					V4   string `json:"v4"`
					Host string `json:"host"`
				} `json:"endpoint"`
			} `json:"peers"`
			Interface struct {
				Addresses struct {
					V4 string `json:"v4"`
					V6 string `json:"v6"`
				} `json:"addresses"`
			} `json:"interface"`
		} `json:"config"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("WARP registration: bad response: %w", err)
	}
	a := &Account{
		PrivateKey: base64.StdEncoding.EncodeToString(priv[:]),
		PeerKey:    defaultPeer,
		Endpoint:   defaultEndpoint,
		AddrV4:     v.Config.Interface.Addresses.V4,
		AddrV6:     v.Config.Interface.Addresses.V6,
		ID:         v.ID,
		Token:      v.Token,
	}
	if len(v.Config.Peers) > 0 && v.Config.Peers[0].PublicKey != "" {
		a.PeerKey = v.Config.Peers[0].PublicKey
	}
	if a.AddrV4 == "" {
		return nil, fmt.Errorf("WARP registration: no address in response")
	}
	return a, nil
}

func b64ToHex(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return "", fmt.Errorf("bad key")
	}
	return hex.EncodeToString(b), nil
}
