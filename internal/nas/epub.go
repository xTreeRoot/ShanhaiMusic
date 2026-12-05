package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

const epubMaxBytes int64 = 32 << 20
const epubMaxExpanded uint64 = 128 << 20
const epubMaxEntries = 4096
const epubMaxXML int64 = 2 << 20
const epubMaxImage int64 = 16 << 20

type epubItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	Type       string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
	Fallback   string `xml:"fallback,attr"`
}
type epubChapter struct {
	Name   string `json:"-"`
	Title  string `json:"title"`
	Linear bool   `json:"linear"`
	SVG    bool   `json:"-"`
}
type epubImage struct{ Name, Type string }
type epubBook struct {
	files            map[string]*zip.File
	chapters         []epubChapter
	chapterByPath    map[string]int
	images           []epubImage
	imageByPath      map[string]int
	title, direction string
	labelPriority    map[int]int
}

type epubNode struct {
	Tag      string      `json:"tag,omitempty"`
	Text     string      `json:"text,omitempty"`
	ID       string      `json:"id,omitempty"`
	Dir      string      `json:"dir,omitempty"`
	Children []*epubNode `json:"children,omitempty"`
	Chapter  *int        `json:"chapter,omitempty"`
	Fragment string      `json:"fragment,omitempty"`
	Image    *int        `json:"image,omitempty"`
	Alt      string      `json:"alt,omitempty"`
}

