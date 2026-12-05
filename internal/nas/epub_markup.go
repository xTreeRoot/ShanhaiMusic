package nas

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/net/html"
)

func epubText(data []byte) ([]byte, error) {
	if len(data) >= 2 && ((data[0] == 0xff && data[1] == 0xfe) || (data[0] == 0xfe && data[1] == 0xff)) {
		if len(data)%2 != 0 {
			return nil, errors.New("invalid UTF16 EPUB text")
		}
		words := make([]uint16, (len(data)-2)/2)
		for i := range words {
			if data[0] == 0xff {
				words[i] = binary.LittleEndian.Uint16(data[2+i*2:])
			} else {
				words[i] = binary.BigEndian.Uint16(data[2+i*2:])
			}
		}
		for i := 0; i < len(words); i++ {
			v := words[i]
			if v >= 0xd800 && v <= 0xdbff {
				if i+1 >= len(words) || words[i+1] < 0xdc00 || words[i+1] > 0xdfff {
					return nil, errors.New("invalid UTF16 EPUB text")
				}
				i++
			} else if v >= 0xdc00 && v <= 0xdfff {
				return nil, errors.New("invalid UTF16 EPUB text")
			}
		}
		data = []byte(string(utf16.Decode(words)))
	} else {
		data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	}
	if !utf8.Valid(data) {
		return nil, errors.New("EPUB text must be UTF8 or UTF16")
	}
	return data, nil
}
func epubXML(data []byte, value any) error {
	data, e := epubText(data)
	if e != nil {
		return e
	}
	decoder := func() *xml.Decoder {
		d := xml.NewDecoder(bytes.NewReader(data))
		d.CharsetReader = func(name string, r io.Reader) (io.Reader, error) {
			if strings.EqualFold(name, "utf-8") || strings.EqualFold(name, "utf-16") {
				return r, nil
			}
			return nil, errors.New("unsupported EPUB XML charset")
		}
		return d
	}
	d := decoder()
	depth, count, roots := 0, 0, 0
	for {
		token, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		count++
		if count > 100000 {
			return errors.New("EPUB XML token limit exceeded")
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots > 1 {
					return errors.New("EPUB XML must have one root")
				}
			}
			depth++
			if depth > 64 {
				return errors.New("EPUB XML depth exceeded")
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			if bytes.Contains(t, []byte("[")) || bytes.Contains(bytes.ToUpper(t), []byte("ENTITY")) {
				return errors.New("EPUB entity declarations are not supported")
			}
		}
	}
	if roots != 1 || depth != 0 {
		return errors.New("incomplete EPUB XML document")
	}
	return decoder().Decode(value)
}
func epubLabel(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 240 {
		r = r[:240]
	}
	return string(r)
}
func htmlAttribute(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

var epubSafeTags = map[string]bool{"p": true, "div": true, "section": true, "article": true, "aside": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true, "blockquote": true, "pre": true, "code": true, "em": true, "strong": true, "b": true, "i": true, "u": true, "s": true, "small": true, "sup": true, "sub": true, "br": true, "hr": true, "table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true, "th": true, "caption": true, "span": true, "figure": true, "figcaption": true, "ruby": true, "rt": true, "rp": true}
var epubDropTags = map[string]bool{"script": true, "style": true, "iframe": true, "object": true, "embed": true, "template": true, "noscript": true, "audio": true, "video": true, "foreignobject": true}
var epubVoidTags = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}

// Tokenize inert archive markup into a narrow structural IR. Browser markup,
// event/style attributes, URL schemes and unknown element constructors never
// cross this boundary. EPUB2 named HTML entities are decoded by x/net/html.
func (b *epubBook) markup(raw []byte, index int) ([]*epubNode, string, error) {
	data, e := epubText(raw)
	if e != nil {
		return nil, "", e
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	root := &epubNode{Tag: "article"}
	type frame struct {
		tag     string
		node    *epubNode
		blocked bool
	}
	stack := []frame{}
	active, found := false, false
	title := ""
	titleDepth := 0
	count := 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, "", errors.New("invalid EPUB chapter markup")
			}
			break
		}
		t := z.Token()
		count++
		if count > 30000 {
			return nil, "", errors.New("EPUB chapter token limit exceeded")
		}
		tag := strings.ToLower(t.Data)
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			if tag == "title" && !active {
				titleDepth++
				continue
			}
			if !active {
				if tag == "body" || b.chapters[index].SVG && tag == "svg" {
					active = true
					found = true
					stack = []frame{{tag, root, false}}
				}
				continue
			}
			if len(stack) >= 64 {
				return nil, "", errors.New("EPUB chapter depth exceeded")
			}
			parent := stack[len(stack)-1]
			blocked := parent.blocked || epubDropTags[tag]
			node := parent.node
			if !blocked {
				child := (*epubNode)(nil)
				switch {
				case epubSafeTags[tag]:
					child = &epubNode{Tag: tag}
				case tag == "a":
					child = &epubNode{Tag: "span"}
					if target, fragment, err := epubPath(b.chapters[index].Name, htmlAttribute(t, "href")); htmlAttribute(t, "href") != "" && err == nil {
						if n, ok := b.chapterByPath[target]; ok {
							child.Tag = "a"
							child.Chapter = &n
							if len(fragment) <= 256 {
								child.Fragment = fragment
							}
						}
					}
				case tag == "img" || tag == "image":
					src := htmlAttribute(t, "src")
					if src == "" {
						src = htmlAttribute(t, "href")
					}
					if src == "" {
						src = htmlAttribute(t, "xlink:href")
					}
					alt := epubLabel(htmlAttribute(t, "alt"))
					child = &epubNode{Tag: "span", Text: alt}
					if target, _, err := epubPath(b.chapters[index].Name, src); err == nil {
						if n := b.imageByPath[target]; n > 0 {
							n--
							child = &epubNode{Tag: "img", Image: &n, Alt: alt}
						}
					}
				case tag == "text" && b.chapters[index].SVG:
					child = &epubNode{Tag: "p"}
				}
				if child != nil {
					if id := htmlAttribute(t, "id"); len(id) <= 256 {
						child.ID = id
					}
					if dir := htmlAttribute(t, "dir"); dir == "rtl" || dir == "ltr" || dir == "auto" {
						child.Dir = dir
					}
					node.Children = append(node.Children, child)
					node = child
				}
			}
			if kind != html.SelfClosingTagToken && !epubVoidTags[tag] {
				stack = append(stack, frame{tag, node, blocked})
			}
		} else if kind == html.EndTagToken {
			if tag == "title" && titleDepth > 0 {
				titleDepth--
				continue
			}
			if !active {
				continue
			}
			for n := len(stack) - 1; n >= 0; n-- {
				if stack[n].tag == tag {
					stack = stack[:n]
					break
				}
			}
			if len(stack) == 0 {
				active = false
			}
		} else if kind == html.TextToken {
			if !active {
				if titleDepth > 0 {
					title += t.Data
				}
				continue
			}
			f := stack[len(stack)-1]
			if !f.blocked && t.Data != "" {
				f.node.Children = append(f.node.Children, &epubNode{Text: t.Data})
			}
		}
	}
	if !found {
		return nil, "", errors.New("EPUB chapter has no supported content root")
	}
	title = epubLabel(title)
	if title == "" {
		title = b.chapters[index].Title
	}
	return root.Children, title, nil
}
func (b *epubBook) navigation(raw []byte, base string) {
	data, e := epubText(raw)
	if e != nil {
		return
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	href, label := "", ""
	count, navDepth, tocDepth := 0, 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return
		}
		t := z.Token()
		count++
		if count > 30000 {
			return
		}
		if kind == html.StartTagToken && t.Data == "nav" {
			navDepth++
			if tocDepth == 0 {
				for _, value := range strings.Fields(htmlAttribute(t, "epub:type")) {
					if value == "toc" {
						tocDepth = navDepth
					}
				}
			}
		}
		if kind == html.EndTagToken && t.Data == "nav" {
			if navDepth == tocDepth {
				tocDepth = 0
				href = ""
			}
			if navDepth > 0 {
				navDepth--
			}
		}
		if tocDepth == 0 {
			continue
		}
		if kind == html.StartTagToken && t.Data == "a" {
			href = htmlAttribute(t, "href")
			label = ""
		}
		if kind == html.TextToken && href != "" {
			label += t.Data
		}
		if kind == html.EndTagToken && t.Data == "a" {
			if target, fragment, e := epubPath(base, href); e == nil {
				b.label(target, fragment, label, 0)
			}
			href = ""
		}
	}
}
func (b *epubBook) ncx(raw []byte, base string) {
	data, e := epubText(raw)
	if e != nil {
		return
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	type entry struct{ src, label string }
	stack := []entry{}
	inText := false
	count := 0
	for {
		token, e := d.Token()
		if e != nil {
			return
		}
		count++
		if count > 100000 {
			return
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "navPoint" {
				if len(stack) > 64 {
					return
				}
				stack = append(stack, entry{})
			}
			if len(stack) == 0 {
				continue
			}
			if t.Name.Local == "content" {
				for _, a := range t.Attr {
					if a.Name.Local == "src" {
						stack[len(stack)-1].src = a.Value
					}
				}
			}
			if t.Name.Local == "text" {
				inText = true
			}
		case xml.CharData:
			if inText && len(stack) > 0 {
				stack[len(stack)-1].label += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "text" {
				inText = false
			}
			if t.Name.Local == "navPoint" && len(stack) > 0 {
				v := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if target, fragment, e := epubPath(base, v.src); e == nil {
					b.label(target, fragment, v.label, len(stack))
				}
			}
		}
	}
}

func (b *epubBook) label(name, fragment, text string, depth int) {
	index, ok := b.chapterByPath[name]
	text = epubLabel(text)
	if !ok || text == "" {
		return
	}
	priority := depth * 2
	if fragment != "" {
		priority++
	}
	if b.labelPriority == nil {
		b.labelPriority = map[int]int{}
	}
	if old, exists := b.labelPriority[index]; !exists || priority < old {
		b.labelPriority[index] = priority
		b.chapters[index].Title = text
	}
}
