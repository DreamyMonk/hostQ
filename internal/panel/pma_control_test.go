package panel

import "testing"

func TestChoosePMAControlFromConfigDB(t *testing.T) {
	configDB := `<?php
$dbuser='phpmyadmin';
$dbpass='s3cr3t-Pass_1';
$basedb='phpmyadmin';
`
	user, db, pass, writeConfD := choosePMAControl(configDB, "")
	if user != "phpmyadmin" || db != "phpmyadmin" || pass != "s3cr3t-Pass_1" {
		t.Fatalf("unexpected parse: user=%q db=%q pass=%q", user, db, pass)
	}
	if writeConfD {
		t.Fatal("config-db.php is authoritative — should not need to write conf.d")
	}
}

func TestChoosePMAControlFromConfD(t *testing.T) {
	confD := `<?php
$i = 1;
$cfg['Servers'][$i]['controluser'] = 'phpmyadmin';
$cfg['Servers'][$i]['controlpass'] = 'kept-across-reboots';
$cfg['Servers'][$i]['pmadb'] = 'phpmyadmin';
`
	// config-db.php absent → reuse the persisted conf.d password (idempotent).
	_, _, pass, writeConfD := choosePMAControl("", confD)
	if pass != "kept-across-reboots" {
		t.Fatalf("should reuse persisted control password, got %q", pass)
	}
	if !writeConfD {
		t.Fatal("conf.d path should stay authoritative")
	}
}

func TestChoosePMAControlGeneratesWhenAbsent(t *testing.T) {
	user, db, pass, writeConfD := choosePMAControl("", "")
	if user != "phpmyadmin" || db != "phpmyadmin" {
		t.Fatalf("defaults wrong: %q %q", user, db)
	}
	if len(pass) != 24 {
		t.Fatalf("expected a generated 24-char password, got %d chars", len(pass))
	}
	if !writeConfD {
		t.Fatal("a generated password must be persisted to conf.d")
	}
}

func TestPMAControlConfDRoundTrip(t *testing.T) {
	out := pmaControlConfD("phpmyadmin", "phpmyadmin", "AbC123_xyz-QQ")
	if got := phpArrayVar(out, "controlpass"); got != "AbC123_xyz-QQ" {
		t.Fatalf("controlpass round-trip failed: %q", got)
	}
	if got := phpArrayVar(out, "controluser"); got != "phpmyadmin" {
		t.Fatalf("controluser round-trip failed: %q", got)
	}
	// Every pma__* mapping must be present.
	for _, tbl := range pmaTables {
		if got := phpArrayVar(out, tbl.Key); got != tbl.Table {
			t.Fatalf("mapping %s: got %q want %q", tbl.Key, got, tbl.Table)
		}
	}
}

func TestPHPQuoteEscapes(t *testing.T) {
	if got := phpQuote(`a'b\c`); got != `a\'b\\c` {
		t.Fatalf("phpQuote wrong: %q", got)
	}
}

func TestSafeIdentRejectsInjection(t *testing.T) {
	for _, bad := range []string{"", "pma; DROP", "pma'x", "pma`x", "pma x", "pma.db"} {
		if safeIdent(bad) {
			t.Fatalf("%q must be rejected as an identifier", bad)
		}
	}
	for _, ok := range []string{"phpmyadmin", "pma_1", "Control99"} {
		if !safeIdent(ok) {
			t.Fatalf("%q should be a valid identifier", ok)
		}
	}
}
