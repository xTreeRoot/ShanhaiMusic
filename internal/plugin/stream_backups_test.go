package plugin

import "testing"

func TestStreamAndVideoPreserveDeclaredBackupURLs(t *testing.T) {
	p := load(t, `{"id":"stream-backups"}`, `export function stream(){return {url:'https://primary.example/owned',backupUrls:['https://backup.example/a','https://backup.example/b'],type:'m4a'}}; export function video(){return {...stream(),type:'mp4'}}`)
	a, err := p.Stream("owned", "high")
	if err != nil || len(a.BackupURLs) != 2 || a.BackupURLs[0] != "https://backup.example/a" {
		t.Fatal("audio alternatives discarded", err)
	}
	v, err := p.Video("owned", "high")
	if err != nil || len(v.BackupURLs) != 2 || v.BackupURLs[1] != "https://backup.example/b" {
		t.Fatal("video alternatives discarded", err)
	}
}
