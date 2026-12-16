package app

import "fmt"

// Version is stamped from the VERSION file at build time (-ldflags -X).
// "dev" marks an unstamped build; never put a real version here.
var Version = "dev"

// PrintVersion writes the version to stdout. The Windows build has no console,
// so without a redirected stdout it shows the About dialog instead.
func PrintVersion() {
	if _, err := fmt.Println(Version); err != nil {
		title, _, message := aboutContent(newLabels())
		showAbout(title, message)
	}
}
