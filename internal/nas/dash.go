package nas

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type dashNode struct {
	name     xml.Name
	attrs    []xml.Attr
	text     string
	children []*dashNode
}

func readDASH(d *xml.Decoder, start xml.StartElement, depth int) (*dashNode, error) {
	if depth > 64 {
		return nil, errors.New("DASH nesting limit exceeded")
	}
	n := &dashNode{name: start.Name, attrs: start.Attr}
	for {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			c, e := readDASH(d, t, depth+1)
			if e != nil {
				return nil, e
			}
			n.children = append(n.children, c)
		case xml.CharData:
			n.text += string(t)
		case xml.EndElement:
			return n, nil
		}
	}
}
func cloneDASH(n *dashNode) *dashNode {
	v := &dashNode{name: n.name, attrs: append([]xml.Attr(nil), n.attrs...), text: n.text}
	for _, c := range n.children {
		v.children = append(v.children, cloneDASH(c))
	}
	return v
}
func writeDASH(e *xml.Encoder, n *dashNode) error {
	attrs := []xml.Attr{}
	for _, a := range n.attrs {
		if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" {
			continue
		}
		attrs = append(attrs, a)
	}
	start := xml.StartElement{Name: n.name, Attr: attrs}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	if n.text != "" {
		if err := e.EncodeToken(xml.CharData(n.text)); err != nil {
			return err
		}
	}
	for _, c := range n.children {
		if err := writeDASH(e, c); err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}

var dashToken = regexp.MustCompile(`\$(RepresentationID|Number|Bandwidth|Time)(%0[1-9][0-9]?d)?\$`)
var dashID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

