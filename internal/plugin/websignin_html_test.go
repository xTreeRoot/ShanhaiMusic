package plugin

import (
	"strings"
	"testing"
)

func TestWebSignInHTMLRequiresActualHostPolicyAndSamePermittedOrigin(t *testing.T) {
	p := load(t, `{"id":"html-contract","permissions":{"network":["auth.example.test"]}}`, `
export async function signIn(){
 if(host.capabilities.webSignInHTML!==true) throw new Error('HTML host unavailable');
 const result=await host.webSignIn({url:'https://auth.example.test/login',cookiesOf:'https://auth.example.test/',until:['SID'],html:'<!doctype html><title>Plugin document</title>'});
 return {id:result.cookie};
}`)
	var asked WebSignIn
	show := func(o WebSignIn) (string, error) { asked = o; return "SID=synthetic", nil }
	p.OnWebSignIn(show, WebSignInOptions{HTML: true})
	account, err := p.SignIn()
	if err != nil || account.ID != "SID=synthetic" || !strings.Contains(asked.HTML, "Plugin document") {
		t.Fatal("HTML contract was not passed to the explicitly capable host", err)
	}
	valid := asked
	for name, mutate := range map[string]func(*WebSignIn){
		"oversize":     func(o *WebSignIn) { o.HTML = strings.Repeat("x", 256<<10+1) },
		"invalid-utf8": func(o *WebSignIn) { o.HTML = string([]byte{0xff}) },
		"nul":          func(o *WebSignIn) { o.HTML = "hello\x00" },
		"other-origin": func(o *WebSignIn) { o.URL = "https://other.example.test/login" },
		"other-port":   func(o *WebSignIn) { o.URL = "https://auth.example.test:8443/login" },
		"credentials":  func(o *WebSignIn) { o.URL = "https://user:password@auth.example.test/login" },
	} {
		t.Run(name, func(t *testing.T) {
			o := valid
			mutate(&o)
			if p.checkWebSignIn(o) == nil {
				t.Fatal("unsafe HTML sign-in accepted")
			}
		})
	}
	p.OnWebSignIn(show) // An ordinary page host must never silently ignore HTML.
	if p.checkWebSignIn(valid) == nil {
		t.Fatal("ordinary page handler advertised HTML")
	}
	p.Close()
	if _, err := p.SignIn(); err == nil {
		t.Fatal("restarted ordinary page host still claimed HTML capability")
	}
}
