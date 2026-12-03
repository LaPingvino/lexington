package fdx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// An FDX whose transitions and headings are underlined (by their
// types, as Arrested Development's template has them) and whose action
// is in capitals by its type: the script has none of it in its text,
// only what differs from a run's type; the format (FormatOf) has it all.
func TestElementLookIsTheFormats(t *testing.T) {
	settings := `
<ElementSettings Type="Scene Heading"><FontSpec Style="Underline+AllCaps"/><ParagraphSpec Alignment="Left" LeftIndent="1.38" RightIndent="7.50"/></ElementSettings>
<ElementSettings Type="Action"><FontSpec Style="AllCaps"/><ParagraphSpec Alignment="Left" LeftIndent="1.38" RightIndent="7.50"/></ElementSettings>
<ElementSettings Type="Character"><FontSpec Style="AllCaps"/><ParagraphSpec Alignment="Left" LeftIndent="3.50" RightIndent="6.25"/></ElementSettings>
<ElementSettings Type="Dialogue"><FontSpec Style=""/><ParagraphSpec Alignment="Left" LeftIndent="2.25" RightIndent="6.00" Spacing="2"/></ElementSettings>
<ElementSettings Type="Transition"><FontSpec Style="Underline+AllCaps"/><ParagraphSpec Alignment="Left" LeftIndent="1.38" RightIndent="7.50"/></ElementSettings>
<ElementSettings Type="New Act"><FontSpec Font="Arial" Style="Underline+AllCaps"/><ParagraphSpec Alignment="Center" StartsNewPage="Yes"/></ElementSettings>
<ElementSettings Type="Shot"><FontSpec Style="Bold+AllCaps"/><ParagraphSpec Alignment="Left"/></ElementSettings>`
	content := `
<Paragraph Type="New Act"><Text Style="Underline+AllCaps">Act one</Text></Paragraph>
<Paragraph Type="Scene Heading"><Text Style="Underline+AllCaps">int. house - night</Text></Paragraph>
<Paragraph Type="Action"><Text Style="AllCaps">She waits, </Text><Text Style="AllCaps+Italic">alone</Text><Text Style="AllCaps">.</Text></Paragraph>
<Paragraph Type="Shot"><Text>close on the door</Text></Paragraph>
<Paragraph Type="Transition"><Text Style="Underline">cut to:</Text></Paragraph>`
	check(t, body(t, settings, content), "center=Act one", "scene=INT. HOUSE - NIGHT", "action=She waits, *alone*.",
		"action=**CLOSE ON THE DOOR**", "trans=CUT TO:")
	doc := `<FinalDraft DocumentType="Script"><Content/>` + settings + `</FinalDraft>`
	p, err := ParseFormat(strings.NewReader(doc), "Underlined.fdx")
	if err != nil {
		t.Fatal(err)
	}
	set := p.Elements
	if s := set.Get("scene"); s.Style != "u" || s.Left != 1.38 || s.Right != 1 {
		t.Errorf("scene %+v", s)
	}
	if a := set.Get("action"); !a.Caps || a.Style != "" {
		t.Errorf("action %+v", a)
	}
	if d := set.Get("dialog"); d.Spacing != 2 || d.Left != 2.25 || d.Right != 2.5 {
		t.Errorf("dialog %+v", d)
	}
	if tr := set["trans"]; tr.Style != "u" || tr.Align != "" {
		t.Errorf("trans %+v", tr)
	}
	if c := set.Get("center"); c.Style != "u" || !c.Caps || c.Align != "C" || c.Font != "Helvetica" {
		t.Errorf("center %+v", c)
	}
	if p.Name != "From Underlined.fdx" || p.Key != "from-underlined" || p.Nearest == "" {
		t.Errorf("preset %+v", p)
	}
	// written with the format: its look in the element settings, not in
	// the runs
	var b bytes.Buffer
	script := lex.Screenplay{{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty}}
	if err := (&FDXWriter{Elements: set}).Write(&b, script); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{`<ElementSettings Type="Transition">`, `Style="Underline+AllCaps"`, `LeftIndent="1.38"`,
		`Type="New Act"`, `StartsNewPage="Yes"`} {
		if !strings.Contains(out, want) {
			t.Errorf("written: no %s", want)
		}
	}
	if strings.Contains(out, `<Text Style="Underline">`) {
		t.Error("written: the transition's underlining in its run")
	}
	back, err := ParseFormat(strings.NewReader(out), "again.fdx")
	if err != nil {
		t.Fatal(err)
	}
	if d := rules.Distance(back.Elements, set); d > 0.01 {
		t.Errorf("read back %.2f away", d)
	}
	// the screenplay's format writes Final Draft's own settings
	b.Reset()
	if err := (&FDXWriter{Elements: rules.Default}).Write(&b, script); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `Font="Courier Final Draft"`) || SettingsOf(rules.Default) != nil {
		t.Error("the screenplay's settings")
	}
}
