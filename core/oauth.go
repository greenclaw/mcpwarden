package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

const callbackAddr = "127.0.0.1:33418" // ponytail: fixed port, registered via DCR; pick a free one if it collides

// stored is what token.json holds: the DCR client plus the latest token,
// enough to refresh after a restart without re-registering.
type stored struct {
	ClientID     string        `json:"client_id"`
	ClientSecret string        `json:"client_secret,omitempty"`
	AuthURL      string        `json:"auth_url"`
	TokenURL     string        `json:"token_url"`
	Scopes       []string      `json:"scopes"`
	Token        *oauth2.Token `json:"token"`
}

// persistTS hands out the stored token and refreshes it when expired. Refresh
// runs under flock on token.json.lock after re-reading token.json, so a second
// guard process (serve + CLI) adopts a token the other one just rotated
// instead of burning the refresh token and forcing a new browser login.
type persistTS struct {
	mu   sync.Mutex
	ctx  context.Context
	cfg  *oauth2.Config
	st   stored
	path string
}

func (p *persistTS) Token() (*oauth2.Token, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.st.Token.Valid() {
		return p.st.Token, nil
	}
	lf, err := os.OpenFile(p.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
	if disk, err := loadStored(p.path); err == nil && disk.ClientID == p.st.ClientID && disk.Token.Valid() {
		p.st.Token = disk.Token // another process refreshed already
		return disk.Token, nil
	}
	t, err := p.cfg.TokenSource(p.ctx, p.st.Token).Token() // refreshes: token is expired
	if err != nil {
		return nil, err
	}
	p.st.Token = t
	if err := writeJSON0600(p.path, p.st); err != nil {
		fmt.Fprintln(os.Stderr, "mcpwarden: cannot save token:", err)
	}
	return t, nil
}

func newPersistTS(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token, path string) *persistTS {
	return &persistTS{ctx: ctx, cfg: cfg, path: path, st: stored{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
		AuthURL: cfg.Endpoint.AuthURL, TokenURL: cfg.Endpoint.TokenURL, Scopes: cfg.Scopes, Token: tok,
	}}
}

// NewOAuthHandler builds the SDK handler with DCR, PKCE (SDK), a loopback
// callback and token.json persistence (ours).
func NewOAuthHandler(hc *http.Client, tokenPath string) (*auth.AuthorizationCodeHandler, error) {
	redirect := "http://" + callbackAddr + "/callback"
	cfg := &auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:              "mcpwarden",
				RedirectURIs:            []string{redirect},
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
				TokenEndpointAuthMethod: "none",
			},
		},
		AuthorizationCodeFetcher: browserFetcher,
		RequestRefreshToken:      true,
		Client:                   hc,
		NewTokenSource: func(ctx context.Context, c *oauth2.Config, t *oauth2.Token) (oauth2.TokenSource, error) {
			p := newPersistTS(ctx, c, t, tokenPath)
			return p, writeJSON0600(tokenPath, p.st) // fresh login: save now
		},
	}
	if st, err := loadStored(tokenPath); err == nil {
		c := &oauth2.Config{ClientID: st.ClientID, ClientSecret: st.ClientSecret, Scopes: st.Scopes,
			Endpoint: oauth2.Endpoint{AuthURL: st.AuthURL, TokenURL: st.TokenURL, AuthStyle: oauth2.AuthStyleInParams}}
		ctx := context.WithValue(context.Background(), oauth2.HTTPClient, hc)
		// SDK transport turns invalid_grant into a 401, which triggers a fresh Authorize.
		cfg.InitialTokenSource = newPersistTS(ctx, c, st.Token, tokenPath)
	}
	return auth.NewAuthorizationCodeHandler(cfg)
}

func loadStored(path string) (*stored, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var st stored
	if err := json.Unmarshal(b, &st); err != nil || st.Token == nil || st.ClientID == "" {
		return nil, errors.New("token.json unusable")
	}
	return &st, nil
}

// Interactive allows a browser login; only the explicit `login` command sets it, so
// background runs (Claude Code, the SessionStart check) never pop a login window.
var Interactive bool

// browserFetcher opens the authorization URL and waits for the loopback redirect.
func browserFetcher(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	if !Interactive {
		return nil, fmt.Errorf("not logged in or the login expired: run `mcpwarden -dir <dir> login`")
	}
	ln, err := net.Listen("tcp", callbackAddr)
	if err != nil {
		return nil, fmt.Errorf("callback listener: %w", err)
	}
	res := make(chan *auth.AuthorizationResult, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			fmt.Fprintln(os.Stderr, "mcpwarden: authorization refused:", e, q.Get("error_description"))
		}
		fmt.Fprintln(w, "mcpwarden: login finished, you can close this tab.")
		select {
		case res <- &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}:
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	fmt.Fprintln(os.Stderr, "mcpwarden: a browser window opened for the upstream login — sign in, pick the lowest agent role (read-only) if asked, then click Allow.")
	if err := exec.Command("open", args.URL).Start(); err != nil { // ponytail: macOS only; xdg-open elsewhere
		fmt.Fprintln(os.Stderr, "mcpwarden: open this URL manually:", args.URL)
	}
	select {
	case r := <-res:
		if r.Code == "" {
			return nil, errors.New("no authorization code in callback")
		}
		return r, nil
	case <-time.After(5 * time.Minute):
		return nil, errors.New("login timed out")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func writeJSON0600(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	// A fresh temp file is always 0600; os.WriteFile would keep an older file's mode.
	f, err := os.CreateTemp(filepath.Dir(path), ".token-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
