package mib_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

var encodings = []string{"text", "mac", "ipv4", "ipv6", "inet", "portlist", "datetime", "bits", "hex", "octets"}

type dbFile struct {
	Fields  []string         `json:"fields"`
	Types   []map[string]any `json:"types"`
	Entries [][]any          `json:"entries"`
}

func root(t *testing.T) string {
	r, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func load(t *testing.T, file string) dbFile {
	var db dbFile
	raw, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(raw, &db)
	}
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func dbs(t *testing.T) []string {
	r := root(t)
	return []string{filepath.Join(r, "public", "mib", "oid-db.json"), filepath.Join(r, "public", "mib", "oid-db-c1300x.json")}
}

func TestEachDatabaseCarriesAResolvedTypeForEveryObjectWithASyntax(t *testing.T) {
	for _, file := range dbs(t) {
		db := load(t, file)
		name := filepath.Base(file)
		if strings.Join(db.Fields, ",") != "name,oid,access,syntax,description,mib,enumId,units,typeId" {
			t.Errorf("%s: fields %v", name, db.Fields)
		}
		for _, ty := range db.Types {
			base, _ := ty["base"].(string)
			if base == "" {
				t.Errorf("%s: a type has no base: %v", name, ty)
			}
			enc, has := ty["encoding"].(string)
			if base == "OCTET STRING" || base == "BITS" {
				ok := false
				for _, e := range encodings {
					ok = ok || e == enc
				}
				if !ok {
					t.Errorf("%s: %v", name, ty)
				}
			} else if has {
				t.Errorf("%s: only octet strings and BITS have an encoding: %v", name, ty)
			}
		}
		for _, row := range db.Entries {
			if len(row) != 9 {
				t.Errorf("%s: %v has %d fields", name, row[0], len(row))
				continue
			}
			if syn, _ := row[3].(string); syn != "" {
				i, ok := row[8].(float64)
				if !ok || i < 0 || int(i) >= len(db.Types) {
					t.Errorf("%s: %v (%s) has no type", name, row[0], syn)
				}
				// The syntax is whole now (it was cut at 40 characters).
				if strings.Contains(syn, "{") {
					t.Errorf("%s: %v keeps an enum body in its syntax", name, row[0])
				}
			}
		}
	}
}

func TestTheTypesTheAppReliesOnResolveAsTheirMIBsDefineThem(t *testing.T) {
	db := load(t, dbs(t)[0])
	typeOf := func(n string) map[string]any {
		for _, row := range db.Entries {
			if row[0] == n {
				if i, ok := row[8].(float64); ok {
					return db.Types[int(i)]
				}
			}
		}
		t.Fatalf("no %s", n)
		return nil
	}
	if ty := typeOf("ifPhysAddress"); !reflect.DeepEqual(ty, map[string]any{"base": "OCTET STRING", "tc": "PhysAddress", "hint": "1x:", "encoding": "mac"}) {
		t.Errorf("ifPhysAddress %v", ty)
	}
	for n, want := range map[string][2]string{
		"dot1dTpFdbAddress": {"mac", "6"}, "sysDescr": {"text", "0..255"}, "dot1qVlanStaticEgressPorts": {"portlist", ""},
		"ipAddressAddr": {"inet", ""}, "lldpLocSysCapEnabled": {"bits", ""}, "dot3adAggPortActorAdminState": {"bits", ""},
		"snmpEngineID": {"hex", ""}, "rlAAAUserLoginDate": {"datetime", ""},
	} {
		ty := typeOf(n)
		if ty["encoding"] != want[0] || (want[1] != "" && ty["size"] != want[1]) {
			t.Errorf("%s: %v", n, ty)
		}
	}
	if ty := typeOf("ifInOctets"); !reflect.DeepEqual(ty, map[string]any{"base": "Counter32"}) {
		t.Errorf("ifInOctets %v", ty)
	}
	if ty := typeOf("ifAdminStatus"); ty["base"] != "INTEGER" {
		t.Errorf("ifAdminStatus %v", ty)
	}
	if ty := typeOf("sysUpTime"); !reflect.DeepEqual(ty, map[string]any{"base": "TimeTicks"}) {
		t.Errorf("sysUpTime %v", ty)
	}
}

func TestTheDocDescribesEveryEncodingTheDatabasesUse(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join(root(t), "docs", "MIB-DB.md"))
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, e := range encodings {
		used[e] = true
	}
	for _, file := range dbs(t) {
		for _, ty := range load(t, file).Types {
			if e, ok := ty["encoding"].(string); ok {
				used[e] = true
			}
		}
	}
	for e := range used {
		if !strings.Contains(string(doc), "`"+e+"`") {
			t.Errorf("docs/MIB-DB.md does not describe %s", e)
		}
	}
}

