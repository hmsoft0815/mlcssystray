package app

const (
	productURL = "https://mlcgo.eu/products/mlcssystray/"
	sourceURL  = "https://github.com/hmsoft0815/mlcssystray"
)

// aboutContent is the text of the About dialog in one language.
type aboutContent struct {
	title       string
	tooltip     string
	heading     string
	description string
	legal       string
	productText string
	productURL  string
	sourceText  string
}

func newAboutContent(text labels) aboutContent {
	content := aboutContent{
		title:       "About MLC SSH Tray Agent",
		tooltip:     "About this tray agent",
		heading:     "MLC SSH Tray Agent " + Version,
		description: "Shows who is connected to this PC via SSH or RDP.",
		legal:       "© Michael Lechner · MIT License",
		productText: "Product page",
		productURL:  productURL + "en/",
		sourceText:  "Source code on GitHub",
	}
	if text.language == "de" {
		content.title = "Über MLC SSH Tray Agent"
		content.tooltip = "Informationen zum Tray-Agent"
		content.description = "Zeigt, wer per SSH oder RDP mit diesem PC verbunden ist."
		content.legal = "© Michael Lechner · MIT-Lizenz"
		content.productText = "Produktseite"
		content.productURL = productURL + "de/"
		content.sourceText = "Quellcode auf GitHub"
	}
	return content
}

// linked is the dialog body with clickable links.
func (c aboutContent) linked() string {
	return c.description + "\n\n" +
		`<a href="` + c.productURL + `">` + c.productText + "</a>\n" +
		`<a href="` + sourceURL + `">` + c.sourceText + "</a>\n\n" +
		c.legal
}

// plain is the whole text for places that cannot show links.
func (c aboutContent) plain() string {
	return c.heading + "\n" + c.description + "\n\n" +
		c.productText + ": " + c.productURL + "\n" +
		c.sourceText + ": " + sourceURL + "\n\n" +
		c.legal
}
