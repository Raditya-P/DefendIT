package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			picture.Set(x, y, color.RGBA{R: 15, G: 118, B: 110, A: 255})
		}
	}
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, picture))
	return out.Bytes()
}

// parts renders the document and returns its files, every XML one checked to be well formed.
func parts(t *testing.T, markdown string, branding Branding) map[string]string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, WriteDOCX(&out, markdown, branding))
	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	require.NoError(t, err)

	files := make(map[string]string)
	for _, file := range archive.File {
		reader, err := file.Open()
		require.NoError(t, err)
		body, err := io.ReadAll(reader)
		require.NoError(t, err)
		files[file.Name] = string(body)
		if strings.HasSuffix(file.Name, ".xml") || strings.HasSuffix(file.Name, ".rels") {
			decoder := xml.NewDecoder(bytes.NewReader(body))
			for {
				if _, err := decoder.Token(); errors.Is(err, io.EOF) {
					break
				} else {
					require.NoError(t, err, file.Name)
				}
			}
		}
	}
	return files
}

func TestDOCX_WriteDOCX_KeepsTerminalOutputReadableAndWellFormed(t *testing.T) {
	document := parts(t, Markdown(engagement(TemplateClient)), Branding{})["word/document.xml"]

	assert.Contains(t, document, `$ curl &#39;https://shop.example.com/search?q=1%27&#39;</w:t></w:r><w:r><w:br/></w:r>`)
	assert.Contains(t, document, ">SQL syntax error    near &lt;q&gt;<")
	assert.Contains(t, document, `<w:pStyle w:val="Heading3"/></w:pPr><w:r><w:t xml:space="preserve">1. SQL injection in | search</w:t>`)
	assert.Contains(t, document, `<w:rPr><w:b/></w:rPr><w:t xml:space="preserve">escaped</w:t>`)
	assert.NotContains(t, document, `\|`)
}

func TestDOCX_WriteDOCX_DecodesEntitiesOutsideCodeOnly(t *testing.T) {
	document := parts(t, "sent &lt;b&gt; as `&lt;b&gt;`", Branding{})["word/document.xml"]

	assert.Contains(t, document, `>sent &lt;b&gt; as </w:t>`)
	assert.Contains(t, document, `<w:rStyle w:val="CodeText"/></w:rPr><w:t xml:space="preserve">&amp;lt;b&amp;gt;</w:t>`)
}

func TestDOCX_WriteDOCX_LinksOnlyWebAddresses(t *testing.T) {
	files := parts(t, "[ok](https://a.example/?a=1&b=2) [bad](file:///etc/passwd) [worse](ms-msdt:/id) <https://auto.example>", Branding{})

	assert.Contains(t, files["word/_rels/document.xml.rels"], `Target="https://a.example/?a=1&amp;b=2" TargetMode="External"`)
	assert.Contains(t, files["word/_rels/document.xml.rels"], `Target="https://auto.example"`)
	assert.NotContains(t, files["word/_rels/document.xml.rels"], "file:")
	assert.NotContains(t, files["word/_rels/document.xml.rels"], "msdt")
	assert.Contains(t, files["word/document.xml"], ">bad<")
}

func TestDOCX_WriteDOCX_RestartsTheNumbersOfEachList(t *testing.T) {
	files := parts(t, "1. a\n2. b\n\ntext\n\n1. c\n\n   more\n   - d", Branding{})

	assert.Contains(t, files["word/document.xml"], `<w:ilvl w:val="0"/><w:numId w:val="1"/>`)
	assert.Contains(t, files["word/document.xml"], `<w:ilvl w:val="0"/><w:numId w:val="2"/>`)
	assert.Contains(t, files["word/document.xml"], `<w:ilvl w:val="1"/><w:numId w:val="3"/>`)
	assert.Contains(t, files["word/document.xml"], `<w:pPr><w:ind w:left="720"/></w:pPr><w:r><w:t xml:space="preserve">more</w:t>`)
	assert.Contains(t, files["word/numbering.xml"], `<w:num w:numId="2"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="1"/>`)
	assert.Contains(t, files["word/numbering.xml"], `<w:num w:numId="3"><w:abstractNumId w:val="0"/>`)
}

func TestDOCX_WriteDOCX_AppliesTheBranding(t *testing.T) {
	files := parts(t, "# T", Branding{Accent: "#0f766e", Footer: "A & B <confidential>", Logo: pngOf(t, 40, 20)})

	assert.Contains(t, files["word/styles.xml"], `w:color w:val="0F766E"`)
	assert.NotContains(t, files["word/styles.xml"], "%!")
	assert.Contains(t, files["word/footer1.xml"], "A &amp; B &lt;confidential&gt;")
	assert.Contains(t, files["word/document.xml"], `<wp:extent cx="1524000" cy="762000"/>`)
	assert.Contains(t, files["word/_rels/document.xml.rels"], `Target="media/logo.png"`)
	assert.Contains(t, files, "word/media/logo.png")
}

func TestDOCX_WriteDOCX_KeepsAWideLogoOnThePage(t *testing.T) {
	document := parts(t, "# T", Branding{Logo: pngOf(t, 2000, 10)})["word/document.xml"]

	assert.Contains(t, document, `<wp:extent cx="5943600" cy="29718"/>`)
}

func TestDOCX_WriteDOCX_FallsBackToTheDefaultAccentAndRefusesABrokenLogo(t *testing.T) {
	assert.Contains(t, parts(t, "# T", Branding{Accent: `red"/>`})["word/styles.xml"], `w:color w:val="CE1126"`)

	err := WriteDOCX(io.Discard, "# T", Branding{Logo: []byte("<svg/>")})
	require.ErrorContains(t, err, "not a readable PNG or JPEG")
}

func TestDOCX_WriteDOCX_DropsTheControlCharactersXMLCannotCarry(t *testing.T) {
	assert.Contains(t, parts(t, "a\x00\x08b\x1bc", Branding{})["word/document.xml"], "bc</w:t>")
}

func TestDOCX_WriteDOCX_FitsTheTableToThePageAndItsWords(t *testing.T) {
	document := parts(t, "| # | Finding | Status |\n| --- | --- | --- |\n| 1 | "+strings.Repeat("word ", 60)+" | Confirmed |", Branding{})["word/document.xml"]

	var widths []int
	total := 0
	for _, match := range regexp.MustCompile(`<w:gridCol w:w="(\d+)"/>`).FindAllStringSubmatch(document, -1) {
		width, err := strconv.Atoi(match[1])
		require.NoError(t, err)
		widths = append(widths, width)
		total += width
	}

	require.Len(t, widths, 3)
	assert.InDelta(t, 9360, total, 5)
	assert.Greater(t, widths[2], 1300, "Confirmed must fit on one line")
	assert.Greater(t, widths[1], 5000)
}

func TestDOCX_WriteDOCX_RendersEverySectionOfAnOwnTemplate(t *testing.T) {
	in := engagement(TemplateClient)
	in.Layout = ownLayout()
	in.Narrative = map[string]string{"sub": "Text.", "each/2": "Bind it."}

	document := parts(t, Markdown(in), Branding{})["word/document.xml"]

	for _, text := range []string{"Contents", "Context", "Ratings", "Bind it.", "All Findings", "Appendix C. Evidence", "1. SQL injection in | search"} {
		assert.Contains(t, document, text)
	}
	assert.Contains(t, document, `>1. SQL injection in | search</w:t>`)
	assert.NotContains(t, document, `1\.`)
}
