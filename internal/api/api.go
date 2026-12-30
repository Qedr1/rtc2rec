package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Qedr1/rtc2rec/internal/app"
	"github.com/rs/zerolog"
)

func Init() {
	var cfg struct {
		Mod struct {
			Listen     string `yaml:"listen"`
			Username   string `yaml:"username"`
			Password   string `yaml:"password"`
			BasePath   string `yaml:"base_path"`
			StaticDir  string `yaml:"static_dir"`
			Origin     string `yaml:"origin"`
			TLSListen  string `yaml:"tls_listen"`
			TLSCert    string `yaml:"tls_cert"`
			TLSKey     string `yaml:"tls_key"`
			UnixListen string `yaml:"unix_listen"`

			AllowPaths []string `yaml:"allow_paths"`
		} `yaml:"api"`
	}

	// default config
	cfg.Mod.Listen = ":1984"

	// load config from YAML
	app.LoadConfig(&cfg)

	if cfg.Mod.Listen == "" && cfg.Mod.UnixListen == "" && cfg.Mod.TLSListen == "" {
		return
	}

	allowPaths = cfg.Mod.AllowPaths
	basePath = cfg.Mod.BasePath
	log = app.GetLogger("api")

	initStatic(cfg.Mod.StaticDir)

	HandleFunc("api", apiHandler)
	HandleFunc("api/config", configHandler)
	HandleFunc("api/exit", exitHandler)
	HandleFunc("api/restart", restartHandler)
	HandleFunc("api/log", logHandler)

	Handler = middlewareLog(http.DefaultServeMux)

	if cfg.Mod.Username != "" {
		Handler = middlewareAuth(cfg.Mod.Username, cfg.Mod.Password, Handler)
	}

	if cfg.Mod.Origin == "*" {
		Handler = middlewareCORS(Handler)
	}

	if cfg.Mod.Listen != "" {
		_, port, _ := net.SplitHostPort(cfg.Mod.Listen)
		Port, _ = strconv.Atoi(port)
		go listen("tcp", cfg.Mod.Listen)
	}

	if cfg.Mod.UnixListen != "" {
		_ = syscall.Unlink(cfg.Mod.UnixListen)
		go listen("unix", cfg.Mod.UnixListen)
	}

	// Initialize the HTTPS server
	if cfg.Mod.TLSListen != "" && cfg.Mod.TLSCert != "" && cfg.Mod.TLSKey != "" {
		go tlsListen("tcp", cfg.Mod.TLSListen, cfg.Mod.TLSCert, cfg.Mod.TLSKey)
	}
}

func listen(network, address string) {
	ln, err := net.Listen(network, address)
	if err != nil {
		log.Error().Err(err).Msg("[api] listen")
		return
	}

	log.Info().Str("addr", address).Msg("[api] listen")

	server := http.Server{
		Handler:           Handler,
		ReadHeaderTimeout: 5 * time.Second, // Example: Set to 5 seconds
	}
	if err = server.Serve(ln); err != nil {
		log.Fatal().Err(err).Msg("[api] serve")
	}
}

func tlsListen(network, address, certFile, keyFile string) {
	var cert tls.Certificate
	var err error
	if strings.IndexByte(certFile, '\n') < 0 && strings.IndexByte(keyFile, '\n') < 0 {
		// check if file path
		cert, err = tls.LoadX509KeyPair(certFile, keyFile)
	} else {
		// if text file content
		cert, err = tls.X509KeyPair([]byte(certFile), []byte(keyFile))
	}
	if err != nil {
		log.Error().Err(err).Caller().Send()
		return
	}

	ln, err := net.Listen(network, address)
	if err != nil {
		log.Error().Err(err).Msg("[api] tls listen")
		return
	}

	log.Info().Str("addr", address).Msg("[api] tls listen")

	server := &http.Server{
		Handler:           Handler,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}},
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err = server.ServeTLS(ln, "", ""); err != nil {
		log.Fatal().Err(err).Msg("[api] tls serve")
	}
}

