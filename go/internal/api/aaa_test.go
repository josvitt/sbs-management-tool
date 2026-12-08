package api

import (
	"strings"
	"testing"
)

func vbsOf(t *testing.T, list []any, pass bool, err error) []map[string]any {
	t.Helper()
	if err != nil || pass {
		t.Fatalf("pass %v, err %v", pass, err)
	}
	out := make([]map[string]any, len(list))
	for i, v := range list {
		out[i] = v.(map[string]any)
	}
	return out
}

func TestANewRadiusServerIsOnePDURowStatusLast(t *testing.T) {
	list, pass, err := aaaPlan(map[string]any{"address": "10.1.2.3", "key": "k", "priority": 2.0}, true)
	vbs := vbsOf(t, list, pass, err)
	const idx = ".1.4.10.1.2.3.1812.1813"
	var cols []string
	for _, v := range vbs {
		o := v["oid"].(string)
		if !strings.HasPrefix(o, aaaRadius+".") || !strings.HasSuffix(o, idx) {
			t.Fatalf("oid %s", o)
		}
		cols = append(cols, strings.TrimSuffix(strings.TrimPrefix(o, aaaRadius+"."), idx))
	}
	// addressType, address, priority, useGlobalKey, key, rowStatus
	if strings.Join(cols, ",") != "1,2,12,8,9,13" {
		t.Errorf("columns %v", cols)
	}
	if vbs[1]["valueHex"] != "0a010203" || vbs[len(vbs)-1]["value"] != 4.0 {
		t.Errorf("address %v, row status %v", vbs[1]["valueHex"], vbs[len(vbs)-1]["value"])
	}
}

func TestEditingARadiusServerLeavesIndexColumnsAndBlankFieldsAlone(t *testing.T) {
	list, pass, err := aaaPlan(map[string]any{"address": "10.1.2.3", "edit": true, "timeout": "", "retries": nil, "priority": ""}, true)
	vbs := vbsOf(t, list, pass, err)
	if len(vbs) != 1 || vbs[0]["value"] != 1.0 {
		t.Errorf("varbinds %v", vbs)
	}
}

func TestATacacsDeleteIsOneDestroyOnTheAddressIndex(t *testing.T) {
	list, pass, err := aaaDeletePlan(map[string]any{"address": "192.168.1.9"}, false)
	vbs := vbsOf(t, list, pass, err)
	if len(vbs) != 1 || vbs[0]["oid"] != aaaTacacs+".12.1.4.192.168.1.9" || vbs[0]["type"] != "Integer" || vbs[0]["value"] != 6.0 {
		t.Errorf("varbinds %v", vbs)
	}
}

func TestARadiusServerAddressMustBeIPv4(t *testing.T) {
	if _, _, err := aaaPlan(map[string]any{"address": "fe80::1"}, true); err == nil || !strings.Contains(err.Error(), "IPv4") {
		t.Errorf("err %v", err)
	}
}
