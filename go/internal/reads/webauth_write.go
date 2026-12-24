package reads

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The writes of the Web Authentication Customization page, as the switch's
// own page makes them: a language's whole JSON text, a chunk a request.

// wbaField is a text or a 0/1 setting of a language the edit windows hold.
// The lengths are those of the switch's page (wba/edit_*.htm, 4.1.9.92).
type wbaField struct {
	key, page, label string
	flag             bool
	max              int
	lines, required  bool
}

var wbaFields = []wbaField{
	{key: "LogoMode", page: "login", label: "Logo Image", flag: true},
	{key: "ApplicationText", page: "login", label: "Application Text", max: 64},
	{key: "WindowTitle", page: "login", label: "Window Title Text", max: 64},
	{key: "InvalidUsername", page: "login", label: "Invalid User Credentials", max: 200, lines: true},
	{key: "Service", page: "login", label: "Service Not Available", max: 200, lines: true},
	{key: "WelcomeMessage", page: "login", label: "Welcome Message", max: 64},
	{key: "InstructionalText", page: "login", label: "Instructional Message", max: 1000, lines: true},
	{key: "DisplayUsernameTextbox", page: "login", label: "Username Textbox", flag: true},
	{key: "UsernameLabel", page: "login", label: "Username Textbox Label", max: 64},
	{key: "DisplayPasswordTextbox", page: "login", label: "Password Textbox", flag: true},
	{key: "PasswordLabel", page: "login", label: "Password Textbox Label", max: 64},
	{key: "DisplayLanguageDropdown", page: "login", label: "Language Selection", flag: true},
	{key: "LangugageLabel", page: "login", label: "Language Dropdown Label", max: 64},
	{key: "ButtonLogInCaption", page: "login", label: "Login Button Label", max: 20, required: true},
	{key: "LogInProgress", page: "login", label: "Login Progress Label", max: 64},
	{key: "DisplayTerms", page: "login", label: "Terms and Conditions", flag: true},
	{key: "TermsOfUse", page: "login", label: "Terms and Conditions Message", max: 200, lines: true},
	{key: "TermsOfUseText", page: "login", label: "Terms and Conditions Content", max: 10000, lines: true},
	{key: "DisplayCopyright", page: "login", label: "Copyright", flag: true},
	{key: "CopyrightText", page: "login", label: "Copyright Text", max: 200, lines: true},
	{key: "SuccessMsg", page: "success", label: "Success Message", max: 1000, lines: true},
}

// wbaCuts cuts a text in chunks: of 160 bytes each, as the switch's page
// does, or of at most 160 bytes with no character split.
func wbaCuts(text []byte, whole bool) [][]byte {
	var out [][]byte
	for len(text) > 0 {
		n := min(wbaChunk, len(text))
		for whole && n < len(text) && !utf8.RuneStart(text[n]) {
			n--
		}
		out, text = append(out, text[:n]), text[n:]
	}
	return out
}

func wbaPDUs(n int, chunks [][]byte) [][]SetVBAlias {
	steps := make([][]SetVBAlias, len(chunks))
	for i, c := range chunks {
		steps[i] = []SetVBAlias{OCT(wbaText+"."+strconv.Itoa(n)+"."+strconv.Itoa(i+1), c)}
	}
	return steps
}

func (r *R) clearWba(n int) error { return r.SetVarbinds(I(wbaClear, n)) }

// restoreWba puts a language back as it was: its old chunks, or none.
func (r *R) restoreWba(n int, old [][]byte) error {
	if err := r.clearWba(n); err != nil {
		return err
	}
	for _, step := range wbaPDUs(n, old) {
		if err := r.SetVarbinds(step...); err != nil {
			return err
		}
	}
	return nil
}

// putWba writes a language's whole text and reads it back byte for byte.
// The chunks overwrite the old ones; a shorter text clears the language
// first, or the old end would stay behind it.
func (r *R) putWba(n int, text []byte, old [][]byte) (Tried, error) {
	form := func(name string, whole bool) Form {
		cuts := wbaCuts(text, whole)
		steps := wbaPDUs(n, cuts)
		if len(cuts) < len(old) {
			steps = append([][]SetVBAlias{{I(wbaClear, n)}}, steps...)
		}
		return Form{name, steps}
	}
	forms := []Form{form("160 bytes a chunk", false)}
	if !bytes.Equal(bytes.Join(wbaCuts(text, true), []byte{0}), bytes.Join(wbaCuts(text, false), []byte{0})) {
		forms = append(forms, form("whole characters a chunk", true))
	}
	var left error
	t, err := r.TryForms(forms, func() (bool, error) {
		now, err := r.wbaTexts()
		return err == nil && bytes.Equal(bytes.Join(now[n], nil), text), err
	}, func() { left = r.restoreWba(n, old) }, false)
	if err != nil && left != nil {
		err = Fail(err.Error() + " Its old texts could not be put back either (" + left.Error() + "): edit it again, or delete it and add it again.")
	}
	return t, err
}

