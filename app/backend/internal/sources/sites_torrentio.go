package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// torrentioBase strips a trailing /manifest.json (and trailing slashes) so a
// user can paste their full Torrentio manifest.json URL directly.
func torrentioBase(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	b = strings.TrimSuffix(b, "/manifest.json")
	return strings.TrimRight(b, "/")
}

func (c *Client) torrentioSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if q.feed {
		return nil, nil
	}
	imdb := strings.TrimSpace(q.IMDb)
	if imdb == "" {
		return nil, nil
	}
	if !strings.HasPrefix(imdb, "tt") {
		imdb = "tt" + imdb
	}
	b := torrentioBase(base)
	endpoint := b + "/stream/movie/" + url.PathEscape(imdb) + ".json"
	if q.TV {
		season := q.Season
		if season <= 0 {
			season = 1
		}
		ep := strings.TrimSpace(q.Episode)
		if ep == "" {
			ep = "1"
		}
		endpoint = fmt.Sprintf("%s/stream/series/%s:%d:%s.json", b, url.PathEscape(imdb), season, url.PathEscape(ep))
	}
	raw, err := c.send(ctx, http.MethodGet, endpoint, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseTorrentio(raw, imdb)
}

func (c *Client) torrentioTest(ctx context.Context) (int, error) {
	b := torrentioBase(c.cfg.URL)
	raw, err := c.send(ctx, http.MethodGet, b+"/manifest.json", nil, nil)
	if err != nil {
		return 0, err
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || m.ID == "" {
		return 0, &Error{Kind: KindBroken, Msg: "Torrentio manifest.json did not return a valid Stremio manifest"}
	}
	return 1, nil
}

var (
	torrentioSeedRe = regexp.MustCompile(`👤\s*(\d+)`)
	torrentioSizeRe = regexp.MustCompile(`💾\s*([0-9]+(?:\.[0-9]+)?)\s*(TB|TiB|GB|GiB|MB|MiB|KB|KiB|B)\b`)
	torrentioHashRe = regexp.MustCompile(`(?i)\b([0-9a-f]{40})\b`)
)

func parseTorrentio(raw []byte, imdb string) ([]Item, error) {
	var resp struct {
		Streams []struct {
			Name          string `json:"name"`
			Title         string `json:"title"`
			InfoHash      string `json:"infoHash"`
			URL           string `json:"url"`
			BehaviorHints struct {
				Filename string `json:"filename"`
			} `json:"behaviorHints"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "Torrentio returned unreadable JSON"}
	}
	now := time.Now().UTC()
	out := make([]Item, 0, len(resp.Streams))
	for _, s := range resp.Streams {
		hash := strings.ToLower(strings.TrimSpace(s.InfoHash))
		if hash == "" && s.URL != "" {
			if m := torrentioHashRe.FindStringSubmatch(s.URL); len(m) == 2 {
				hash = strings.ToLower(m[1])
			}
		}
		if hash == "" {
			continue
		}
		title := strings.TrimSpace(strings.SplitN(s.Title, "\n", 2)[0])
		if title == "" && s.BehaviorHints.Filename != "" {
			title = strings.TrimSpace(s.BehaviorHints.Filename)
		}
		if title == "" {
			continue
		}
		it := Item{
			Title:     title,
			GUID:      hash,
			Link:      "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(title),
			Protocol:  "torrent",
			InfoHash:  hash,
			IMDb:      imdb,
			Published: now,
		}
		if m := torrentioSeedRe.FindStringSubmatch(s.Title); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil {
				it.Seeders = intPtr(n)
			}
		}
		if m := torrentioSizeRe.FindStringSubmatch(s.Title); len(m) == 3 {
			if val, err := strconv.ParseFloat(m[1], 64); err == nil {
				var mult float64 = 1
				switch strings.ToUpper(m[2]) {
				case "KB", "KIB":
					mult = 1024
				case "MB", "MIB":
					mult = 1024 * 1024
				case "GB", "GIB":
					mult = 1024 * 1024 * 1024
				case "TB", "TIB":
					mult = 1024 * 1024 * 1024 * 1024
				}
				it.Size = int64(val * mult)
			}
		}
		out = append(out, it)
	}
	return out, nil
}
