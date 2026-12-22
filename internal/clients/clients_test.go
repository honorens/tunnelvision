package clients

import (
	"net/http"
	"os"
	"testing"
)

func TestFor(t *testing.T) {
	for _, tt := range []struct{ goos, goarch, first, last string }{
		{"windows", "amd64", v2rayNG.URL, v2rayN + "/download/v2rayN-windows-64.zip"},
		{"darwin", "arm64", v2rayNG.URL, v2rayN + "/download/v2rayN-macos-arm64.dmg"},
		{"linux", "riscv64", v2rayNG.URL, v2rayN},
		{"android", "arm64", v2rayNG.URL, happIOS.URL},
		{"ios", "arm64", happIOS.URL, v2rayNG.URL},
	} {
		apps := For(tt.goos, tt.goarch)
		if apps[0].URL != tt.first || apps[len(apps)-1].URL != tt.last {
			t.Errorf("%s/%s: %+v", tt.goos, tt.goarch, apps)
		}
	}
}

// Other projects can rename their files, so CI checks the addresses: CHECK_LINKS=1 go test ./internal/clients
func TestLinksExist(t *testing.T) {
	if os.Getenv("CHECK_LINKS") == "" {
		t.Skip("CHECK_LINKS is not set")
	}
	for _, goos := range []string{"windows", "darwin", "linux", "android"} {
		for _, goarch := range []string{"amd64", "arm64"} {
			for _, app := range For(goos, goarch) {
				res, err := http.Head(app.URL)
				if err != nil {
					t.Error(err)
					continue
				}
				res.Body.Close()
				if res.StatusCode != http.StatusOK {
					t.Errorf("%s: %s", app.URL, res.Status)
				}
			}
		}
	}
}
