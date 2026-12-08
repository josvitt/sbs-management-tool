package labtests

import (
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// Installing a CA-signed HTTPS certificate, on the spare certificate 2
// only. HTTPS must be on certificate 1, or the test stops before any write.
//
//  1. A signing request for certificate 2 through the app's route: its PEM
//     reads back, and certificate 2 itself is unchanged.
//  2. Certificate 2's own PEM is kept (A). The switch signs a fresh
//     certificate for the same key (generation action 2, no new key), so
//     certificate 2 reads as B.
//  3. A is installed through the app's import route, as a CA-signed one
//     would be: certificate 2 must read back as A, byte for byte. This also
//     puts the original certificate back.
//  4. Text that is not a certificate, and certificate 1 (the one HTTPS
//     uses) without confirming, are refused before any SET.
//
// The key in slot 2 is never replaced and never read. Nothing is saved to
// startup.
func init() {
	register(Test{Name: "cert-import", Minutes: 20, Run: runCertImport})
}

func parseCert(p string) *x509.Certificate {
	b, _ := pem.Decode([]byte(p))
	if b == nil {
		return nil
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return nil
	}
	return c
}

func keyOf(p string) string {
	if c := parseCert(p); c != nil {
		return hex.EncodeToString(c.RawSubjectPublicKeyInfo)
	}
	return ""
}

func serialOf(p string) string {
	if c := parseCert(p); c != nil {
		return strings.ToUpper(c.SerialNumber.Text(16))
	}
	return "null"
}

func runCertImport(k *labkit.Kit, a Args) int {
	const id = 2
	httpsCert := vendor + ".66.26.0"
	k.RefuseIfAppRunning("")
	if n, ok := k.Num(httpsCert); ok && n == id {
		k.Say("HTTPS uses certificate 2; this test only works on the spare. Stopped before any write.")
		return k.Finish("", false, "-")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	objects := []string{httpsCert}
	for _, c := range []string{"6", "7", "8", "9", "10", "17"} {
		objects = append(objects, reads.Certs+"."+c+"."+itoa(id)+".0")
	}
	spec := labkit.Spec{Objects: objects}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	certPem := func() string {
		r, done, err := k.Reader()
		if err != nil {
			return ""
		}
		defer done()
		s, _ := r.CertificatePem(id, 2)
		return s
	}
	A := certPem()
	d := "none"
	if A != "" {
		d = itoa(len(A)) + " chars, serial " + serialOf(A)
	}
	if !k.Check("certificate 2 reads as PEM", A != "" && keyOf(A) != "", d) {
		return k.Finish("", true, "")
	}

	k.Section("signing request for certificate 2", func() error {
		r := k.Post("/api/access/certificate/request", labkit.M{"id": id, "commonName": "sbs-test.invalid", "organization": "SBS test"})
		d := r.Error()
		if d == "" {
			d = "via " + via(r)
		}
		k.Check("the switch made it", r.HTTPOK, d)
		req := r.J("request").S()
		head := req
		if len(head) > 40 {
			head = head[:40]
		}
		k.Check("it reads back as a PEM request", regexp.MustCompile(`^-----BEGIN CERTIFICATE REQUEST-----`).MatchString(req), head)
		if req != "" {
			k.Say("request: " + itoa(len(req)) + " chars")
		}
		k.Check("certificate 2 is unchanged", certPem() == A)
		return nil
	})

	B := ""
	k.Section("a fresh certificate for the same key (action 2)", func() error {
		g := func(c string) string { return reads.CertGen + "." + c + ".1" }
		err := k.Set(snmpx.SetVB{OID: g("2"), Type: 2, Value: int64(id)}, snmpx.SetVB{OID: g("9"), Type: 2, Value: int64(730)},
			snmpx.SetVB{OID: g("8"), Type: 4, Value: []byte("sbs-test.invalid")}, snmpx.SetVB{OID: g("12"), Type: 2, Value: int64(2)})
		for i := 0; i < 10 && err == nil; i++ {
			B = certPem()
			if B != "" && B != A {
				break
			}
			labkit.Wait(1500 * time.Millisecond)
		}
		d := "serial " + serialOf(B)
		if err != nil {
			d = err.Error()
		}
		k.Check("the switch signed a new one", err == nil && B != "" && B != A, d)
		k.Check("with the same key", B != "" && keyOf(B) == keyOf(A))
		return nil
	})

	k.Section("install the original back through the import route", func() error {
		if B == "" || B == A {
			k.Check("there is a certificate to install over", false, "step 2 did not change certificate 2")
			return nil
		}
		r := k.Post("/api/access/certificate/import", labkit.M{"id": id, "certificate": A})
		d := r.Error()
		if d == "" {
			d = "via " + via(r)
		}
		k.Check("the switch took it", r.HTTPOK, d)
		now := certPem()
		k.Check("certificate 2 reads back as the one sent", now == A, "serial "+serialOf(now))
		return nil
	})

	k.Section("refused before any SET", func() error {
		r := k.Post("/api/access/certificate/import", labkit.M{"id": id, "certificate": "not a certificate"})
		k.Check("text that is not a certificate is refused", !r.HTTPOK, r.Error())
		one := k.Post("/api/access/certificate/import", labkit.M{"id": 1, "certificate": A})
		k.Check("certificate 1 (HTTPS) without confirming is refused", !one.HTTPOK, one.Error())
		return nil
	})

	now, err := k.Snapshot(spec)
	var diffs []string
	if err != nil {
		diffs = []string{err.Error()}
	} else {
		diffs = labkit.Differences(before, now)
	}
	k.Check("certificate 2 and HTTPS read as before", len(diffs) == 0, strings.Join(diffs, " | "))
	if len(diffs) == 0 {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", true, "")
}