// wbaStep is one language to write (text) or to clear (nil).
type wbaStep struct {
	n    int
	text []byte
}

// changeWba makes a change of several languages: when one fails, the ones
// before it are put back as they were.
func (r *R) changeWba(texts map[int][][]byte, steps []wbaStep) (M, error) {
	out := M{"via": "", "refused": L{}}
	for i, st := range steps {
		var t Tried
		var err error
		if st.text != nil {
			t, err = r.putWba(st.n, st.text, texts[st.n])
		} else {
			t, err = r.TryForms([]Form{{"clear", [][]SetVBAlias{{I(wbaClear, st.n)}}}}, func() (bool, error) {
				now, err := r.wbaTexts()
				return err == nil && len(now[st.n]) == 0, err
			}, nil, false)
		}
		if err != nil {
			for k := i - 1; k >= 0; k-- {
				_ = r.restoreWba(steps[k].n, texts[steps[k].n])
			}
			return nil, err
		}
		if out["via"] == "" || len(t.Refused) > 0 {
			out["via"], out["refused"] = t.Via, strs(t.Refused)
		}
	}
	return out, nil
}

// wbaNow is the languages the switch has, read, and the one wanted.
func (r *R) wbaNow(b map[string]any) (n int, texts map[int][][]byte, docs map[int]*wbaDoc, err error) {
	f := Number(b["language"])
	if b["language"] == nil || !isWhole(f) || f < 1 || f > 10 {
		return 0, nil, nil, Fail("The language must be one of the list.")
	}
	texts, err = r.wbaTexts()
	if err != nil {
		return 0, nil, nil, err
	}
	docs = map[int]*wbaDoc{}
	for k, t := range texts {
		if d, ok := parseWba(bytes.Join(t, nil)); ok {
			docs[k] = d
		}
	}
	return int(f), texts, docs, nil
}

