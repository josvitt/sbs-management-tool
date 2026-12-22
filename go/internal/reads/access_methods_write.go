package reads

import (
	"strings"
)

// Management Access Authentication: what each way in (console, Telnet, SSH,
// HTTP, HTTPS) checks a password against, in order. rlAAALineTable names
// the way's list in rlAAAMethodListTable; both take a SET (.253, 4.1.9.92,
// 21 Dec 2026, lab test refused-aaa-probe). The line table's columns 19
// (the line password) and 25 (its salt) are never read or written.

// signInMethodCodes are the methods the switch's own page offers, by the
// words readSignInMethods gives them.
var signInMethodCodes = map[string]int{"radius": 4, "tacacs+": 5, "local users": 3, "none": 6}

// ownList is the list a way gets when the one it uses also serves another
// way: the names the switch's own configuration uses (login_SSH is
// "aaa authentication login SSH" and "login authentication SSH").
var ownList = map[string]string{"console": "login_Console", "telnet": "login_Telnet", "ssh": "login_SSH", "http": "login_HTTP", "https": "login_HTTPS"}

const sharedLoginList = "login_n_default"

// checkSignInMethods is the methods as the switch's numbers, in order.
func checkSignInMethods(v any) ([]int, error) {
	l, _ := v.([]any)
	if len(l) == 0 {
		return nil, Fail("Choose at least one sign-in method.")
	}
	var codes []int
	for i, x := range l {
		c, ok := signInMethodCodes[strings.ToLower(String(x))]
		if !ok {
			return nil, Fail("A sign-in method is RADIUS, TACACS+, local users or none.")
		}
		for _, have := range codes {
			if have == c {
				return nil, Fail("Each sign-in method can be used once.")
			}
		}
		if (c == 3 || c == 6) && i < len(l)-1 {
			return nil, Fail("The switch tries nothing after local users or none, so put it last.")
		}
		codes = append(codes, c)
	}
	return codes, nil
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// methodList is one row of rlAAAMethodListTable: the methods up to the
// first empty one, and whether its servers also authorize.
type methodList struct {
	codes []int
	authz bool
}

func (r *R) readMethodLists() (map[string]methodList, error) {
	rows, err := r.WalkColumns(methodLists, []int{2, 3, 4, 5, 6, 7, 8, 10})
	if err != nil {
		return nil, err
	}
	out := map[string]methodList{}
	for _, w := range rows {
		name, ok := nameOf(w.Index)
		if !ok {
			continue
		}
		m := methodList{authz: Number(w.Cols[10]) == 1}
		for c := 2; c <= 8 && w.Cols[c] != nil && Number(w.Cols[c]) != 0; c++ {
			m.codes = append(m.codes, int(Number(w.Cols[c])))
		}
		out[name] = m
	}
	return out, nil
}

// SetSignInMethods sets what one way in checks a password against
// (Management Access Authentication): methods, in the order to try, and
// authorization (the RADIUS or TACACS+ server also decides what the user
// may do; left alone when nil). A list only this way uses is changed in
// place. One another way uses too (Telnet and SSH both start on the
// switch's default) is left alone: this way gets a list of its own, and
// goes back to the default once it asks for the same.
func (r *R) SetSignInMethods(way, methods, authorization any) (M, error) {
	wayName := strings.ToLower(jsOrEmpty(way))
	line := ""
	for ix, w := range lineWay {
		if w == wayName {
			line = ix
		}
	}
	if line == "" {
		return nil, Fail("The application must be console, telnet, ssh, http or https.")
	}
	codes, err := checkSignInMethods(methods)
	if err != nil {
		return nil, err
	}
	lists, err := r.readMethodLists()
	if err != nil {
		return nil, err
	}
	rows, err := r.WalkColumns(aaaLines, []int{4})
	if err != nil {
		return nil, err
	}
	cur, found, users := "", false, map[string]int{}
	for _, w := range rows {
		name := Text(w.Cols[4])
		users[name]++
		if w.Key == line {
			cur, found = name, true
		}
	}
	if !found {
		return nil, Fail("The switch does not report the sign-in list of this application.")
	}
	was := lists[cur]
	want := methodList{codes, was.authz}
	if authorization != nil {
		want.authz = Truthy(authorization)
	}
	same := func(m methodList) bool { return sameInts(m.codes, want.codes) && m.authz == want.authz }

	lineOID := aaaLines + ".4." + line
	readsBack := func() (bool, error) {
		l, err := r.readMethodLists()
		if err != nil {
			return false, err
		}
		v, err := r.S.Get([]string{lineOID})
		if err != nil || len(v) == 0 {
			return false, err
		}
		m, ok := l[Text(v[0].Value)]
		return ok && same(m), nil
	}
	// vbs sets list name to m, clearing what its row had past it.
	vbs := func(name string, m methodList, had int) []SetVBAlias {
		ix := NameIndex(name)
		var out []SetVBAlias
		for c := 0; c < len(m.codes) || c < had; c++ {
			code := 0
			if c < len(m.codes) {
				code = m.codes[c]
			}
			out = append(out, I(methodLists+"."+itoa(c+2)+"."+ix, code))
		}
		z := 0
		if m.authz {
			z = 1
		}
		return append(out, I(methodLists+".10."+ix, z))
	}
	use := func(name string) SetVBAlias { return OCT(lineOID, name) }
	status := func(name string) string { return methodLists + ".9." + NameIndex(name) }
	own := ownList[wayName]

	if same(was) {
		return M{"via": "unchanged", "refused": L{}, "list": cur}, nil
	}
	// Back to the switch's default, and this way's own list goes.
	if d, ok := lists[sharedLoginList]; ok && (cur == own || cur == "") && wayName != "console" && same(d) {
		t, err := r.TryForms([]Form{{"back to the default list", [][]SetVBAlias{{use(sharedLoginList)}}}}, readsBack, r.UndoPDU(use(cur)), false)
		if err != nil {
			return nil, err
		}
		if cur != "" && users[cur] == 1 {
			_ = r.SetVarbinds(I(status(cur), RowDestroy))
		}
		out := t.M()
		out["list"] = sharedLoginList
		return out, nil
	}
	if cur != "" && users[cur] == 1 {
		t, err := r.TryForms([]Form{{"its list in place", [][]SetVBAlias{vbs(cur, want, len(was.codes))}}}, readsBack, r.UndoPDU(vbs(cur, was, len(codes))...), false)
		if err != nil {
			return nil, err
		}
		out := t.M()
		out["list"] = cur
		return out, nil
	}
	had, exists := lists[own]
	if exists && users[own] > 0 {
		return nil, Fail("Another application uses the list " + own + ", so this one cannot take it.")
	}
	row := vbs(own, want, len(had.codes))
	undo := func() { _ = r.SetVarbinds(use(cur)) }
	if !exists {
		row = append(row, I(status(own), RowCreateAndGo))
		undo = func() { _ = r.SetVarbinds(use(cur)); _ = r.SetVarbinds(I(status(own), RowDestroy)) }
	}
	t, err := r.TryForms([]Form{{"a list of its own", [][]SetVBAlias{row, {use(own)}}}}, readsBack, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["list"] = own
	return out, nil
}
