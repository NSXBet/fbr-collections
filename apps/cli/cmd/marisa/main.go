// Command marisa builds and queries go-marisa dictionaries.
//
//	marisa build [-levels N] [-cache N] [-plain-tail] -o DIC [FILE...]
//	marisa lookup DIC      each input line: "ID<TAB>key", or "-1<TAB>key"
//	marisa key DIC         each input line is an ID: "ID<TAB>key"
//	marisa prefixes DIC    each input line: the keys that are its prefixes
//	marisa predict [-n N] DIC   each input line: the keys it prefixes
//	marisa dump DIC        every key, in byte order: "ID<TAB>key"
//	marisa stats DIC
//
// Keys are lines (without the newline). Queries read standard input.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/NSXBet/go-marisa-trie/packages/marisa"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "marisa:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  marisa build [-levels N] [-cache N] [-plain-tail] -o DIC [FILE...]
  marisa lookup|key|prefixes|dump|stats DIC
  marisa predict [-n N] DIC`

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", usage)
	}
	w := bufio.NewWriter(out)
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	levels := fs.Int("levels", 0, "nested tries (default 3)")
	cache := fs.Int("cache", 0, "nodes per cache entry; negative disables (default 256)")
	plain := fs.Bool("plain-tail", false, "do not compress the tail")
	output := fs.String("o", "", "output file")
	limit := fs.Int("n", 0, "predict: at most N keys per query (0: all)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%v\n%s", err, usage)
	}
	if cmd == "build" {
		if *output == "" {
			return fmt.Errorf("build needs -o\n%s", usage)
		}
		var keys [][]byte
		read := func(r io.Reader) error {
			return lines(r, func(b []byte) error { keys = append(keys, append([]byte(nil), b...)); return nil })
		}
		if fs.NArg() == 0 {
			if err := read(in); err != nil {
				return err
			}
		}
		for _, name := range fs.Args() {
			f, err := os.Open(name)
			if err != nil {
				return err
			}
			err = read(f)
			f.Close()
			if err != nil {
				return err
			}
		}
		t, err := marisa.Build(keys, &marisa.Options{Levels: *levels, CacheDivisor: *cache, PlainTail: *plain})
		if err != nil {
			return err
		}
		b, _ := t.MarshalBinary()
		if err := os.WriteFile(*output, b, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "keys: %d\nbytes: %d\n", t.Len(), len(b))
		return w.Flush()
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%s needs one dictionary\n%s", cmd, usage)
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	t, err := marisa.Load(data)
	if err != nil {
		return err
	}
	var buf []byte
	switch cmd {
	case "lookup":
		err = lines(in, func(q []byte) error {
			id, ok := t.Lookup(q)
			if !ok {
				id = -1
			}
			fmt.Fprintf(w, "%d\t%s\n", id, q)
			return nil
		})
	case "key":
		err = lines(in, func(q []byte) error {
			id, err := strconv.Atoi(string(q))
			if err != nil || id < 0 || id >= t.Len() {
				return fmt.Errorf("bad ID %q (keys: %d)", q, t.Len())
			}
			buf = t.AppendKey(buf[:0], id)
			fmt.Fprintf(w, "%d\t%s\n", id, buf)
			return nil
		})
	case "prefixes":
		err = lines(in, func(q []byte) error {
			for id, k := range t.PrefixesOf(q) {
				fmt.Fprintf(w, "%d\t%s\n", id, k)
			}
			return nil
		})
	case "predict":
		err = lines(in, func(q []byte) error {
			n := 0
			for id, k := range t.WithPrefix(q) {
				if *limit > 0 && n == *limit {
					break
				}
				fmt.Fprintf(w, "%d\t%s\n", id, k)
				n++
			}
			return nil
		})
	case "dump":
		for id, k := range t.All() {
			fmt.Fprintf(w, "%d\t%s\n", id, k)
		}
	case "stats":
		fmt.Fprintf(w, "keys: %d\nbytes: %d\n", t.Len(), len(data))
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	if err != nil {
		w.Flush()
		return err
	}
	return w.Flush()
}

// lines calls fn with each line of r, without its newline (and a trailing
// \r is kept: keys are bytes).
func lines(r io.Reader, fn func([]byte) error) error {
	br := bufio.NewReaderSize(r, 1<<16)
	for {
		line, err := br.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			long := append([]byte(nil), line...)
			for err == bufio.ErrBufferFull {
				line, err = br.ReadSlice('\n')
				long = append(long, line...)
			}
			line = long
		}
		if len(line) > 0 {
			if line[len(line)-1] == '\n' {
				line = line[:len(line)-1]
			}
			if e := fn(line); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