// wbaDefaults is the other languages marked as the default, in order.
func wbaDefaults(docs map[int]*wbaDoc, but int) []int {
	var out []int
	for n, d := range docs {
		if n != but && d.num("IsDeafultLanguage") == 1 {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func notDefault(docs map[int]*wbaDoc, nums []int) []wbaStep {
	var out []wbaStep
	for _, n := range nums {
		docs[n].setNum("IsDeafultLanguage", 0)
		out = append(out, wbaStep{n, docs[n].bytes()})
	}
	return out
}

// AddWbaLanguage is the page's Add: the predefined texts under a new
// language, to be translated in the edit windows. The first one added brings
// the switch's own English with it, as its page does.
func (r *R) AddWbaLanguage(b map[string]any) (M, error) {
	n, texts, docs, err := r.wbaNow(b)
	if err != nil {
		return nil, err
	}
	l := wbaLangOf(n)
	if l == nil {
		return nil, Fail("The language must be one of the list.")
	}
	if len(texts[n]) > 0 || (len(texts) == 0 && n == 1) {
		return nil, Fail(l.Name + " is there already: it must be edited, not added.")
	}
	count := max(1, len(texts)) + 1
	if m := r.Int(wbaMaxLangs); m != nil && *m > 0 && float64(count) > *m {
		return nil, Fail("This switch takes " + strconv.Itoa(int(*m)) + " languages: one must be deleted first.")
	}
	isDefault := Truthy(b["isDefault"])
	var steps []wbaStep
	if len(texts) == 0 {
		en, _ := parseWba([]byte(wbaPredefined))
		if isDefault {
			en.setNum("IsDeafultLanguage", 0)
		}
		steps = append(steps, wbaStep{1, en.bytes()})
	} else {
		others := wbaDefaults(docs, n)
		isDefault = isDefault || len(others) == 0
		if isDefault {
			steps = notDefault(docs, others)
		}
	}
	d, _ := parseWba([]byte(wbaPredefined))
	// The page writes the number of a language it adds as a text.
	d.setText("LanguageID", strconv.Itoa(n))
	d.setText("LanguageName", l.Name)
	d.setText("LanguageAbbr", l.Abbr)
	d.setNum("IsDeafultLanguage", 0)
	if isDefault {
		d.setNum("IsDeafultLanguage", 1)
	}
	// The new language first: a failure then leaves the default alone.
	out, err := r.changeWba(texts, append([]wbaStep{{n, d.bytes()}}, steps...))
	if err != nil {
		return nil, err
	}
	out["language"], out["name"], out["isDefault"] = n, l.Name, isDefault
	return out, nil
}

// DeleteWbaLanguage is the page's Delete. The default goes only as the last
// one: with others left, the login page would have no language to open in.
func (r *R) DeleteWbaLanguage(b map[string]any) (M, error) {
	n, texts, docs, err := r.wbaNow(b)
	if err != nil {
		return nil, err
	}
	if len(texts[n]) == 0 {
		return nil, Fail("There is no such language on the switch.")
	}
	if d := docs[n]; d != nil && d.num("IsDeafultLanguage") == 1 && len(texts) > 1 && len(wbaDefaults(docs, n)) == 0 {
		return nil, Fail("Another language must be the default before " + d.text("LanguageName") + " can be deleted.")
	}
	out, err := r.changeWba(texts, []wbaStep{{n: n}})
	if err != nil {
		return nil, err
	}
	out["language"], out["deleted"] = n, true
	return out, nil
}

// SetWbaDefault is Set Default Display Language: the new default is written
// first, so there is always one.
func (r *R) SetWbaDefault(b map[string]any) (M, error) {
	n, texts, docs, err := r.wbaNow(b)
	if err != nil {
		return nil, err
	}
	d := docs[n]
	if d == nil {
		return nil, Fail("There is no such language on the switch.")
	}
	var steps []wbaStep
	if d.num("IsDeafultLanguage") != 1 {
		d.setNum("IsDeafultLanguage", 1)
		steps = append(steps, wbaStep{n, d.bytes()})
	}
	out, err := r.changeWba(texts, append(steps, notDefault(docs, wbaDefaults(docs, n))...))
	if err != nil {
		return nil, err
	}
	out["language"], out["isDefault"] = n, true
	return out, nil
}

// EditWbaLanguage is Edit Login Page (page "login") and Edit Success Page
// ("success"): the texts given, by their key. The rest of the language stays
// as it is, byte for byte.
func (r *R) EditWbaLanguage(b map[string]any) (M, error) {
	n, texts, docs, err := r.wbaNow(b)
	if err != nil {
		return nil, err
	}
	d := docs[n]
	if len(texts) == 0 && n == 1 {
		// The switch's own English becomes a customized one, as on its page.
		d, _ = parseWba([]byte(wbaPredefined))
	}
	if d == nil {
		return nil, Fail("There is no such language on the switch, or its texts must be added again: they cannot be read.")
	}
	page := String(b["page"])
	give, _ := b["texts"].(map[string]any)
	if (page != "login" && page != "success") || len(give) == 0 {
		return nil, Fail("Give the page (login or success) and its texts.")
	}
	known := 0
	for _, f := range wbaFields {
		v, ok := give[f.key]
		if !ok || f.page != page {
			continue
		}
		known++
		if f.flag {
			x := Number(v)
			if x != 0 && x != 1 && (f.key != "LogoMode" || int(x) != d.num(f.key)) {
				return nil, Fail(f.label + " must be 0 or 1.")
			}
			if int(x) != d.num(f.key) {
				d.setNum(f.key, int(x))
			}
			continue
		}
		s, ok := v.(string)
		if !ok {
			return nil, Fail(f.label + " must be text.")
		}
		s = strings.ReplaceAll(s, "\r\n", "\n")
		switch {
		case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
			return nil, Fail(f.label + " must be plain text.")
		case utf8.RuneCountInString(s) > f.max:
			return nil, Fail(f.label + " must be at most " + strconv.Itoa(f.max) + " characters.")
		case !f.lines && strings.Contains(s, "\n"):
			return nil, Fail(f.label + " must be one line.")
		case f.required && strings.TrimSpace(s) == "":
			return nil, Fail(f.label + " must not be empty.")
		}
		if s != d.text(f.key) || d.vals[f.key] == nil {
			d.setText(f.key, s)
		}
	}
	if known != len(give) {
		return nil, Fail("Every text must be one of the " + page + " page's.")
	}
	if len(wbaCuts(d.bytes(), true)) > wbaMaxChunk {
		return nil, Fail("The texts must be shorter: the switch has no room for them.")
	}
	out, err := r.changeWba(texts, []wbaStep{{n, d.bytes()}})
	if err != nil {
		return nil, err
	}
	out["language"], out["page"] = n, page
	return out, nil
}
