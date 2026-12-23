package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const (
	// DefaultAccent colours headings and rules when the branding names no colour.
	DefaultAccent = "CE1126"

	pageWidth  = 9360 // usable width in twentieths of a point: US Letter less one-inch margins
	logoHeight = 60   // points
	emuPerPt   = 12700
)

var accentPattern = regexp.MustCompile(`^#?[0-9A-Fa-f]{6}$`)

// ValidAccent reports whether the colour is six hexadecimal digits, with or without the hash.
func ValidAccent(accent string) bool { return accentPattern.MatchString(accent) }

// WriteDOCX renders Markdown as an Office Open XML document with a branded cover block.
func WriteDOCX(w io.Writer, markdown string, branding Branding) error {
	accent := DefaultAccent
	if ValidAccent(branding.Accent) {
		accent = strings.ToUpper(strings.TrimPrefix(branding.Accent, "#"))
	}

	source := []byte(markdown)
	root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
	d := &docx{source: source, accent: accent}

	logo, err := d.logo(branding.Logo)
	if err != nil {
		return err
	}
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		d.block(node, blockStyle{})
	}

	archive := zip.NewWriter(w)
	files := []struct {
		name string
		body []byte
	}{
		{"[Content_Types].xml", []byte(contentTypes)},
		{"_rels/.rels", []byte(packageRels)},
		{"word/document.xml", []byte(xml.Header + documentOpen + d.body.String() + documentClose)},
		{"word/styles.xml", []byte(fmt.Sprintf(stylesXML, accent))},
		{"word/numbering.xml", []byte(d.numbering())},
		{"word/footer1.xml", []byte(fmt.Sprintf(footerXML, escape(branding.Footer)))},
		{"word/_rels/document.xml.rels", []byte(d.relationships(logo))},
	}
	for _, file := range files {
		if err := writeEntry(archive, file.name, file.body); err != nil {
			return err
		}
	}
	if logo != "" {
		if err := writeEntry(archive, "word/media/"+logo, branding.Logo); err != nil {
			return err
		}
	}
	return archive.Close()
}

func writeEntry(archive *zip.Writer, name string, body []byte) error {
	entry, err := archive.Create(name)
	if err != nil {
		return fmt.Errorf("failed to add %s: %w", name, err)
	}
	if _, err := entry.Write(body); err != nil {
		return fmt.Errorf("failed to write %s: %w", name, err)
	}
	return nil
}

type docx struct {
	source []byte
	accent string
	body   strings.Builder
	links  []string
	lists  []bool // one numbering instance per list, true when ordered
}

type blockStyle struct {
	list   int // numbering instance, 0 outside a list
	depth  int
	quoted bool
	// bullet is spent by the first paragraph of a list item; later ones are only indented.
	bullet *bool
}

type runStyle struct {
	bold, italic, code, strike, link bool
}

func (d *docx) logo(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("the logo is not a readable PNG or JPEG image: %w", err)
	}
	if config.Width == 0 || config.Height == 0 {
		return "", errors.New("the logo has no size")
	}
	height := logoHeight * emuPerPt
	width := height * config.Width / config.Height
	if limit := pageWidth / 20 * emuPerPt; width > limit {
		height, width = height*limit/width, limit
	}
	fmt.Fprintf(&d.body, logoXML, width, height, width, height)
	return "logo." + format, nil
}

func (d *docx) block(node ast.Node, style blockStyle) {
	switch n := node.(type) {
	case *ast.Heading:
		d.paragraph(n, fmt.Sprintf(`<w:pStyle w:val="Heading%d"/>`, n.Level), runStyle{})
	case *ast.Paragraph, *ast.TextBlock:
		d.paragraph(n, style.properties(), runStyle{italic: style.quoted})
	case *ast.List:
		d.lists = append(d.lists, n.IsOrdered())
		id, depth := len(d.lists), 0
		if style.list != 0 {
			depth = min(style.depth+1, 8)
		}
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			fresh := true
			for child := item.FirstChild(); child != nil; child = child.NextSibling() {
				d.block(child, blockStyle{list: id, depth: depth, quoted: style.quoted, bullet: &fresh})
			}
		}
	case *ast.Blockquote:
		style.quoted = true
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			d.block(child, style)
		}
	case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.HTMLBlock:
		d.code(n)
	case *ast.ThematicBreak:
		d.body.WriteString(ruleXML)
	case *extast.Table:
		d.table(n)
	}
}

