package oldserver

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"regexp"
)

// Dump writes a database to w, as SQL without the name of the database.
func (s Server) Dump(ctx context.Context, db string, w io.Writer) error {
	script := dbLogin + `set -o pipefail; d=$(command -v mariadb-dump || command -v mysqldump) || exit 1
# MySQL would add a line that only an administrator may load.
gtid=(); "$d" --help 2>/dev/null | grep -q -- --set-gtid-purged && gtid=(--set-gtid-purged=OFF)
nice "$d" "${login[@]}" "${gtid[@]}" --single-transaction --skip-lock-tables --routines --triggers --no-tablespaces --default-character-set=utf8mb4 -- "$1" | gzip -1`
	return s.stream(ctx, nil, func(r io.Reader) error { return unpackDump(r, w) }, script, db)
}

func unpackDump(r io.Reader, w io.Writer) error {
	zr, err := gzip.NewReader(r)
	if err == io.EOF {
		return nil // nothing came: the error of the command says why
	}
	if err != nil {
		return err
	}
	return CleanDump(zr, w)
}

var (
	definerRe = regexp.MustCompile("DEFINER=(?:`(?:[^`]|``)*`|'[^']*'|\\w+)@(?:`(?:[^`]|``)*`|'[^']*'|\\w+)")
	// Newer names of MySQL that MariaDB does not know, and what comes closest.
	newerNames = [][2][]byte{
		{[]byte("utf8mb4_0900_ai_ci"), []byte("utf8mb4_unicode_ci")},
		{[]byte("utf8mb4_0900_as_cs"), []byte("utf8mb4_bin")},
		{[]byte("utf8mb4_0900_bin"), []byte("utf8mb4_bin")},
	}
)

// CleanDump takes out what only an administrator of the database may do: views and
// triggers would belong to users of the old server. Whoever loads the dump owns
// them instead. The data itself is passed on as it is.
func CleanDump(r io.Reader, w io.Writer) error {
	in := bufio.NewReaderSize(r, 256<<10)
	start := true
	data := false
	for {
		line, err := in.ReadSlice('\n')
		if start {
			data = bytes.HasPrefix(line, []byte("INSERT ")) || bytes.HasPrefix(line, []byte("REPLACE ")) || bytes.HasPrefix(line, []byte("("))
		}
		if !data && len(line) > 0 {
			if bytes.Contains(line, []byte("DEFINER=")) {
				line = definerRe.ReplaceAll(line, nil)
			}
			for _, n := range newerNames {
				if bytes.Contains(line, n[0]) {
					line = bytes.ReplaceAll(line, n[0], n[1])
				}
			}
		}
		if len(line) > 0 {
			if _, e := w.Write(line); e != nil {
				return e
			}
		}
		start = err != bufio.ErrBufferFull
		if err == io.EOF {
			return nil
		}
		if err != nil && err != bufio.ErrBufferFull {
			return err
		}
	}
}
