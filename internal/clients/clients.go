// Package clients lists VPN apps that understand the link, with their official download addresses.
package clients

import "strings"

// App is a VPN app for one kind of device.
type App struct {
	Name   string
	Device string
	URL    string // always the latest version
}

var (
	v2rayNG     = App{"v2rayNG", "Android", "https://github.com/2dust/v2rayNG/releases/latest"}
	happAndroid = App{"Happ", "Android", "https://github.com/Happ-proxy/happ-android/releases/latest/download/Happ.apk"}
	happIOS     = App{"Happ", "iPhone, iPad", "https://apps.apple.com/app/happ-proxy-utility/id6504287215"}
)

const v2rayN = "https://github.com/2dust/v2rayN/releases/latest"

// desktop links straight to the file for the computer.
func desktop(goos, goarch string) App {
	app := App{Name: "v2rayN", Device: "this computer", URL: v2rayN}
	arch := map[string]string{"amd64": "64", "arm64": "arm64"}[goarch]
	file := map[string]string{"windows": "windows-{arch}.zip", "darwin": "macos-{arch}.dmg", "linux": "linux-{arch}.deb"}[goos]
	if arch != "" && file != "" {
		app.URL += "/download/v2rayN-" + strings.ReplaceAll(file, "{arch}", arch)
	}
	return app
}

// For lists the apps that matter to someone who uses the given system, the most useful first.
func For(goos, goarch string) []App {
	switch goos {
	case "android":
		return []App{v2rayNG, happAndroid, happIOS}
	case "ios":
		return []App{happIOS, v2rayNG}
	}
	return []App{v2rayNG, happIOS, desktop(goos, goarch)}
}