const testMIB = `TEST-MIB DEFINITIONS ::= BEGIN
IMPORTS enterprises FROM SNMPv2-SMI;
MacAddress ::= OCTET STRING (SIZE (6))
Hint ::= TEXTUAL-CONVENTION
    DISPLAY-HINT "255a"
    STATUS current
    DESCRIPTION "A name. SYNTAX in prose is not a clause."
    SYNTAX OCTET STRING (SIZE (0..32))
NameOf ::= TEXTUAL-CONVENTION
    STATUS current
    DESCRIPTION "A convention on a convention."
    SYNTAX Hint (SIZE (1..8))
test OBJECT IDENTIFIER ::= { enterprises 99999 }
testMac OBJECT-TYPE
    SYNTAX MacAddress
    MAX-ACCESS read-only
    STATUS current
    DESCRIPTION "A MAC."
    ::= { test 1 }
testName OBJECT-TYPE
    SYNTAX NameOf
    MAX-ACCESS read-write
    STATUS current
    DESCRIPTION "A name."
    ::= { test 2 }
testState OBJECT-TYPE
    SYNTAX INTEGER {
        on(1),
        off(2) }
    MAX-ACCESS read-write
    STATUS current
    DESCRIPTION "On or off."
    ::= { test 3 }
END
`

// The MIB tools (tools-parse-mibs.py, tools-compact-oiddb.py) follow a
// type through its conventions to the base type.
func TestTheMIBParserFollowsATypeThroughItsConventions(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	r := root(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mibs"), 0o755)
	os.WriteFile(filepath.Join(dir, "mibs", "TEST-MIB.mib"), []byte(testMIB), 0o644)
	cmd := exec.Command("python3", "-I", filepath.Join(r, "tools-parse-mibs.py"), filepath.Join(dir, "mibs"))
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var m map[string]struct {
		Syntax string            `json:"syntax"`
		Enum   map[string]string `json:"enum"`
		Type   map[string]any    `json:"type"`
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "oid-map.json"))
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m["testMac"].Type, map[string]any{"base": "OCTET STRING", "tc": "MacAddress", "hint": "", "size": "6", "encoding": "mac"}) {
		t.Errorf("testMac %v", m["testMac"].Type)
	}
	nameType := map[string]any{"base": "OCTET STRING", "tc": "NameOf", "hint": "255a", "size": "1..8", "encoding": "text"}
	if !reflect.DeepEqual(m["testName"].Type, nameType) {
		t.Errorf("testName %v", m["testName"].Type)
	}
	st := m["testState"]
	if st.Syntax != "INTEGER { on(1), off(2) }" || !reflect.DeepEqual(st.Enum, map[string]string{"1": "on", "2": "off"}) || st.Type["base"] != "INTEGER" {
		t.Errorf("testState %+v", st)
	}
	out := filepath.Join(dir, "db.json")
	if o, err := exec.Command("python3", "-I", filepath.Join(r, "tools-compact-oiddb.py"), filepath.Join(dir, "oid-map.json"), "test", out).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, o)
	}
	db := load(t, out)
	for _, row := range db.Entries {
		switch row[0] {
		case "testState":
			if row[3] != "INTEGER" {
				t.Errorf("testState syntax %v", row[3])
			}
		case "testName":
			if ty := db.Types[int(row[8].(float64))]; !reflect.DeepEqual(ty, nameType) {
				t.Errorf("testName type %v", ty)
			}
		}
	}
}