func epubPath(base, reference string) (string, string, error) {
	u, err := url.Parse(reference)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.RawQuery != "" || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\\x00") {
		return "", "", errors.New("invalid EPUB member reference")
	}
	name := base
	if u.Path != "" {
		name = path.Join(path.Dir(base), u.Path)
	}
	if name == "." || name == ".." || strings.HasPrefix(name, "../") || !utf8.ValidString(name) {
		return "", "", errors.New("EPUB reference escapes archive")
	}
	return name, u.Fragment, nil
}
func (b *epubBook) read(name string, limit int64) ([]byte, error) {
	f := b.files[name]
	if f == nil {
		return nil, errors.New("EPUB member is missing")
	}
	if f.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("EPUB member exceeds limit")
	}
	r, err := f.Open()
	if err != nil {
		return nil, errors.New("EPUB member cannot be opened")
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || int64(len(data)) > limit || uint64(len(data)) != f.UncompressedSize64 {
		return nil, errors.New("EPUB member failed size or integrity check")
	}
	return data, nil
}
func readEPUB(f *os.File, size int64) (*epubBook, error) {
	if size > epubMaxBytes {
		return nil, errors.New("EPUB exceeds 32 MiB limit")
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, errors.New("invalid EPUB ZIP")
	}
	if len(z.File) == 0 || len(z.File) > epubMaxEntries {
		return nil, errors.New("EPUB entry limit exceeded")
	}
	b := &epubBook{files: map[string]*zip.File{}, chapterByPath: map[string]int{}, imageByPath: map[string]int{}, labelPriority: map[int]int{}}
	var expanded uint64
	for _, entry := range z.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if name == "" || name == "." || path.Clean(name) != name || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\\x00:") || !utf8.ValidString(name) {
			return nil, errors.New("unsafe EPUB archive member")
		}
		if b.files[name] != nil {
			return nil, errors.New("duplicate EPUB archive member")
		}
		if entry.Flags&1 != 0 {
			return nil, errors.New("encrypted EPUB ZIP is not supported")
		}
		if entry.Mode()&os.ModeSymlink != 0 || (!entry.FileInfo().IsDir() && !entry.Mode().IsRegular()) {
			return nil, errors.New("EPUB special archive member is not allowed")
		}
		if entry.Method != zip.Store && entry.Method != zip.Deflate {
			return nil, errors.New("EPUB compression method is not supported")
		}
		if entry.UncompressedSize64 > uint64(epubMaxImage) || expanded > epubMaxExpanded-entry.UncompressedSize64 {
			return nil, errors.New("EPUB expanded size limit exceeded")
		}
		expanded += entry.UncompressedSize64
		b.files[name] = entry
	}
	if b.files["mimetype"] != nil {
		data, e := b.read("mimetype", 128)
		if e != nil || strings.TrimSpace(string(data)) != "application/epub+zip" {
			return nil, errors.New("invalid EPUB media type")
		}
	}
	raw, err := b.read("META-INF/container.xml", epubMaxXML)
	if err != nil {
		return nil, err
	}
	var container struct {
		XMLName xml.Name
		Roots   []struct {
			Path string `xml:"full-path,attr"`
			Type string `xml:"media-type,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if epubXML(raw, &container) != nil || container.XMLName.Local != "container" {
		return nil, errors.New("invalid EPUB container")
	}
	opf := ""
	for _, r := range container.Roots {
		if r.Type == "application/oebps-package+xml" || r.Type == "" {
			opf, _, err = epubPath("", r.Path)
			break
		}
	}
	if err != nil || opf == "" {
		return nil, errors.New("EPUB package is missing or unsafe")
	}
	raw, err = b.read(opf, epubMaxXML)
	if err != nil {
		return nil, err
	}
	var pack struct {
		XMLName  xml.Name
		Version  string `xml:"version,attr"`
		Metadata struct {
			Titles []string `xml:"title"`
		} `xml:"metadata"`
		Items []epubItem `xml:"manifest>item"`
		Spine struct {
			TOC       string `xml:"toc,attr"`
			Direction string `xml:"page-progression-direction,attr"`
			Refs      []struct {
				ID     string `xml:"idref,attr"`
				Linear string `xml:"linear,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
	}
	if epubXML(raw, &pack) != nil || pack.XMLName.Local != "package" || !(strings.HasPrefix(pack.Version, "2.") || strings.HasPrefix(pack.Version, "3.")) {
		return nil, errors.New("invalid or unsupported EPUB package")
	}
	if len(pack.Metadata.Titles) > 0 {
		b.title = epubLabel(pack.Metadata.Titles[0])
	}
	if pack.Spine.Direction == "rtl" {
		b.direction = "rtl"
	}
	items := map[string]epubItem{}
	names := map[string]string{}
	for _, item := range pack.Items {
		if item.ID == "" || items[item.ID].ID != "" {
			return nil, errors.New("duplicate or empty EPUB item id")
		}
		items[item.ID] = item
		if name, fragment, e := epubPath(opf, item.Href); e == nil && fragment == "" {
			names[item.ID] = name
		}
	}
	resolve := func(id string) (epubItem, string, error) {
		seen := map[string]bool{}
		for len(seen) < 32 && !seen[id] {
			seen[id] = true
			item, ok := items[id]
			if !ok {
				break
			}
			name := names[id]
			if (item.Type == "application/xhtml+xml" || item.Type == "image/svg+xml") && name != "" && b.files[name] != nil {
				return item, name, nil
			}
			id = item.Fallback
		}
		return epubItem{}, "", errors.New("EPUB spine has no supported local content")
	}
	for _, ref := range pack.Spine.Refs {
		item, name, e := resolve(ref.ID)
		if e != nil {
			return nil, e
		}
		if len(b.chapters) >= epubMaxEntries {
			return nil, errors.New("EPUB chapter limit exceeded")
		}
		if _, ok := b.chapterByPath[name]; !ok {
			b.chapterByPath[name] = len(b.chapters)
		}
		b.chapters = append(b.chapters, epubChapter{Name: name, Title: strconv.Itoa(len(b.chapters) + 1), Linear: ref.Linear != "no", SVG: item.Type == "image/svg+xml"})
	}
	if len(b.chapters) == 0 {
		return nil, errors.New("EPUB spine is empty")
	}
	for _, item := range pack.Items {
		name := names[item.ID]
		if name == "" || b.files[name] == nil {
			continue
		}
		if epubRaster(item.Type) && b.imageByPath[name] == 0 {
			// Store +1 so an existing first image is distinguishable from a missing key.
			b.images = append(b.images, epubImage{name, item.Type})
			b.imageByPath[name] = len(b.images)
		}
		if (item.Type == "application/xhtml+xml" || item.Type == "image/svg+xml") && !epubProperty(item.Properties, "nav") {
			if _, ok := b.chapterByPath[name]; !ok {
				if len(b.chapters) >= epubMaxEntries {
					return nil, errors.New("EPUB chapter limit exceeded")
				}
				b.chapterByPath[name] = len(b.chapters)
				b.chapters = append(b.chapters, epubChapter{Name: name, Title: strconv.Itoa(len(b.chapters) + 1), SVG: item.Type == "image/svg+xml"})
			}
		}
	}
	if err = b.checkEncryption(items, names); err != nil {
		return nil, err
	}
	for _, item := range pack.Items {
		if epubProperty(item.Properties, "nav") {
			if data, e := b.read(names[item.ID], epubMaxXML); e == nil {
				b.navigation(data, names[item.ID])
			}
		}
	}
	if toc, ok := items[pack.Spine.TOC]; ok {
		if data, e := b.read(names[toc.ID], epubMaxXML); e == nil {
			b.ncx(data, names[toc.ID])
		}
	}
	return b, nil
}
func epubProperty(properties, name string) bool {
	for _, value := range strings.Fields(properties) {
		if value == name {
			return true
		}
	}
	return false
}
func epubRaster(t string) bool {
	return t == "image/png" || t == "image/jpeg" || t == "image/gif" || t == "image/webp"
}
func (b *epubBook) checkEncryption(items map[string]epubItem, names map[string]string) error {
	if b.files["META-INF/encryption.xml"] == nil {
		return nil
	}
	raw, e := b.read("META-INF/encryption.xml", epubMaxXML)
	if e != nil {
		return e
	}
	var enc struct {
		Entries []struct {
			Method struct {
				Algorithm string `xml:"Algorithm,attr"`
			} `xml:"EncryptionMethod"`
			Cipher struct {
				Reference struct {
					URI string `xml:"URI,attr"`
				} `xml:"CipherReference"`
			} `xml:"CipherData"`
		} `xml:"EncryptedData"`
	}
	if epubXML(raw, &enc) != nil || len(enc.Entries) == 0 {
		return errors.New("unsupported EPUB encryption")
	}
	for _, entry := range enc.Entries {
		if entry.Method.Algorithm != "http://www.idpf.org/2008/embedding" && entry.Method.Algorithm != "http://ns.adobe.com/pdf/enc#RC" {
			return errors.New("EPUB contains unsupported encrypted content")
		}
		target, _, e := epubPath("", entry.Cipher.Reference.URI)
		font := false
		for id, item := range items {
			if names[id] == target && (strings.HasPrefix(item.Type, "font/") || item.Type == "application/vnd.ms-opentype" || item.Type == "application/font-sfnt" || item.Type == "application/font-woff") {
				font = true
			}
		}
		if e != nil || !font {
			return errors.New("EPUB encrypted content is not an ignorable obfuscated font")
		}
	}
	return nil
}
func (s *Server) serveEPUB(w http.ResponseWriter, r *http.Request, f *os.File, suffix string) {
	info, e := f.Stat()
	if e != nil || info.Size() > epubMaxBytes {
		problem(w, 413, "EPUB exceeds size limit")
		return
	}
	b, e := readEPUB(f, info.Size())
	if e != nil {
		problem(w, 422, e.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch {
	case suffix == "epub":
		h := sha256.New()
		_, e = io.Copy(h, io.NewSectionReader(f, 0, info.Size()))
		if e != nil {
			problem(w, 422, "cannot fingerprint EPUB")
			return
		}
		reply(w, map[string]any{"title": b.title, "direction": b.direction, "chapters": b.chapters, "fingerprint": fmt.Sprintf("%x", h.Sum(nil))})
	case strings.HasPrefix(suffix, "epub/chapter/"):
		index, e := strconv.Atoi(strings.TrimPrefix(suffix, "epub/chapter/"))
		if e != nil || index < 0 || index >= len(b.chapters) {
			problem(w, 404, "EPUB chapter unavailable")
			return
		}
		raw, e := b.read(b.chapters[index].Name, epubMaxXML)
		if e != nil {
			problem(w, 422, e.Error())
			return
		}
		nodes, title, e := b.markup(raw, index)
		if e != nil {
			problem(w, 422, e.Error())
			return
		}
		reply(w, map[string]any{"index": index, "title": title, "nodes": nodes})
	case strings.HasPrefix(suffix, "epub/image/"):
		index, e := strconv.Atoi(strings.TrimPrefix(suffix, "epub/image/"))
		if e != nil || index < 0 || index >= len(b.images) {
			problem(w, 404, "EPUB image unavailable")
			return
		}
		item := b.images[index]
		raw, e := b.read(item.Name, epubMaxImage)
		if e != nil {
			problem(w, 422, e.Error())
			return
		}
		config, format, e := image.DecodeConfig(bytes.NewReader(raw))
		types := map[string]string{"png": "image/png", "jpeg": "image/jpeg", "gif": "image/gif", "webp": "image/webp"}
		if e != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16<<20 || types[format] != item.Type {
			problem(w, 422, "EPUB image exceeds bounds or has invalid type")
			return
		}
		w.Header().Set("Content-Type", item.Type)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, "book-image", info.ModTime(), bytes.NewReader(raw))
	default:
		problem(w, 404, "unknown EPUB resource")
	}
}

// Keep all reader responses JSON or validated raster; no archive markup is sent
// as an HTML document, and no archive member is ever extracted to a filesystem.