func (s blockStyle) properties() string {
	if s.list == 0 {
		return ""
	}
	if !*s.bullet {
		return fmt.Sprintf(`<w:ind w:left="%d"/>`, 720*(s.depth+1))
	}
	*s.bullet = false
	return fmt.Sprintf(`<w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, s.depth, s.list)
}

func (d *docx) paragraph(node ast.Node, properties string, style runStyle) {
	d.body.WriteString("<w:p>")
	if properties != "" {
		d.body.WriteString("<w:pPr>" + properties + "</w:pPr>")
	}
	d.inlines(node, style)
	d.body.WriteString("</w:p>")
}

func (d *docx) inlines(parent ast.Node, style runStyle) {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		next := style
		switch n := node.(type) {
		case *ast.Text:
			// The linkifier cuts text at every space; one run per word bloats the file.
			value := append([]byte(nil), n.Value(d.source)...)
			for !n.HardLineBreak() && !n.SoftLineBreak() {
				following, ok := n.NextSibling().(*ast.Text)
				if !ok {
					break
				}
				value = append(value, following.Value(d.source)...)
				n, node = following, following
			}
			d.run(unescape(value, style.code), style)
			if n.HardLineBreak() {
				d.body.WriteString("<w:r><w:br/></w:r>")
			} else if n.SoftLineBreak() {
				d.run(" ", style)
			}
		case *ast.String:
			d.run(string(n.Value), style)
		case *ast.CodeSpan:
			next.code = true
			d.inlines(n, next)
		case *ast.Emphasis:
			if n.Level == 2 {
				next.bold = true
			} else {
				next.italic = true
			}
			d.inlines(n, next)
		case *extast.Strikethrough:
			next.strike = true
			d.inlines(n, next)
		case *ast.Link:
			d.link(string(n.Destination), func(s runStyle) { d.inlines(n, s) }, style)
		case *ast.AutoLink:
			label := string(n.Label(d.source))
			d.link(string(n.URL(d.source)), func(s runStyle) { d.run(label, s) }, style)
		case *ast.RawHTML:
			for i := 0; i < n.Segments.Len(); i++ {
				segment := n.Segments.At(i)
				d.run(string(segment.Value(d.source)), style)
			}
		case *extast.TaskCheckBox:
			if n.IsChecked {
				d.run("☑ ", style)
			} else {
				d.run("☐ ", style)
			}
		default:
			d.inlines(n, style)
		}
	}
}

// link writes a hyperlink for a web address only. Any other scheme is printed as text: a
// target page chooses these strings, and Word opens what it is given.
func (d *docx) link(destination string, content func(runStyle), style runStyle) {
	lower := strings.ToLower(destination)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		content(style)
		return
	}
	d.links = append(d.links, destination)
	fmt.Fprintf(&d.body, `<w:hyperlink r:id="link%d">`, len(d.links))
	style.link = true
	content(style)
	d.body.WriteString("</w:hyperlink>")
}

func (d *docx) run(value string, style runStyle) {
	if value == "" {
		return
	}
	d.body.WriteString("<w:r>")
	if properties := style.properties(); properties != "" {
		d.body.WriteString("<w:rPr>" + properties + "</w:rPr>")
	}
	d.body.WriteString(`<w:t xml:space="preserve">` + escape(value) + "</w:t></w:r>")
}

// The order of the elements is fixed by the schema of w:rPr.
func (s runStyle) properties() string {
	var out strings.Builder
	switch {
	case s.code:
		out.WriteString(`<w:rStyle w:val="CodeText"/>`)
	case s.link:
		out.WriteString(`<w:rStyle w:val="Hyperlink"/>`)
	}
	if s.bold {
		out.WriteString("<w:b/>")
	}
	if s.italic {
		out.WriteString("<w:i/>")
	}
	if s.strike {
		out.WriteString("<w:strike/>")
	}
	return out.String()
}

func (d *docx) code(node ast.Node) {
	var lines []string
	for i := 0; i < node.Lines().Len(); i++ {
		segment := node.Lines().At(i)
		lines = append(lines, strings.TrimRight(string(segment.Value(d.source)), "\r\n"))
	}
	d.body.WriteString(`<w:p><w:pPr><w:pStyle w:val="CodeBlock"/></w:pPr>`)
	for i, line := range lines {
		if i > 0 {
			d.body.WriteString("<w:r><w:br/></w:r>")
		}
		d.run(strings.ReplaceAll(line, "\t", "    "), runStyle{})
	}
	d.body.WriteString("</w:p>")
}

func (d *docx) table(table *extast.Table) {
	columns := len(table.Alignments)
	if columns == 0 {
		return
	}
	widths := d.columnWidths(table, columns)

	d.body.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="ReportTable"/>`)
	fmt.Fprintf(&d.body, `<w:tblW w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/><w:tblLook w:firstRow="1"/></w:tblPr><w:tblGrid>`, pageWidth)
	for _, width := range widths {
		fmt.Fprintf(&d.body, `<w:gridCol w:w="%d"/>`, width)
	}
	d.body.WriteString("</w:tblGrid>")
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		_, header := row.(*extast.TableHeader)
		d.body.WriteString("<w:tr><w:trPr><w:cantSplit/>")
		if header {
			d.body.WriteString("<w:tblHeader/>")
		}
		d.body.WriteString("</w:trPr>")
		column := 0
		for cell := row.FirstChild(); cell != nil && column < columns; cell = cell.NextSibling() {
			fmt.Fprintf(&d.body, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>`, widths[column])
			d.paragraph(cell, `<w:spacing w:before="40" w:after="40"/>`, runStyle{bold: header})
			d.body.WriteString("</w:tc>")
			column++
		}
		d.body.WriteString("</w:tr>")
	}
	d.body.WriteString("</w:tbl><w:p/>")
}

// columnWidths gives each column room for its longest word, then shares the rest of the page
// by the length of the longest cell, capped so that one long value cannot starve the others.
func (d *docx) columnWidths(table *extast.Table, columns int) []int {
	const padding, perChar, longWord, longCell = 220, 125, 14, 40
	words, cells := make([]int, columns), make([]int, columns)
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		column := 0
		for cell := row.FirstChild(); cell != nil && column < columns; cell = cell.NextSibling() {
			var content []byte
			for i := 0; i < cell.Lines().Len(); i++ {
				segment := cell.Lines().At(i)
				content = append(content, segment.Value(d.source)...)
			}
			cells[column] = max(cells[column], min(utf8.RuneCount(content), longCell))
			for _, word := range bytes.Fields(content) {
				words[column] = max(words[column], min(utf8.RuneCount(word), longWord))
			}
			column++
		}
	}

	widths, rest, total := make([]int, columns), pageWidth, 0
	for i := range widths {
		widths[i] = min(padding+perChar*words[i], pageWidth/columns)
		rest -= widths[i]
		total += cells[i] + 1
	}
	for i := range widths {
		widths[i] += rest * (cells[i] + 1) / total
	}
	return widths
}

func (d *docx) relationships(logo string) string {
	var out strings.Builder
	out.WriteString(xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	const office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	fmt.Fprintf(&out, `<Relationship Id="styles" Type="%sstyles" Target="styles.xml"/>`, office)
	fmt.Fprintf(&out, `<Relationship Id="numbering" Type="%snumbering" Target="numbering.xml"/>`, office)
	fmt.Fprintf(&out, `<Relationship Id="footer" Type="%sfooter" Target="footer1.xml"/>`, office)
	if logo != "" {
		fmt.Fprintf(&out, `<Relationship Id="logo" Type="%simage" Target="media/%s"/>`, office, logo)
	}
	for i, link := range d.links {
		fmt.Fprintf(&out, `<Relationship Id="link%d" Type="%shyperlink" Target="%s" TargetMode="External"/>`, i+1, office, escape(link))
	}
	out.WriteString("</Relationships>")
	return out.String()
}

// numbering declares one instance per list: instances that share one continue each other's count.
func (d *docx) numbering() string {
	var out strings.Builder
	out.WriteString(xml.Header + `<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`)
	for kind, format := range []string{"bullet", "decimal"} {
		fmt.Fprintf(&out, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, kind)
		for level := range 9 {
			label := "•"
			if format == "decimal" {
				label = fmt.Sprintf("%%%d.", level+1)
			}
			fmt.Fprintf(&out, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`,
				level, format, label, 720*(level+1))
		}
		out.WriteString("</w:abstractNum>")
	}
	for i, ordered := range d.lists {
		kind := 0
		if ordered {
			kind = 1
		}
		fmt.Fprintf(&out, `<w:num w:numId="%d"><w:abstractNumId w:val="%d"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="1"/></w:lvlOverride></w:num>`, i+1, kind)
	}
	out.WriteString("</w:numbering>")
	return out.String()
}

var backslashEscape = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

func unescape(value []byte, code bool) string {
	if code {
		return string(value)
	}
	return html.UnescapeString(backslashEscape.ReplaceAllString(string(value), "$1"))
}

// escape also drops the control characters XML 1.0 cannot carry: terminal output is full of
// them, and Word refuses the whole document over one.
func escape(value string) string {
	value = strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || r == '\t' || r == '\n' || r == '\r' {
			return r
		}
		if r < 0x20 || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, value)
	var out strings.Builder
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}
