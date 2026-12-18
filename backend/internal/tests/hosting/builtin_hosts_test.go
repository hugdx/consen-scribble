package hostingtests

import (
	"strings"
	"testing"

	. "consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"
)

// Every host that Detect recognises without configuration must be refused as a
// configured server ("is built in"), or a user could shadow it.
func TestBuiltinHostsAreRefusedAsServers(t *testing.T) {
	hosts := []string{
		"github.com", "www.github.com", "ssh.github.com", "gitlab.com", "bitbucket.org",
		"codeberg.org", "gitea.com", "dev.azure.com", "ssh.dev.azure.com",
		"vs-ssh.visualstudio.com", "acme.visualstudio.com",
	}
	paths := []string{"/o/r", "/o/p/_git/r", "/v3/o/p/r", "/p/_git/r"}
	recognised := 0
	for _, h := range hosts {
		found := false
		for _, p := range paths {
			u, err := ParseRemoteURL("https://" + h + p)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := Detect(u, nil); ok {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is no longer detected as built in: update this list", h)
			continue
		}
		recognised++
		_, err := settings.ValidateIntegrations(settings.Integrations{Servers: []settings.HostServer{
			{Kind: "gitlab", Hosts: []string{h}, WebURL: "https://x.example"},
		}})
		if err == nil || !strings.Contains(err.Error(), h+" is built in") {
			t.Errorf("%s: err = %v, want %q", h, err, h+" is built in")
		}
	}
	if recognised != len(hosts) {
		t.Fatalf("recognised %d of %d", recognised, len(hosts))
	}
}
