package homelab

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxBody caps what one source may hand back. The largest answer today is the
// CrowdSec decision list (a few KB); a source that suddenly sends megabytes is
// broken or not the source we think it is, and must not fill this process.
const maxBody = 8 << 20

// StatusError is a source that answered, but not with 200. It names the source
// and the status only: never a header, a URL query or a body, so a key sent in
// a header can never travel into a log line or an API error.
type StatusError struct {
	Source string
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered HTTP %d", e.Source, e.Status)
}

// fetcher is the one HTTP client every source shares: one timeout, one size cap,
// one idle pool. Sources hold it rather than building their own so a slow
// dependency cannot pile up connections per page view.
type fetcher struct {
	client *http.Client
}

func newFetcher(timeout time.Duration) *fetcher {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 4
	transport.ResponseHeaderTimeout = timeout
	return &fetcher{client: &http.Client{Timeout: timeout, Transport: transport}}
}

// get reads one URL. header carries a source's credential; it is set on the
// request and never formatted anywhere.
func (f *fetcher) get(ctx context.Context, source, rawURL string, header http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid URL", source)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json, text/plain;q=0.9")
	req.Header.Set("User-Agent", "dozzle-homelab")

	resp, err := f.client.Do(req)
	if err != nil {
		// http.Client already strips any userinfo password from the URL it quotes.
		return nil, fmt.Errorf("%s unreachable: %w", source, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, &StatusError{Source: source, Status: resp.StatusCode}
	}
	return readCapped(source, resp.Body)
}

// read fetches name under base, which is either an http(s) URL or a directory
// mounted into the container. Glance's collector writes plain files, and a
// read-only bind mount reaches them without opening any network path.
func (f *fetcher) read(ctx context.Context, source, base, name string) ([]byte, error) {
	if isHTTP(base) {
		return f.get(ctx, source, strings.TrimRight(base, "/")+"/"+name, nil)
	}
	file, err := os.Open(filepath.Join(base, name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s: %s not found", source, name)
		}
		return nil, fmt.Errorf("%s: cannot read %s", source, name)
	}
	defer file.Close()
	return readCapped(source, file)
}

func readCapped(source string, r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s: reading the answer failed: %w", source, err)
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("%s: answer larger than %d bytes", source, maxBody)
	}
	return body, nil
}

func isHTTP(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}
