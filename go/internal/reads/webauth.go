package reads

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The 802.1X > Web Authentication Customization page: the languages of the
// switch's web authentication pages and their texts (CISCOSB-wba.mib).
//
// rlWBACustomDataTable (.230.3.1), INDEX { language number, chunk number },
// holds each language as one JSON text cut in pieces of 160 bytes, chunk 1
// first. The switch's own web page writes and reads it, so the keys, their
// order, and the numbers of its predefined language are kept exactly
// (LangugageLabel and IsDeafultLanguage are its spellings), and a key this
// app does not know stays as it was. An empty table means the switch shows
// its own English. docs/SWITCH-NOTES.md, "Web authentication's languages",
// says what was proven.

const (
	wbaText     = wbaData + ".3"
	wbaClear    = V + ".230.6.0"
	wbaChunk    = 160
	wbaMaxChunk = 1000
	// wbaMaxLangs is rlHostParamValue for
	// "ip_applications.wba.maximum_number_of_languages": how many languages
	// the switch takes, where it says.
	wbaMaxLangs = V + ".29.20.1.2.105.112.95.97.112.112.108.105.99.97.116.105.111.110.115.46.119.98.97.46.109.97.120.105.109.117.109.95.110.117.109.98.101.114.95.111.102.95.108.97.110.103.117.97.103.101.115"
)

// WbaLang is one of the switch's page's languages.
type WbaLang struct {
	Number     int
	Name, Abbr string
}

// WbaLanguages are the languages the switch's Add window offers, in order.
var WbaLanguages = []WbaLang{{1, "English", "EN"}, {2, "Español", "ES"}, {3, "Português", "PT"}, {4, "Français", "FR"},
	{5, "Deutsch", "DE"}, {6, "Italiano", "IT"}, {7, "中文(简体)", "ZH"}, {8, "日本語", "JA"}}

func wbaLangOf(n int) *WbaLang {
	for i := range WbaLanguages {
		if WbaLanguages[i].Number == n {
			return &WbaLanguages[i]
		}
	}
	return nil
}

// wbaPredefined is PreDefinedLanguage of the switch's wba.js (4.1.9), as its
// page writes it (JSON.stringify).
const wbaPredefined = `{"LanguageID":1,"LanguageName":"English","LanguageAbbr":"EN","IsDeafultLanguage":1,"LogoImageID":1,"WindowTitle":"Internet Access","ApplicationText":"Internet Access","WelcomeMessage":"Welcome to Cisco","InstructionalText":"Please enter your username and password in order to get Internet access. For any questions related to account setup, please contact front desk (800)xxx-xxxx.","DisplayUsernameTextbox":1,"UsernameLabel":"Username:","DisplayPasswordTextbox":1,"PasswordLabel":"Password:","DisplayLanguageDropdown":1,"LangugageLabel":"Language:","ButtonLogInCaption":"Log In","DisplayTerms":1,"TermsOfUse":"By clicking the Login button, you certify that you have both read and agree to the [[Terms and Condition of Use]]","TermsOfUseText":"Long terms and conditions text","DisplayCopyright":1,"CopyrightText":"© 2026 Cisco Systems, Inc. All Rights Reserved.","ColorScheme":"Low Contrast","PageBackgroundColor":"D9E3E9","PageTextColor":"000000","HeaderBackgroundColor":"0A3557","HeaderTextColor":"FFFFFF","HyperlinkColor":"0088C2","LogoMode":1,"LogoSrc":"../wba_srvr/images/cisco_logo_low.png","LogoFileName":"cisco_logo_low.png","SuccessMsg":"You are granted permission for internet access. You can access your websites now, or click [[here]] to continue.","InvalidUsername":"Invalid Username or Password. Please try again.","Service":"Service is not available now. Please try again later.","LogInProgress":"Authenticating..."}`

// wbaDoc is a language's JSON object: its keys in the order they came, each
// value as it was written.
type wbaDoc struct {
	keys []string
	vals map[string]json.RawMessage
}

// parseWba reads a language's text. Anything after the object (what a longer
// text left behind) is ignored, as only the first object counts.
func parseWba(text []byte) (*wbaDoc, bool) {
	dec := json.NewDecoder(bytes.NewReader(text))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	d := &wbaDoc{vals: map[string]json.RawMessage{}}
	for dec.More() {
		t, err := dec.Token()
		k, ok := t.(string)
		if err != nil || !ok {
			return nil, false
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return nil, false
		}
		d.set(k, v)
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, false
	}
	return d, true
}

func (d *wbaDoc) set(k string, v json.RawMessage) {
	if _, ok := d.vals[k]; !ok {
		d.keys = append(d.keys, k)
	}
	d.vals[k] = v
}
func (d *wbaDoc) setText(k, v string)    { d.set(k, wbaString(v)) }
func (d *wbaDoc) setNum(k string, n int) { d.set(k, json.RawMessage(strconv.Itoa(n))) }

