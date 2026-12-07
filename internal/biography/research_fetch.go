// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shruggietech/insonic/internal/contracts"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

func validateResearchURL(source string) (*url.URL, error) {
	u, err := url.Parse(source)
	if !contracts.ValidTextLength(source, 1, 4096) || strings.IndexFunc(source, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 ||
		err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, contracts.Fail("invalid_request")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if !isResearchPublicIP(ip) {
			return nil, contracts.Fail("invalid_request")
		}
	} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.Contains(host, "%") {
		return nil, contracts.Fail("invalid_request")
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return nil, contracts.Fail("invalid_request")
		}
	}
	return u, nil
}

var researchPublicV6 = netip.MustParsePrefix("2000::/3")

// IsGlobalUnicast includes nonpublic allocations such as carrier-grade NAT.
// Exclude special-use ranges as well as private, loopback and link-local IPs.
var researchNonpublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func isResearchPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" ||
		ip.Is6() && !researchPublicV6.Contains(ip) {
		return false
	}
	for _, prefix := range researchNonpublic {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func researchSourceAddress(ctx context.Context, host string, resolve func(context.Context, string, string) ([]netip.Addr, error)) (netip.Addr, error) {
	var invalid netip.Addr
	if address, err := netip.ParseAddr(host); err == nil {
		if isResearchPublicIP(address) {
			return address.Unmap(), nil
		}
		return invalid, contracts.Fail("unavailable")
	}
	// An absolute DNS name avoids appending private search domains.
	addresses, err := resolve(ctx, "ip", strings.TrimSuffix(host, ".")+".")
	if err != nil || len(addresses) == 0 {
		return invalid, contracts.Fail("unavailable")
	}
	for _, address := range addresses {
		if !isResearchPublicIP(address) {
			return invalid, contracts.Fail("unavailable")
		}
	}
	return addresses[0].Unmap(), nil
}

func fetchResearchSource(ctx context.Context, source string, maxBytes int) (ResearchPage, error) {
	page := ResearchPage{}
	seen := map[string]bool{}
	for hop := 0; hop <= researchRedirects; hop++ {
		u, err := validateResearchURL(source)
		if err != nil || seen[u.String()] {
			return page, contracts.Fail("unavailable")
		}
		seen[u.String()] = true
		ip, err := researchSourceAddress(ctx, u.Hostname(), net.DefaultResolver.LookupNetIP)
		if err != nil {
			return page, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return page, contracts.Fail("unavailable")
		}
		request.Header.Set("Accept", "text/plain, text/html")
		request.Header.Set("Accept-Encoding", "identity")
		port := u.Port()
		if port == "" {
			port = "443"
		}
		// A fresh direct transport dials only the vetted address. HTTPS still
		// validates the certificate against the requested hostname.
		transport := &http.Transport{
			DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
			},
		}
		client := &http.Client{Transport: transport, CheckRedirect: rejectResearchRedirect}
		page.Requests++
		response, err := client.Do(request)
		if err != nil {
			return page, contracts.Fail("unavailable")
		}
		switch response.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			next, redirectErr := response.Location()
			response.Body.Close()
			if redirectErr != nil {
				return page, contracts.Fail("unavailable")
			}
			source = next.String()
		case http.StatusOK:
			return readResearchSourcePage(page, response, u, maxBytes)
		default:
			response.Body.Close()
			return page, contracts.Fail("unavailable")
		}
	}
	return page, contracts.Fail("unavailable")
}

func readResearchSourcePage(page ResearchPage, response *http.Response, u *url.URL, limit int) (ResearchPage, error) {
	defer response.Body.Close()
	contentType := response.Header.Get("Content-Type")
	kind, _, err := mime.ParseMediaType(contentType)
	encoding := strings.TrimSpace(response.Header.Get("Content-Encoding"))
	if err != nil || (kind != "text/html" && kind != "text/plain") ||
		(encoding != "" && !strings.EqualFold(encoding, "identity")) || response.ContentLength > int64(limit) {
		return page, contracts.Fail("unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)))
	page.Bytes = len(body)
	// A full bounded read with no content-length cannot prove it saw EOF.
	if err != nil || (len(body) == limit && response.ContentLength != int64(limit)) {
		return page, contracts.Fail("unavailable")
	}
	decoded, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return page, contracts.Fail("unavailable")
	}
	page.URL = u.String()
	page.Title = u.Hostname()
	if kind == "text/html" {
		title, text, err := researchHTMLText(decoded)
		if err != nil {
			return page, err
		}
		if title != "" {
			page.Title = title
		}
		page.Text = text
	} else {
		text, err := io.ReadAll(io.LimitReader(decoded, researchPageTextBytes+utf8.UTFMax))
		if err != nil {
			return page, contracts.Fail("unavailable")
		}
		page.Text = string(text)
	}
	page.Text = normalizeResearchText(page.Text)
	page.RetrievedAt = time.Now().UTC()
	return page, nil
}

func researchHTMLText(r io.Reader) (title, text string, err error) {
	tokens := html.NewTokenizer(r)
	tokens.SetMaxBuf(researchPageBytes)
	var body, titleWords strings.Builder
	inTitle, skip := false, ""
	for body.Len() < researchPageTextBytes {
		switch tokens.Next() {
		case html.ErrorToken:
			if tokens.Err() != io.EOF {
				return "", "", contracts.Fail("unavailable")
			}
			return truncateResearchUTF8(normalizeResearchText(titleWords.String()), 512), body.String(), nil
		case html.StartTagToken:
			name, _ := tokens.TagName()
			if skip == "" {
				switch string(name) {
				case "script", "style", "noscript", "template":
					skip = string(name)
				case "title":
					inTitle = true
				default:
					if researchBlockTag(string(name)) {
						body.WriteByte(' ')
					}
				}
			}
		case html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			if skip == "" && researchBlockTag(string(name)) {
				body.WriteByte(' ')
			}
		case html.EndTagToken:
			name, _ := tokens.TagName()
			if string(name) == skip {
				skip = ""
			}
			if string(name) == "title" {
				inTitle = false
			}
			if skip == "" && researchBlockTag(string(name)) {
				body.WriteByte(' ')
			}
		case html.TextToken:
			if skip == "" {
				words := string(tokens.Text())
				if inTitle {
					titleWords.WriteString(truncateResearchUTF8(words, max(0, 512-titleWords.Len())))
				} else {
					body.WriteString(truncateResearchUTF8(words, researchPageTextBytes-body.Len()))
				}
			}
		}
	}
	return truncateResearchUTF8(normalizeResearchText(titleWords.String()), 512), body.String(), nil
}

func researchBlockTag(name string) bool {
	switch name {
	case "address", "article", "blockquote", "br", "caption", "dd", "div", "dl", "dt", "figcaption", "figure",
		"footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "li", "main", "nav",
		"ol", "p", "pre", "section", "table", "td", "th", "tr", "ul":
		return true
	default:
		return false
	}
}

func normalizeResearchText(value string) string {
	return truncateResearchUTF8(strings.Join(strings.Fields(value), " "), researchPageTextBytes)
}

func truncateResearchUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for limit > 0 && !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit]
}