func expandDASH(g mediaGrant, q url.Values) (mediaGrant, error) {
	matches := dashToken.FindAllStringSubmatch(g.dashTemplate, -1)
	if len(matches) == 0 {
		return g, errors.New("not a template capability")
	}
	values := map[string]string{}
	for _, m := range matches {
		key := m[1]
		value := q.Get(key)
		if !dashID.MatchString(value) {
			return g, errors.New("invalid DASH variable")
		}
		if key != "RepresentationID" {
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return g, errors.New("invalid DASH sequence")
			}
			if m[2] != "" {
				width, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(m[2], "%0"), "d"))
				value = fmt.Sprintf("%0*d", width, n)
			}
		}
		values[m[0]] = value
	}
	for key := range q {
		found := false
		for _, m := range matches {
			if m[1] == key {
				found = true
			}
		}
		if !found || len(q[key]) != 1 {
			return g, errors.New("unexpected DASH variable")
		}
	}
	raw := g.dashTemplate
	for token, value := range values {
		raw = strings.ReplaceAll(raw, token, value)
	}
	g.address = strings.ReplaceAll(raw, "$$", "$")
	g.dashTemplate = ""
	return g, nil
}
func (s *Server) dashAddress(u *user, parent mediaGrant, base *url.URL, raw string) (string, error) {
	reference, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	address := base.ResolveReference(reference)
	if strings.Contains(address.Host, "$") {
		return "", errors.New("DASH template cannot change media host")
	}
	if address.Scheme == "file" && (address.RawQuery != "" || address.Fragment != "") {
		return "", errors.New("local DASH template has an unexpected query")
	}
	g := parent
	g.address = address.String()
	g.backupURLs = nil
	origin, _ := url.Parse(parent.address)
	if !strings.EqualFold(address.Hostname(), origin.Hostname()) && !strings.HasSuffix(strings.ToLower(address.Hostname()), "."+strings.ToLower(origin.Hostname())) {
		g.headers = nil
	}
	matches := dashToken.FindAllStringSubmatch(g.address, -1)
	if len(matches) > 0 {
		g.dashTemplate = g.address
		// Validate the fixed source root; each expanded file is authorized again.
		check := g
		check.address = dashToken.ReplaceAllString(g.address, "0")
		if address.Scheme != "file" {
			if err = s.authorize(u, check); err != nil {
				return "", err
			}
		} else {
			allowed := false
			for _, root := range []string{u.dir + "/plugins/" + g.source, u.dir + "/uploads", u.dir + "/plugin-data/" + g.source + "/torrent/downloads"} {
				prefix := address.Path[:strings.Index(address.Path, "$")]
				if _, e := withinRoot(root, strings.TrimSuffix(prefix, "/")); e == nil {
					allowed = true
					break
				}
				if i := strings.LastIndex(prefix, "/"); i >= 0 {
					if _, e := withinRoot(root, prefix[:i]); e == nil {
						allowed = true
						break
					}
				}
			}
			if !allowed {
				return "", errors.New("DASH file template outside source root")
			}
		}
	} else if err = s.authorize(u, g); err != nil {
		return "", err
	}
	href, err := s.grant(u, g)
	if err != nil {
		return "", err
	}
	href = strings.TrimPrefix(href, "./media/")
	if len(matches) > 0 {
		parts := []string{}
		seen := map[string]bool{}
		for _, m := range matches {
			if !seen[m[1]] {
				seen[m[1]] = true
				parts = append(parts, m[1]+"="+m[0])
			}
		}
		href += "/segment?" + strings.Join(parts, "&")
	}
	return href, nil
}
func (s *Server) dashManifest(u *user, parent mediaGrant, base *url.URL, body []byte) (string, error) {
	d := xml.NewDecoder(bytes.NewReader(body))
	var root *dashNode
	for {
		token, err := d.Token()
		if err != nil {
			return "", err
		}
		if start, ok := token.(xml.StartElement); ok {
			if start.Name.Local != "MPD" {
				return "", errors.New("not a DASH manifest")
			}
			root, err = readDASH(d, start, 0)
			if err != nil {
				return "", err
			}
			break
		}
	}
	var visit func(*dashNode, *url.URL, map[string]*dashNode) error
	visit = func(n *dashNode, inheritedBase *url.URL, inherited map[string]*dashNode) error {
		current := inheritedBase
		defs := map[string]*dashNode{}
		for k, v := range inherited {
			defs[k] = v
		}
		for _, child := range n.children {
			if child.name.Local == "BaseURL" && strings.TrimSpace(child.text) != "" {
				parsed, err := url.Parse(strings.TrimSpace(child.text))
				if err != nil {
					return err
				}
				current = current.ResolveReference(parsed)
				break
			}
		}
		for _, child := range n.children {
			switch child.name.Local {
			case "SegmentTemplate", "SegmentList", "SegmentBase":
				defs[child.name.Local] = child
			}
		}
		children := []*dashNode{}
		for _, child := range n.children {
			switch child.name.Local {
			case "BaseURL", "SegmentTemplate", "SegmentList", "SegmentBase":
				continue
			case "Location":
				href, err := s.dashAddress(u, parent, current, child.text)
				if err != nil {
					return err
				}
				child.text = href
				children = append(children, child)
			default:
				if err := visit(child, current, defs); err != nil {
					return err
				}
				children = append(children, child)
			}
		}
		n.children = children
		if n.name.Local == "Representation" {
			baseCap, err := s.dashAddress(u, parent, current, "")
			if err != nil && len(defs) == 0 {
				return err
			}
			if err == nil {
				n.children = append(n.children, &dashNode{name: xml.Name{Space: n.name.Space, Local: "BaseURL"}, text: baseCap})
			}
			var rewrite func(*dashNode) error
			rewrite = func(node *dashNode) error {
				for i, a := range node.attrs {
					if a.Name.Local == "media" || a.Name.Local == "initialization" || a.Name.Local == "sourceURL" {
						href, err := s.dashAddress(u, parent, current, a.Value)
						if err != nil {
							return err
						}
						node.attrs[i].Value = href
					}
				}
				for _, c := range node.children {
					if err := rewrite(c); err != nil {
						return err
					}
				}
				return nil
			}
			for _, kind := range []string{"SegmentTemplate", "SegmentList", "SegmentBase"} {
				if template := defs[kind]; template != nil {
					copy := cloneDASH(template)
					if err := rewrite(copy); err != nil {
						return err
					}
					n.children = append(n.children, copy)
				}
			}
		}
		return nil
	}
	if err := visit(root, base, map[string]*dashNode{}); err != nil {
		return "", err
	}
	var out bytes.Buffer
	e := xml.NewEncoder(&out)
	if err := writeDASH(e, root); err != nil {
		return "", err
	}
	if err := e.Flush(); err != nil {
		return "", err
	}
	return out.String(), nil
}
