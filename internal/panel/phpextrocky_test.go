package panel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtensionsOnRocky(t *testing.T) {
	dir := t.TempDir()
	const redis = "; Enable redis\nextension = redis.so\n\n;extension = other.so\nredis.x = 1\n"
	put(t, filepath.Join(dir, "50-redis.ini"), redis)
	put(t, filepath.Join(dir, "10-opcache.ini"), "zend_extension=opcache\nopcache.enable=1\n")
	put(t, filepath.Join(dir, "90-hostq-sessions.ini"), "session.save_path = \"/x\"\n")
	put(t, filepath.Join(dir, "20-old.ini"), ";extension=old\n") // somebody else switched it off
	files, on := rockyExtFiles(dir)
	if len(files) != 2 || !on["redis"] || !on["opcache"] {
		t.Fatal(files, on)
	}
	if err := setRockyExt(dir, "redis", false); err != nil {
		t.Fatal(err)
	}
	if files, on = rockyExtFiles(dir); files["redis"] == "" || on["redis"] || !on["opcache"] {
		t.Error("redis should be there and off", files, on)
	}
	for i := 0; i < 2; i++ {
		if err := setRockyExt(dir, "redis", true); err != nil {
			t.Fatal(err)
		}
	}
	if text, _ := os.ReadFile(filepath.Join(dir, "50-redis.ini")); string(text) != redis {
		t.Errorf("not as before: %q", text)
	}
	if setRockyExt(dir, "imagick", true) == nil {
		t.Error("an extension that is not installed was switched on")
	}
}
