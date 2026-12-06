package reads

import "testing"

// The community or SNMPv3 user this app connects with is flagged in use, so
// the page offers no Delete for it.
func TestMarkInUse(t *testing.T) {
	comms := markInUse(M{"communities": L{M{"community": "public"}, M{"community": "private"}}}, "communities", "community", "private")
	list := comms["communities"].(L)
	if list[0].(M)["inUse"] != nil || list[1].(M)["inUse"] != true {
		t.Fatal(list)
	}
	users := markInUse(M{"users": L{M{"name": "joe"}}}, "users", "name", false)
	if users["users"].(L)[0].(M)["inUse"] != nil {
		t.Fatal(users)
	}
}