// bytes is the object as JSON.stringify writes it: no spaces, in its order.
func (d *wbaDoc) bytes() []byte {
	b := []byte{'{'}
	for i, k := range d.keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(append(append(b, wbaString(k)...), ':'), d.vals[k]...)
	}
	return append(b, '}')
}

// text and num read a value however it was written ("2" and 2 are both 2,
// as the switch's page writes them).
func (d *wbaDoc) text(k string) string {
	var v any
	if json.Unmarshal(d.vals[k], &v) != nil || v == nil {
		return ""
	}
	return String(v)
}
func (d *wbaDoc) num(k string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(d.text(k)))
	return n
}

// wbaString is a JSON string as JSON.stringify writes it. json.Marshal
// would escape <, > and & and the line separators, which the page does not.
func wbaString(s string) json.RawMessage {
	b := []byte{'"'}
	for _, c := range s {
		switch {
		case c == '"' || c == '\\':
			b = append(b, '\\', byte(c))
		case c == '\n':
			b = append(b, '\\', 'n')
		case c == '\r':
			b = append(b, '\\', 'r')
		case c == '\t':
			b = append(b, '\\', 't')
		case c == '\b':
			b = append(b, '\\', 'b')
		case c == '\f':
			b = append(b, '\\', 'f')
		case c < 0x20:
			const hex = "0123456789abcdef"
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
		default:
			b = utf8.AppendRune(b, c)
		}
	}
	return append(b, '"')
}

// wbaTexts is each language's chunks as the switch holds them. An error is
// a read that did not end: what came back is not the whole.
func (r *R) wbaTexts() (map[int][][]byte, error) {
	rows, note, err := snmpx.WalkRaw(r.S, wbaText, snmpx.WalkOpts{MaxRows: 10 * wbaMaxChunk})
	if err == nil && note != "" {
		err = Fail(note)
	}
	if err != nil {
		return nil, err
	}
	at := map[int]map[int][]byte{}
	for _, vb := range rows {
		rest, ok := strings.CutPrefix(vb.OID, wbaText+".")
		n, c, two := strings.Cut(rest, ".")
		lang, e1 := strconv.Atoi(n)
		chunk, e2 := strconv.Atoi(c)
		if !ok || !two || e1 != nil || e2 != nil {
			continue
		}
		if at[lang] == nil {
			at[lang] = map[int][]byte{}
		}
		b, _ := raw(vb).([]byte)
		at[lang][chunk] = b
	}
	out := map[int][][]byte{}
	for lang, cs := range at {
		nums := make([]int, 0, len(cs))
		for c := range cs {
			nums = append(nums, c)
		}
		sort.Ints(nums)
		for _, c := range nums {
			out[lang] = append(out[lang], cs[c])
		}
	}
	return out, nil
}

func wbaRow(n int, d *wbaDoc) M {
	name, abbr := "Language "+strconv.Itoa(n), ""
	if l := wbaLangOf(n); l != nil {
		name, abbr = l.Name, l.Abbr
	}
	row := M{"number": n, "name": name, "abbr": abbr, "isDefault": false, "readable": d != nil}
	if d == nil {
		return row
	}
	if t := d.text("LanguageName"); t != "" {
		row["name"], row["abbr"] = t, d.text("LanguageAbbr")
	}
	row["isDefault"] = d.num("IsDeafultLanguage") == 1
	texts := M{}
	for _, f := range wbaFields {
		if f.flag {
			texts[f.key] = d.num(f.key)
		} else {
			texts[f.key] = d.text(f.key)
		}
	}
	row["texts"] = texts
	return row
}

// readWba is the page's reader. custom is false while the table is empty:
// the one language listed is then the switch's own English.
func (r *R) readWba(maxLangs any) M {
	images, _ := r.WalkColumns(wbaImageInfo, []int{2, 3})
	pics := L{}
	for _, w := range images {
		pics = append(pics, M{"name": Text(w.Cols[2]), "size": Num(w.Cols[3])})
	}
	out := M{"images": pics, "custom": false, "languages": nil, "maxLanguages": Num(maxLangs)}
	texts, err := r.wbaTexts()
	if err != nil {
		return out
	}
	langs := L{}
	nums := make([]int, 0, len(texts))
	for n := range texts {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		d, _ := parseWba(bytes.Join(texts[n], nil))
		langs = append(langs, wbaRow(n, d))
	}
	if len(langs) == 0 {
		d, _ := parseWba([]byte(wbaPredefined))
		langs = append(langs, wbaRow(1, d))
	}
	out["custom"], out["languages"] = len(texts) > 0, langs
	return out
}
