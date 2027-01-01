package youtube

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCookiesOnlyAfterABlockAndOnlyIfOn(t *testing.T) {
	appdata := t.TempDir()
	t.Setenv("APPDATA", appdata)
	t.Setenv("XDG_CONFIG_HOME", appdata) // linux looks here instead
	dir := filepath.Join(appdata, "Waterfox")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "profiles.ini"), []byte("[Profile1]\r\nPath=Profiles/old\r\nDefault=1\r\n\r\n[InstallAB]\r\nDefault=Profiles/real\r\n"), 0o644)

	try := func(on bool, first error) (runs [][]string) {
		if on {
			SetCookies("waterfox")
		}
		defer SetCookies("")
		signedIn([]string{"x"}, func(args []string) error {
			runs = append(runs, args)
			if len(runs) == 1 {
				return first
			}
			return nil
		})
		return runs
	}
	if n := len(try(false, ErrBlocked)); n != 1 {
		t.Fatal("used cookies while off", n)
	}
	if n := len(try(true, nil)); n != 1 {
		t.Fatal("used cookies without a block", n)
	}
	runs := try(true, ErrBlocked)
	if len(runs) != 2 || slices.Contains(runs[0], "--cookies-from-browser") || runs[1][1] != "firefox:"+filepath.Join(dir, "Profiles", "real") || runs[1][len(runs[1])-1] != "x" {
		t.Fatal(runs)
	}
}
