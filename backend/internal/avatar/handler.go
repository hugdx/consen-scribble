package avatar

import (
	"errors"
	"net/http"
	"strconv"

	"consen-scribble/internal/settings"
)

// maxEmail is the longest e-mail the handler looks up (RFC 5321 limit).
const maxEmail = 320

// Handler answers GET Path?email=<e>&size=<n>: 200 with the image, or 404
// when avatars are off, the provider is initials, the e-mail is empty, there
// is no avatar or anything failed. Off and initials answer before the cache
// is touched.
func Handler(prefs func() settings.Avatars, c *Cache) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		email := q.Get("email")
		if len(email) > maxEmail {
			http.NotFound(w, r)
			return
		}
		size, _ := strconv.Atoi(q.Get("size"))
		src, ok := SourceURL(prefs(), email, size)
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, ct, err := c.Get(r.Context(), src)
		if err != nil {
			if !errors.Is(err, ErrNoAvatar) {
				http.Error(w, "avatar unavailable", http.StatusNotFound)
				return
			}
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", ct)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}

// Middleware routes Path to h and everything else to the next handler. It
// has the shape of Wails' assetserver.Middleware.
func Middleware(h http.Handler) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == Path {
				h.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