var Port int

const (
	MimeJSON = "application/json"
	MimeText = "text/plain"
)

const authCookieName = "rtc2rec_session"

var Handler http.Handler

// HandleFunc handle pattern with relative path:
// - "api/streams" => "{basepath}/api/streams"
// - "/streams"    => "/streams"
func HandleFunc(pattern string, handler http.HandlerFunc) {
	if len(pattern) == 0 || pattern[0] != '/' {
		pattern = basePath + "/" + pattern
	}
	if allowPaths != nil && !slices.Contains(allowPaths, pattern) {
		log.Debug().Str("path", pattern).Msg("[api] ignore path not in allow_paths")
		return
	}
	log.Debug().Str("path", pattern).Msg("[api] register path")
	http.HandleFunc(pattern, handler)
}

func HandleFuncNoAuth(pattern string, handler http.HandlerFunc) {
	// TODO: rewrite to Go 1.22+
	// mux := http.NewServeMux()
	// mux.HandleFunc("GET /onvif/", ...)
	// private := http.NewServeMux()
	// mux.HandleFunc("GET /api", ...)
	// mux.Handle("/api/", middlewareAuth(private))
	noauthPrefixes = append(noauthPrefixes, pattern)
	HandleFunc(pattern, handler)
}

// ResponseJSON important always add Content-Type
// so go won't need to call http.DetectContentType
func ResponseJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", MimeJSON)
	_ = json.NewEncoder(w).Encode(v)
}

func ResponsePrettyJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", MimeJSON)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func Response(w http.ResponseWriter, body any, contentType string) {
	w.Header().Set("Content-Type", contentType)

	switch v := body.(type) {
	case []byte:
		_, _ = w.Write(v)
	case string:
		_, _ = w.Write([]byte(v))
	default:
		_, _ = fmt.Fprint(w, body)
	}
}

const StreamNotFound = "stream not found"

var allowPaths []string
var basePath string
var log zerolog.Logger

func middlewareLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event := log.Debug()
		if isUserNavigation(r) || isButtonAction(r) {
			event = log.Info()
		}
		event.
			Str("client_ip", clientIP(r)).
			Str("user", RequestUser(r)).
			Str("method", r.Method).
			Str("path", SafeRequestURI(r)).
			Msg("web request")
		next.ServeHTTP(w, r)
	})
}

func isUserNavigation(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	if basePath != "" {
		path = strings.TrimPrefix(path, basePath)
	}
	return path == "" || path == "/" || strings.HasSuffix(path, ".html") ||
		strings.Contains(r.Header.Get("Accept"), "text/html")
}

func isButtonAction(r *http.Request) bool {
	return r.Method == http.MethodPost || r.Method == http.MethodPut ||
		r.Method == http.MethodPatch || r.Method == http.MethodDelete
}

func SafeRequestURI(r *http.Request) string {
	u := *r.URL
	query := u.Query()
	for key, values := range query {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "pass") || strings.Contains(lower, "token") ||
			strings.Contains(lower, "secret") || lower == "auth" ||
			(key == "src" && strings.Contains(strings.Join(values, ""), "@")) {
			query.Set(key, "[redacted]")
		}
	}
	u.RawQuery = query.Encode()
	return u.RequestURI()
}

func ClientIP(r *http.Request) string { return clientIP(r) }

type userContextKey struct{}

