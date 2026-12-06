package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// Read an explicitly selected, frozen real host module. No confirmation or
// navigation callback is replaced: the browser exercises the module's defaults.
func attachmentParentProbe(t *testing.T) ([]byte, string) {
	t.Helper()
	path := os.Getenv("SHANHAI_ATTACHMENT_PARENT_MODULE")
	if path == "" {
		return nil, ""
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	actual := hex.EncodeToString(sum[:])
	if expected := os.Getenv("SHANHAI_ATTACHMENT_PARENT_SHA256"); expected == "" || expected != actual {
		t.Fatal("frozen parent module SHA mismatch", actual)
	}
	return body, actual
}

func attachmentParentHTML(launchPath string) string {
	encoded, _ := json.Marshal(launchPath)
	return `<!doctype html><meta charset="utf-8"><title>山海真实附件委托验收</title>
 <style>body{margin:8px;font:14px sans-serif}iframe{width:100%;height:80vh;border:0}.modal-backdrop{position:fixed;inset:0;display:grid;place-items:center;background:#0008;z-index:100}.modal{background:white;color:#111;padding:24px;border-radius:12px}.modal-actions{display:flex;gap:16px;justify-content:flex-end}button{padding:10px 18px}</style>
 <button id="revoke">关闭当前验收窗口</button><output id="attachment-state">等待应用</output><div id="app-window"><iframe title="山海" sandbox="allow-scripts allow-forms allow-downloads" allow="autoplay" referrerpolicy="no-referrer"></iframe></div><div id="modal-root"></div>
 <script type="module">
 import {installAppAttachmentDownloads} from '/probe/attachment-parent.mjs';
 const frame=document.querySelector('iframe'),windowElement=document.querySelector('#app-window'),baseURL=new URL(` + string(encoded) + `,location.href).href;
 const host=installAppAttachmentDownloads();let current=true;
 const registration=host.register({frame,windowElement,appId:'shanhai',appName:'山海',appVersion:'0.1.15-owned-probe',baseURL,expiresAt:Math.floor(Date.now()/1000)+600,isCurrent:()=>current});
 document.querySelector('#revoke').onclick=()=>{current=false;registration.dispose();frame.remove();document.querySelector('#attachment-state').textContent='窗口已关闭'};
 addEventListener('message',event=>{if(event.source===frame.contentWindow&&event.origin==='null'&&['nas-app:download:hello','nas-app:download:request','nas-app:download:cancel'].includes(event.data?.type))document.querySelector('#attachment-state').textContent=event.data.type.split(':').at(-1)});
 frame.src=baseURL;
 </script>`
}
