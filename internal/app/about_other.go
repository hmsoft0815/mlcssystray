//go:build !windows

package app

import "fmt"

func showAbout(content aboutContent) {
	fmt.Printf("%s\n%s\n", content.title, content.plain())
}
