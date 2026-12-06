package nas

import (
	"bytes"
	"fmt"
	"mime"
	"strings"
	"testing"
)

func TestBundledJavaScriptMIMEAndHeadAuthorization(t *testing.T) {
	s := testServer(t, "")
	for _, name := range []string{"main.mjs", "vendor/pdfjs/wasm/jbig2_nowasm_fallback.js", "vendor/pdfjs/wasm/openjpeg_nowasm_fallback.js"} {
		t.Run(name, func(t *testing.T) {
			want, err := assets.ReadFile("web/" + name)
			if err != nil {
				t.Fatal(err)
			}
			out := request(t, s, "alice", "GET", name, nil)
			if out.Code != 200 || out.Header().Get("Content-Type") != "text/javascript; charset=utf-8" || !bytes.Equal(want, out.Body.Bytes()) || out.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("actual script response MIME/bytes/isolation", out.Code, out.Header())
			}
			head := request(t, s, "alice", "HEAD", name, nil)
			if head.Code != 200 || head.Header().Get("Content-Type") != out.Header().Get("Content-Type") || head.Body.Len() != 0 {
				t.Fatal("HEAD changed script contract", head.Code, head.Header())
			}
			if request(t, s, "", "GET", name, nil).Code != 401 {
				t.Fatal("script asset became anonymous")
			}
		})
	}
}

// Same existing immutable asset, authorization and input for every source state.
func TestStaticScriptMIMETransactionProbe(t *testing.T) {
	s := testServer(t, "")
	for _, name := range []string{"jbig2_nowasm_fallback.js", "openjpeg_nowasm_fallback.js"} {
		out := request(t, s, "alice", "GET", "vendor/pdfjs/wasm/"+name, nil)
		typ, _, err := mime.ParseMediaType(out.Header().Get("Content-Type"))
		if out.Code != 200 || err != nil || !strings.HasPrefix(typ, "text/") {
			t.Fatal("unexpected existing script response", out.Code, typ, err)
		}
		fmt.Printf("SCRIPT_MIME[%s]=%s\n", name, typ)
	}
}

func TestOwnedJPEG2000PDFResourceIsAnActualProtectedPDFAttachment(t *testing.T) {
	s := testServer(t, "")
	installResourceFileFixture(t, s, "alice")
	file := prepareOwnedResourceFile(t, s, 28)
	if file["preview"] != "pdf" {
		t.Fatal("JPX regression fixture is not exposed as PDF", file)
	}
	out := request(t, s, "alice", "GET", strings.TrimPrefix(file["url"].(string), "./"), nil)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte("/JPXDecode")) || out.Header().Get("Content-Type") != "application/pdf" {
		t.Fatal("not an actual JPEG2000 PDF response", out.Code, out.Header())
	}
}
