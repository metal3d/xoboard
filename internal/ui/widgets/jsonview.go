package widgets

import (
	"encoding/json"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	maxJSONBytes = 512 * 1024
	maxJSONLines = 4000
)

// NewJSONView renders indented JSON in a virtualized, line-numbered view.
func NewJSONView(value any) fyne.CanvasObject {
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return container.NewCenter(widget.NewLabel(trf("Cannot render JSON: %s", err)))
	}
	return NewJSONTextView(string(text))
}

// NewJSONTextView renders an already formatted JSON document.
func NewJSONTextView(text string) fyne.CanvasObject {
	lines, truncated := prepareJSONLines(text)
	if len(lines) == 0 {
		return container.NewCenter(widget.NewLabel(tr("No JSON available")))
	}
	numberWidth := len(strconv.Itoa(len(lines)))
	// A caption-size monospace digit is about 8 px wide. Keep the gutter
	// independent from the line contents so the code always starts at the
	// same x position.
	gutter := float32(18 + numberWidth*9)

	list := widget.NewList(
		func() int { return len(lines) },
		func() fyne.CanvasObject {
			return newJSONRow(gutter)
		},
		func(id widget.ListItemID, item fyne.CanvasObject) {
			item.(*jsonRow).set(id+1, lines[id])
		},
	)
	list.HideSeparators = true
	if !truncated {
		return list
	}
	note := widget.NewLabel(tr("Preview truncated: use Copy for the full document."))
	note.SizeName = theme.SizeNameCaptionText
	note.Importance = widget.LowImportance
	return container.NewBorder(note, nil, nil, nil, list)
}

func prepareJSONLines(text string) ([]string, bool) {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil, false
	}
	truncated := false
	if len(text) > maxJSONBytes {
		text = text[:maxJSONBytes]
		truncated = true
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxJSONLines {
		lines = lines[:maxJSONLines]
		truncated = true
	}
	return lines, truncated
}

var (
	_ fyne.Widget         = (*jsonRow)(nil)
	_ fyne.WidgetRenderer = (*jsonRowRenderer)(nil)
)

// jsonRow is a fixed-height line. A regular container reports its natural
// height to widget.List, which adds the list padding on top; a raw JSON line
// does not need that extra air, so the row reports a compact height itself.
type jsonRow struct {
	widget.BaseWidget

	gutter float32
	number *widget.Label
	code   *widget.RichText
}

func newJSONRow(gutter float32) *jsonRow {
	number := widget.NewLabel("")
	number.TextStyle = fyne.TextStyle{Monospace: true}
	number.SizeName = theme.SizeNameCaptionText
	number.Alignment = fyne.TextAlignTrailing
	number.Importance = widget.LowImportance

	code := widget.NewRichText()
	code.Wrapping = fyne.TextWrapOff
	code.Truncation = fyne.TextTruncateEllipsis

	row := &jsonRow{gutter: gutter, number: number, code: code}
	row.ExtendBaseWidget(row)
	return row
}

func (r *jsonRow) set(number int, line string) {
	r.number.SetText(strconv.Itoa(number))
	r.code.Segments = jsonSegments(line)
	r.code.Refresh()
	r.Refresh()
}

func (r *jsonRow) CreateRenderer() fyne.WidgetRenderer {
	return &jsonRowRenderer{row: r}
}

type jsonRowRenderer struct {
	row *jsonRow
}

func (r *jsonRowRenderer) Layout(size fyne.Size) {
	const lineHeight = float32(16)
	r.row.number.Move(fyne.NewPos(0, 0))
	r.row.number.Resize(fyne.NewSize(max(r.row.gutter-8, 0), lineHeight))
	r.row.code.Move(fyne.NewPos(r.row.gutter, 0))
	r.row.code.Resize(fyne.NewSize(max(size.Width-r.row.gutter, 0), lineHeight))
}

func (r *jsonRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, 16)
}

func (r *jsonRowRenderer) Refresh() {
	r.Layout(r.row.Size())
	r.row.number.Refresh()
	r.row.code.Refresh()
}

func (r *jsonRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.row.number, r.row.code}
}

func (r *jsonRowRenderer) Destroy() {}

func jsonSegments(line string) []widget.RichTextSegment {
	base := widget.RichTextStyle{
		ColorName: theme.ColorNameForeground,
		Inline:    true,
		SizeName:  theme.SizeNameCaptionText,
		TextStyle: fyne.TextStyle{Monospace: true},
	}
	runes := []rune(line)
	segments := make([]widget.RichTextSegment, 0, 8)
	for index := 0; index < len(runes); {
		start := index
		kind := jsonKind(runes, index)
		switch kind {
		case jsonString, jsonKey:
			index = scanString(runes, index)
		case jsonNumber:
			for index < len(runes) && strings.ContainsRune("+-.eE0123456789", runes[index]) {
				index++
			}
		default:
			index++
		}
		style := base
		switch kind {
		case jsonKey:
			style.ColorName = theme.ColorNameForeground
			style.TextStyle.Bold = true
		case jsonString:
			style.ColorName = theme.ColorNameSuccess
		case jsonNumber:
			style.ColorName = theme.ColorNameWarning
		case jsonLiteral:
			style.ColorName = theme.ColorNameHyperlink
		case jsonPunctuation:
			style.ColorName = theme.ColorNamePlaceHolder
		}
		segments = append(segments, &widget.TextSegment{
			Text:  string(runes[start:index]),
			Style: style,
		})
	}
	return segments
}

type jsonToken int

const (
	jsonPlain jsonToken = iota
	jsonKey
	jsonString
	jsonNumber
	jsonLiteral
	jsonPunctuation
)

func jsonKind(runes []rune, index int) jsonToken {
	char := runes[index]
	switch {
	case char == '"':
		if isKey(runes, index) {
			return jsonKey
		}
		return jsonString
	case (char >= '0' && char <= '9') || char == '-' || char == '+':
		return jsonNumber
	case strings.ContainsRune("{}[],:", char):
		return jsonPunctuation
	case strings.HasPrefix(string(runes[index:]), "true"),
		strings.HasPrefix(string(runes[index:]), "false"),
		strings.HasPrefix(string(runes[index:]), "null"):
		return jsonLiteral
	default:
		return jsonPlain
	}
}

func isKey(runes []rune, index int) bool {
	end := scanString(runes, index)
	for end < len(runes) && (runes[end] == ' ' || runes[end] == '\t') {
		end++
	}
	return end < len(runes) && runes[end] == ':'
}

func scanString(runes []rune, index int) int {
	index++ // opening quote
	for index < len(runes) {
		switch runes[index] {
		case '\\':
			index += 2
			continue
		case '"':
			return index + 1
		default:
			index++
		}
	}
	return len(runes)
}
