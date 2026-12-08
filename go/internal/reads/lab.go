package reads

// What the supervised switch tests (internal/labtests) read beside the
// routes: the objects and names the app writes, so a test checks the very
// object the route set.

// LldpTlvNames are the bit names of what LLDP sends, by group.
var LldpTlvNames = map[string][]string{"basic": lldpTlvBasic, "dot3": lldpTlvDot3, "med": lldpTlvMed}

// LldpPorts, LldpDot3Ports and LldpMedPorts are the LLDP port tables.
const (
	LldpPorts     = lldpPorts
	LldpDot3Ports = lldpDot3Ports
	LldpMedPorts  = lldpMedPorts
)

// SignIn is each sign-in setting's object.
func SignIn() []KV { return signIn }

// SignInMethods reads the sign-in methods of each way in.
func (r *R) SignInMethods() (any, error) { return r.readSignInMethods() }

// SshAlgorithm is one SSH algorithm list: its object and the names of its numbers.
type SshAlgorithm struct {
	Kind, OID string
	Names     map[int]string
}

// SshAlgorithms are the SSH server's algorithm lists.
func SshAlgorithms() []SshAlgorithm {
	var out []SshAlgorithm
	for _, a := range sshAlgorithms {
		for _, s := range accessScalars {
			if s.Name == a.scalar {
				out = append(out, SshAlgorithm{a.kind, s.OID, a.names})
			}
		}
	}
	return out
}

// LldpMedLocation is the LLDP-MED location table.
const LldpMedLocation = lldpMedLoc

// CivicBytes is a civic address as LLDP-MED sends it, its parts in the order given.
func CivicBytes(value M, keys []string) ([]byte, error) { return civicBytes(value, keys) }

// TraceStatusOID is a traceroute's row status, there while its row is.
func TraceStatusOID(test string) string { return traceCtlOid(27, test) }

// PingStatusOID is a ping's row status, there while its row is.
func PingStatusOID(ip string) string { return pingOid(15, ip) }

// CertGen and Certs are the certificate generation and certificate tables.
var (
	CertGen = certGen
	Certs   = V + ".100.16.1"
)

// CertificatePem reads a slot's request (type 1) or certificate (type 2) PEM.
func (r *R) CertificatePem(id, t int) (string, error) {
	s, _, err := r.readCertificatePem(id, t)
	return s, err
}
