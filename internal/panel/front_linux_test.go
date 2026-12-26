package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFrontGetsEveryNewCertificate(t *testing.T) {
	certCheck = 10 * time.Millisecond
	defer func() { certCheck = time.Hour }()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	cert, ended := &panelCert{dir: t.TempDir()}, make(chan struct{})
	defer close(ended)
	go sendCerts(write, cert, ended)
	var first, second frontCert
	in := json.NewDecoder(read)
	if err := in.Decode(&first); err != nil || len(first.Key) == 0 {
		t.Fatal(err)
	}
	cert.mu.Lock() // as when the old one is about to end
	cert.cert = nil
	_ = os.Remove(filepath.Join(cert.dir, panelCertFile))
	cert.mu.Unlock()
	_ = read.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := in.Decode(&second); err != nil || string(second.Cert) == string(first.Cert) {
		t.Errorf("the new certificate did not arrive: %v", err)
	}
}