func RequestUser(r *http.Request) string {
	if user, ok := r.Context().Value(userContextKey{}).(string); ok && user != "" {
		return user
	}
	return ""
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

var noauthPrefixes []string

type adminKey struct{}

func middlewareAuth(username, password string, next http.Handler) http.Handler {
	// We use ConstantTimeCompare and Sum256 to prevent an attacker from guessing the password length.
	// https://github.com/AlexxIT/go2rtc/pull/2693
	credentials := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	wantAuthHash := sha256.Sum256([]byte("Basic " + credentials))
	session := make([]byte, 32)
	if _, err := rand.Read(session); err != nil {
		panic(err)
	}
	sessionToken := base64.RawURLEncoding.EncodeToString(session)
	cookiePath := basePath
	if cookiePath == "" {
		cookiePath = "/"
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, prefix := range noauthPrefixes {
			if strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}
		}

		// A session cookie lets browsers reuse one successful Basic Auth login for
		// static pages, API calls and all WebSocket handshakes on this origin.
		cookie, cookieErr := r.Cookie(authCookieName)
		cookieValid := cookieErr == nil && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(sessionToken)) == 1
		providedUser, _, _ := r.BasicAuth()
		gotAuthHash := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		basicValid := subtle.ConstantTimeCompare(gotAuthHash[:], wantAuthHash[:]) == 1
		if cookieValid || basicValid {
			if basicValid && !cookieValid {
				http.SetCookie(w, &http.Cookie{
					Name:     authCookieName,
					Value:    sessionToken,
					Path:     cookiePath,
					MaxAge:   8 * 60 * 60,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Secure:   r.TLS != nil,
				})
			}
			if basicValid && !cookieValid {
				log.Info().Str("client_ip", clientIP(r)).Str("user", username).Bool("authenticated", true).Msg("web authentication")
			}
			if username == "admin" {
				r = r.WithContext(context.WithValue(r.Context(), adminKey{}, true))
			}
			r = r.WithContext(context.WithValue(r.Context(), userContextKey{}, username))
		} else {
			log.Debug().Str("client_ip", clientIP(r)).Str("user", providedUser).Bool("authenticated", false).Msg("web authentication")
			w.Header().Set("Www-Authenticate", `Basic realm="rtc2rec"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func middlewareCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		next.ServeHTTP(w, r)
	})
}

var mu sync.Mutex

func apiHandler(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	app.Info["host"] = r.Host
	mu.Unlock()

	ResponseJSON(w, app.Info)
}

func exitHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	s := r.URL.Query().Get("code")
	code, err := strconv.Atoi(s)

	// https://pubs.opengroup.org/onlinepubs/9699919799/utilities/V3_chap02.html#tag_18_08_02
	if err != nil || code < 0 || code > 125 {
		http.Error(w, "Code must be in the range [0, 125]", http.StatusBadRequest)
		return
	}

	app.Shutdown()
	os.Exit(code)
}

func restartHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	path, err := os.Executable()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	log.Debug().Msgf("[api] restart %s", path)

	go func() {
		app.Shutdown()
		if err := syscall.Exec(path, os.Args, os.Environ()); err != nil {
			log.Error().Err(err).Msg("[api] restart failed")
		}
	}()
}

func logHandler(w http.ResponseWriter, r *http.Request) {
	if r.Context().Value(adminKey{}) != true {
		http.Error(w, "Admin login required", http.StatusForbidden)
		return
	}

	switch r.Method {
	case "GET":
		// Send current state of the log file immediately
		w.Header().Set("Content-Type", "application/jsonlines")
		_, _ = app.MemoryLog.WriteTo(w)
	case "HEAD":
		w.WriteHeader(http.StatusNoContent)
	case "DELETE":
		app.MemoryLog.Reset()
		Response(w, "OK", "text/plain")
	default:
		http.Error(w, "Method not allowed", http.StatusBadRequest)
	}
}

type Source struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Info     string `json:"info,omitempty"`
	URL      string `json:"url,omitempty"`
	Location string `json:"location,omitempty"`
}

func ResponseSources(w http.ResponseWriter, sources []*Source) {
	if len(sources) == 0 {
		http.Error(w, "no sources", http.StatusNotFound)
		return
	}

	var response = struct {
		Sources []*Source `json:"sources"`
	}{
		Sources: sources,
	}
	ResponseJSON(w, response)
}

func Error(w http.ResponseWriter, err error) {
	log.Error().Err(err).Caller(1).Send()

	http.Error(w, err.Error(), http.StatusInsufficientStorage)
}
